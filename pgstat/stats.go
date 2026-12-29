// Package pgstat implements bounded, lock-free-hot-path SQL execution
// statistics compatible with PostgreSQL's pg_stat_statements, including a
// streaming zero-allocation SQL normalizer and FNV-1a queryID fingerprinter.
//
// It reuses github.com/thesyncim/vibekit/pgscan with zero cgo, zero unsafe,
// and zero external dependencies.
package pgstat

import (
	"math"
	"math/bits"
	"sort"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/thesyncim/vibekit/pgscan"
)

const (
	// DefaultMaxEntries bounds the number of distinct normalized SQL
	// fingerprints retained per Registry.
	DefaultMaxEntries = 1024

	// Disabled opts out of statement statistics collection.
	Disabled = -1

	maxQueryBytes   = 4096
	rawSQLCacheSize = 64
	statsShards     = 16

	fnvOffset64 = 14695981039346656037
	fnvPrime64  = 1099511628211
)

func mix64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x ^= x >> 31
	return x
}

func mixString(h uint64, s string) uint64 {
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= fnvPrime64
	}
	return h
}

func nextPow2(n int) int {
	if n <= 8 {
		return 8
	}
	return 1 << bits.Len(uint(n-1))
}

func isSQLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

type rawCacheSlot struct {
	raw     string
	queryID int64
	ok      bool
}

func rawSQLCacheIndex(s string) uint64 {
	n := len(s)
	if n == 0 {
		return 0
	}
	h := uint64(n) * 0x9e3779b97f4a7c15
	h ^= uint64(s[0])<<8 | uint64(s[n-1])
	h ^= uint64(s[n>>1]) << 16
	h ^= h >> 32
	return h & (rawSQLCacheSize - 1)
}

type key struct {
	database string
	user     string
	queryID  int64
}

type counters struct {
	calls      atomic.Uint64
	totalNanos atomic.Uint64
	minNanos   atomic.Uint64
	maxNanos   atomic.Uint64
	rows       atomic.Int64
}

func (c *counters) record(nanos uint64, rows int64) {
	c.calls.Add(1)
	c.totalNanos.Add(nanos)
	if rows > 0 {
		c.rows.Add(rows)
	}
	for old := c.minNanos.Load(); nanos < old && !c.minNanos.CompareAndSwap(old, nanos); old = c.minNanos.Load() {
	}
	for old := c.maxNanos.Load(); nanos > old && !c.maxNanos.CompareAndSwap(old, nanos); old = c.maxNanos.Load() {
	}
}

// stripe pads counters to 128 bytes to eliminate cross-core false sharing.
type stripe struct {
	counters
	_ [88]byte
}

// Entry holds one fingerprint's lock-free execution counters. Callers caching
// a prepared statement can hold the Entry and its owning Table to bypass the
// raw-SQL cache and open-addressed lookup on repeated executions.
type Entry struct {
	key    key
	query  string
	inline counters
	shards atomic.Pointer[[statsShards]stripe]
	_      [56]byte
}

// QueryID returns the 64-bit normalized fingerprint identifier for e.
func (e *Entry) QueryID() int64 { return e.key.queryID }

// Query returns the retained (possibly UTF-8-truncated) normalized SQL text.
func (e *Entry) Query() string { return e.query }

func (e *Entry) ensureShards() *[statsShards]stripe {
	if sp := e.shards.Load(); sp != nil {
		return sp
	}
	next := new([statsShards]stripe)
	for i := range next {
		next[i].minNanos.Store(math.MaxUint64)
	}
	if e.shards.CompareAndSwap(nil, next) {
		return next
	}
	return e.shards.Load()
}

// RecordShard records one execution on the specified shard index.
func (e *Entry) RecordShard(shardIdx uint64, dur time.Duration, rows int64) {
	var nanos uint64
	if dur > 0 {
		nanos = uint64(dur.Nanoseconds())
	}
	if sp := e.shards.Load(); sp != nil {
		sp[shardIdx&(statsShards-1)].record(nanos, rows)
		return
	}
	if shardIdx != 0 {
		sp := e.ensureShards()
		sp[shardIdx&(statsShards-1)].record(nanos, rows)
		return
	}
	e.inline.record(nanos, rows)
}

func (e *Entry) totals() (calls, totalNanos, minNanos, maxNanos uint64, rows int64) {
	calls = e.inline.calls.Load()
	totalNanos = e.inline.totalNanos.Load()
	minNanos = e.inline.minNanos.Load()
	maxNanos = e.inline.maxNanos.Load()
	rows = e.inline.rows.Load()
	if sp := e.shards.Load(); sp != nil {
		for i := range sp {
			st := &sp[i]
			c := st.calls.Load()
			if c == 0 {
				continue
			}
			calls += c
			totalNanos += st.totalNanos.Load()
			rows += st.rows.Load()
			if mn := st.minNanos.Load(); mn < minNanos {
				minNanos = mn
			}
			if mx := st.maxNanos.Load(); mx > maxNanos {
				maxNanos = mx
			}
		}
	}
	if calls == 0 || minNanos == math.MaxUint64 {
		minNanos = 0
	}
	return calls, totalNanos, minNanos, maxNanos, rows
}

type slot struct {
	hash  uint64
	entry *Entry
}

// Table is an immutable copy-on-write snapshot of fingerprint entries.
type Table struct {
	slots []slot
	count int
}

func hashKey(k key) uint64 {
	h := mix64(uint64(k.queryID))
	if k.database != "" {
		h = mixString(h, k.database)
	}
	h ^= 0xff
	if k.user != "" {
		h = mixString(h, k.user)
	}
	return mix64(h)
}

func (t *Table) lookup(k key, h uint64) *Entry {
	if t == nil || len(t.slots) == 0 {
		return nil
	}
	mask := len(t.slots) - 1
	idx := int(h) & mask
	for {
		s := t.slots[idx]
		if s.entry == nil {
			return nil
		}
		if s.hash == h && s.entry.key == k {
			return s.entry
		}
		idx = (idx + 1) & mask
	}
}

func (t *Table) insert(h uint64, e *Entry) {
	mask := len(t.slots) - 1
	idx := int(h) & mask
	for t.slots[idx].entry != nil {
		idx = (idx + 1) & mask
	}
	t.slots[idx] = slot{hash: h, entry: e}
	t.count++
}

// Snapshot represents one aggregated row of statement execution statistics.
type Snapshot struct {
	QueryID       int64
	Database      string
	User          string
	Calls         uint64
	TotalNanos    uint64
	TotalExecTime float64 // milliseconds
	MinExecTime   float64 // milliseconds
	MaxExecTime   float64 // milliseconds
	MeanExecTime  float64 // milliseconds
	Rows          int64
	Query         string
}

// Registry maintains bounded, per-fingerprint SQL execution statistics.
// Steady-state recording of known fingerprints is lock-free and zero-alloc.
type Registry struct {
	table      atomic.Pointer[Table]
	rawCache   [rawSQLCacheSize]atomic.Pointer[rawCacheSlot]
	mu         sync.Mutex
	maxEntries int
}

// New creates a Registry bounded to maxEntries distinct fingerprints.
// Returns nil when maxEntries <= 0.
func New(maxEntries int) *Registry {
	if maxEntries <= 0 {
		return nil
	}
	r := &Registry{maxEntries: maxEntries}
	r.table.Store(&Table{})
	return r
}

// CurrentTable returns the active snapshot Table pointer for fast cached-handle
// validation.
func (r *Registry) CurrentTable() *Table {
	if r == nil {
		return nil
	}
	return r.table.Load()
}

// Record records one statement execution on shard 0.
func (r *Registry) Record(database, user, rawSQL string, dur time.Duration, rows int64) {
	_, _ = r.RecordShard(database, user, rawSQL, 0, dur, rows)
}

// RecordBorrowed records one execution whose rawSQL aliases a reused buffer;
// it never caches the raw string pointer in rawCache.
func (r *Registry) RecordBorrowed(database, user, rawSQL string, dur time.Duration, rows int64) {
	if r == nil || r.maxEntries <= 0 || rawSQL == "" {
		return
	}
	if queryID, ok := HashNormalizedSQL(rawSQL); ok {
		r.recordQuery(key{database: database, user: user, queryID: queryID}, rawSQL, 0, dur, rows)
	}
}

// RecordShard records one execution on shardIdx and returns the current Table
// and Entry so prepared-statement caches can bypass future lookups.
func (r *Registry) RecordShard(database, user, rawSQL string, shardIdx uint64, dur time.Duration, rows int64) (*Table, *Entry) {
	if r == nil || r.maxEntries <= 0 || rawSQL == "" {
		return nil, nil
	}
	var queryID int64
	var ok bool
	if len(rawSQL) <= maxQueryBytes {
		idx := rawSQLCacheIndex(rawSQL)
		if cs := r.rawCache[idx].Load(); cs != nil && cs.raw == rawSQL {
			queryID, ok = cs.queryID, cs.ok
		} else {
			queryID, ok = HashNormalizedSQL(rawSQL)
			r.rawCache[idx].Store(&rawCacheSlot{raw: rawSQL, queryID: queryID, ok: ok})
		}
	} else {
		queryID, ok = HashNormalizedSQL(rawSQL)
	}
	if !ok {
		return nil, nil
	}
	return r.recordQuery(key{database: database, user: user, queryID: queryID}, rawSQL, shardIdx, dur, rows)
}

func (r *Registry) recordQuery(k key, rawSQL string, shardIdx uint64, dur time.Duration, rows int64) (*Table, *Entry) {
	h := hashKey(k)
	if tbl := r.table.Load(); tbl != nil {
		if entry := tbl.lookup(k, h); entry != nil {
			entry.RecordShard(shardIdx, dur, rows)
			return tbl, entry
		}
	}

	var stack [256]byte
	_, norm := normalizeSQLCapped(stack[:0], rawSQL, maxQueryBytes+utf8.UTFMax)

	r.mu.Lock()
	defer r.mu.Unlock()

	cur := r.table.Load()
	if cur != nil {
		if entry := cur.lookup(k, h); entry != nil {
			entry.RecordShard(shardIdx, dur, rows)
			return cur, entry
		}
	}

	curCount := 0
	if cur != nil {
		curCount = cur.count
	}
	var victim *Entry
	evict := curCount >= r.maxEntries
	if evict && cur != nil {
		var victimCalls uint64 = math.MaxUint64
		var victimTotal uint64 = math.MaxUint64
		first := true
		for i := range cur.slots {
			e := cur.slots[i].entry
			if e == nil {
				continue
			}
			c, tot, _, _, _ := e.totals()
			if first || c < victimCalls || (c == victimCalls && (tot < victimTotal || (tot == victimTotal && e.key.queryID < victim.key.queryID))) {
				first = false
				victim = e
				victimCalls = c
				victimTotal = tot
			}
		}
	}

	nextCount := curCount + 1
	if evict {
		nextCount = curCount
	}
	nextTable := &Table{slots: make([]slot, nextPow2(nextCount*2))}
	if cur != nil {
		for i := range cur.slots {
			s := cur.slots[i]
			if s.entry == nil || (evict && s.entry == victim) {
				continue
			}
			nextTable.insert(s.hash, s.entry)
		}
	}

	entry := &Entry{
		key:   k,
		query: truncateUTF8Bytes(norm, maxQueryBytes),
	}
	entry.inline.minNanos.Store(math.MaxUint64)
	entry.RecordShard(shardIdx, dur, rows)
	nextTable.insert(h, entry)
	r.table.Store(nextTable)
	return nextTable, entry
}

// Reset drops all retained entries and clears the raw-SQL cache.
func (r *Registry) Reset() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.table.Store(&Table{})
	for i := range r.rawCache {
		r.rawCache[i].Store(nil)
	}
	r.mu.Unlock()
}

// Snapshot returns aggregated statistics sorted by descending TotalNanos, then
// descending Calls, then ascending QueryID.
func (r *Registry) Snapshot() []Snapshot {
	if r == nil {
		return nil
	}
	tbl := r.table.Load()
	if tbl == nil || tbl.count == 0 {
		return nil
	}
	out := make([]Snapshot, 0, tbl.count)
	for i := range tbl.slots {
		e := tbl.slots[i].entry
		if e == nil {
			continue
		}
		calls, totalNanos, minNanos, maxNanos, rows := e.totals()
		if calls == 0 {
			continue
		}
		totalMs := float64(totalNanos) / 1e6
		out = append(out, Snapshot{
			QueryID:       e.key.queryID,
			Database:      e.key.database,
			User:          e.key.user,
			Calls:         calls,
			TotalNanos:    totalNanos,
			TotalExecTime: totalMs,
			MinExecTime:   float64(minNanos) / 1e6,
			MaxExecTime:   float64(maxNanos) / 1e6,
			MeanExecTime:  totalMs / float64(calls),
			Rows:          rows,
			Query:         e.query,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalNanos != out[j].TotalNanos {
			return out[i].TotalNanos > out[j].TotalNanos
		}
		if out[i].Calls != out[j].Calls {
			return out[i].Calls > out[j].Calls
		}
		return out[i].QueryID < out[j].QueryID
	})
	return out
}

type sqlNormSink struct {
	buf        []byte
	collect    bool
	maxCollect int
	h          uint64
	count      int
	trimH      uint64
	trimCount  int
}

func (s *sqlNormSink) writeByte(b byte) {
	if s.collect && (s.maxCollect <= 0 || len(s.buf) < s.maxCollect) {
		s.buf = append(s.buf, b)
	}
	s.h ^= uint64(b)
	s.h *= fnvPrime64
	s.count++
	if b != ';' && b != ' ' {
		s.trimH = s.h
		s.trimCount = s.count
	}
}

func (s *sqlNormSink) writePlaceholder() {
	s.writeByte('$')
	s.writeByte('?')
}

func (s *sqlNormSink) writeString(str string) {
	for i := range len(str) {
		s.writeByte(str[i])
	}
}

func (s *sqlNormSink) finishID() (int64, bool) {
	if s.trimCount == 0 {
		return 0, false
	}
	if id := int64(s.trimH); id != 0 {
		return id, true
	}
	return 1, true
}

// HashNormalizedSQL computes the FNV-1a queryID of normalized raw SQL in a
// single streaming pass with zero heap allocations.
func HashNormalizedSQL(raw string) (int64, bool) {
	sink := sqlNormSink{h: fnvOffset64}
	sink.scan(raw)
	return sink.finishID()
}

// NormalizeSQL normalizes raw SQL by replacing literal values with "$?",
// collapsing whitespace and stripping comments, and returns (queryID, dst).
func NormalizeSQL(dst []byte, raw string) (int64, []byte) {
	return normalizeSQLCapped(dst, raw, 0)
}

func normalizeSQLCapped(dst []byte, raw string, maxCollect int) (int64, []byte) {
	baseLen := len(dst)
	sink := sqlNormSink{buf: dst, collect: true, maxCollect: maxCollect, h: fnvOffset64}
	sink.scan(raw)
	id, ok := sink.finishID()
	if !ok {
		return 0, sink.buf[:baseLen]
	}
	if maxLen := baseLen + sink.trimCount; maxLen < len(sink.buf) {
		sink.buf = sink.buf[:maxLen]
	}
	return id, sink.buf
}

func (sink *sqlNormSink) scan(raw string) {
	n := len(raw)
	i := 0
	pendingSpace := false
	prevWasIdent := false

	emitSpace := func() {
		if sink.count > 0 {
			pendingSpace = true
		}
		prevWasIdent = false
	}
	flushSpace := func() {
		if pendingSpace && sink.count > 0 {
			sink.writeByte(' ')
			pendingSpace = false
		}
	}

	for i < n {
		c := raw[i]
		if isSQLSpace(c) {
			emitSpace()
			i++
			continue
		}
		if c == '-' && i+1 < n && raw[i+1] == '-' {
			emitSpace()
			i, _ = pgscan.SkipLineCommentCancelable(raw, i, nil)
			continue
		}
		if c == '/' && i+1 < n && raw[i+1] == '*' {
			emitSpace()
			i, _, _ = pgscan.SkipBlockCommentCancelable(raw, i, nil)
			continue
		}
		if (c == 'E' || c == 'e') && !prevWasIdent && i+1 < n && raw[i+1] == '\'' {
			flushSpace()
			sink.writePlaceholder()
			i += 2
			for i < n {
				if raw[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if raw[i] == '\'' {
					i++
					if i < n && raw[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			prevWasIdent = false
			continue
		}
		if c == '\'' {
			flushSpace()
			sink.writePlaceholder()
			i, _ = pgscan.SkipQuotedCancelable(raw, i, '\'', nil)
			prevWasIdent = false
			continue
		}
		if c == '"' {
			flushSpace()
			start := i
			i, _ = pgscan.SkipQuotedCancelable(raw, i, '"', nil)
			sink.writeString(raw[start:i])
			prevWasIdent = true
			continue
		}
		if c == '$' {
			if end, ok, _ := pgscan.SkipDollarQuotedCancelable(raw, i, nil); ok {
				flushSpace()
				sink.writePlaceholder()
				i = end
				prevWasIdent = false
				continue
			}
			flushSpace()
			sink.writeByte('$')
			i++
			for i < n && raw[i] >= '0' && raw[i] <= '9' {
				sink.writeByte(raw[i])
				i++
			}
			prevWasIdent = true
			continue
		}
		if !prevWasIdent && ((c >= '0' && c <= '9') || (c == '.' && i+1 < n && raw[i+1] >= '0' && raw[i+1] <= '9')) {
			flushSpace()
			sink.writePlaceholder()
			i = skipSQLNumber(raw, i)
			prevWasIdent = false
			continue
		}
		if pgscan.IsWordByte(c) {
			flushSpace()
			sink.writeByte(c)
			i++
			prevWasIdent = true
			continue
		}
		flushSpace()
		sink.writeByte(c)
		i++
		prevWasIdent = false
	}
}

func skipSQLNumber(s string, i int) int {
	n := len(s)
	if i+1 < n && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		i += 2
		for i < n && ((s[i] >= '0' && s[i] <= '9') || (s[i] >= 'a' && s[i] <= 'f') || (s[i] >= 'A' && s[i] <= 'F') || s[i] == '_') {
			i++
		}
		return i
	}
	for i < n && ((s[i] >= '0' && s[i] <= '9') || s[i] == '_') {
		i++
	}
	if i < n && s[i] == '.' {
		i++
		for i < n && ((s[i] >= '0' && s[i] <= '9') || s[i] == '_') {
			i++
		}
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < n && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if j < n && s[j] >= '0' && s[j] <= '9' {
			i = j + 1
			for i < n && ((s[i] >= '0' && s[i] <= '9') || s[i] == '_') {
				i++
			}
		}
	}
	return i
}

func truncateUTF8Bytes(b []byte, maxBytes int) string {
	if len(b) <= maxBytes {
		return string(b)
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(b[end]) {
		end--
	}
	return string(b[:end])
}
