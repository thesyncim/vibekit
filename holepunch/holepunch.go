// Package holepunch provides bounded, fair, three-source sparse-file
// deallocation scheduling (fallocate FALLOC_FL_PUNCH_HOLE on Linux,
// fcntl F_PUNCHHOLE on Darwin).
//
// It decouples candidate discovery (which callers typically run under a brief
// reader fence) from validation and filesystem deallocation syscalls (which run
// after releasing the reader fence). A fixed-size open-addressed completion
// table prevents redundant punches over already-reclaimed identities while a
// three-source round-robin budget and partial-extent cursor guarantee forward
// progress without allowing any single source or oversized extent to monopolize
// a durability boundary.
package holepunch

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sync/atomic"
	"time"
)

const (
	// CandidateRuns bounds the fragmented physical runs inspected at one
	// durability boundary across all three sources.
	CandidateRuns = 64
	// SelectedCalls bounds the number of deallocation syscalls executed at one
	// durability boundary.
	SelectedCalls = 6
	// SelectedBytes bounds the total bytes deallocated at one durability
	// boundary independently of fragmentation.
	SelectedBytes = uint64(20 << 20)
	// MaxAttempts bounds EINTR retries for one platform hole-punch call.
	MaxAttempts = 4
	// CandidateWindow bounds the adjacent free identities collapsed into runs
	// at one boundary.
	CandidateWindow = 1024
	// SourceCount is the number of independent candidate sources (reusable,
	// pending, absorbed).
	SourceCount = 3
	// FairBytes is the per-source coalescing and chunk ceiling.
	FairBytes = SelectedBytes / SourceCount
	// OffsetSweepDone marks a completed offset-sorted sweep cursor.
	OffsetSweepDone = ^uint64(0)
	// CompletionSlots is the fixed open-addressed completion table size (2x
	// CandidateWindow).
	CompletionSlots = 2048
	// MinBackoff is the default initial backoff after a transient punch error.
	MinBackoff = 100 * time.Millisecond
	// MaxBackoff caps exponential backoff after repeated transient errors.
	MaxBackoff = 30 * time.Second
)

// ErrCorruptExtent reports an invalid, unaligned, out-of-bounds, oversized
// coalesced, or overlapping hole-punch candidate.
var ErrCorruptExtent = errors.New("holepunch: corrupt extent")

// Extent identifies one page-aligned physical byte range retired at
// RetiredGeneration. It mirrors storeio.FreeExtent so callers can convert
// without allocating.
type Extent struct {
	Offset            uint64
	Length            uint64
	RetiredGeneration uint64
}

// Cursor tracks position inside a generation-ordered pending source without
// depending on array indices.
type Cursor struct {
	After Extent
}

// PunchFunc performs one platform deallocation call on [offset, offset+length).
type PunchFunc func(file *os.File, offset, length uint64) (supported bool, err error)

// AppendPendingFunc appends up to limit punchable extents strictly after
// cursor for (current, fallback) and reports whether the prefix is exhausted.
// The callback may use dst only during the call. It must not retain it.
type AppendPendingFunc func(
	dst []Extent,
	current, fallback uint64,
	cursor Cursor,
	limit int,
) ([]Extent, Cursor, bool)

// Metrics captures atomic hole-punch scheduler counters.
type Metrics struct {
	Ranges        uint64
	Bytes         uint64
	Errors        uint64
	Unsupported   uint64
	SkippedRanges uint64
}

type partialState struct {
	extent    Extent
	completed uint64
}

// Batch holds one bounded discovery-and-execution pass. Callers reuse their
// scratch slice via Batch.Ranges and clear it after Execute returns.
type Batch struct {
	Ranges            []Extent
	Limit             int
	ReusableCursor    uint64
	PendingCursor     Cursor
	AbsorbedCursor    uint64
	Source            int
	CurrentGeneration uint64
	FallbackGen       uint64
	PhysicalFileEnd   uint64
	LogicalFileEnd    uint64

	candidateRanges  [CandidateRuns][2]int
	candidateSources [CandidateRuns]uint8
	sourceCandidates [SourceCount]int
	completed        [CandidateWindow]bool
	sourceActive     [SourceCount]bool
	activeCount      int
	candidateCount   int
	sourceByteBudget [SourceCount]uint64
	physical         [CandidateRuns]Extent
	deferred         [CandidateRuns]bool
	partialCandidate [CandidateRuns]bool
	partialFinishes  [CandidateRuns]bool
	partialProgress  [CandidateRuns]uint64
	attempted        [CandidateRuns]bool
	sourceResolved   [SourceCount]int
	selected         int
	selectedBytes    uint64
}

// BatchInput supplies the read-only source snapshots and file metadata needed
// for one scheduling pass.
type BatchInput struct {
	File               *os.File
	Scratch            []Extent
	DataStart          uint64
	PageSize           uint64
	PhysicalFileEnd    uint64
	LogicalFileEnd     uint64
	CurrentGeneration  uint64
	FallbackGeneration uint64
	Reusable           []Extent
	Absorbed           []Extent
	AppendPending      AppendPendingFunc
}

// Scheduler retains bounded cursor, partial-extent, completion, backoff, and
// metric state across durability boundaries. Callers serialize mutating calls
// with their writer lock.
type Scheduler struct {
	// Source discovery borrows one extent at a time under the writer lock.
	probe             [1]Extent
	completions       [CompletionSlots]Extent
	completionVictim  uint64
	reusableCursor    uint64
	pendingCursor     Cursor
	absorbedCursor    uint64
	candidateSource   uint8
	partials          [SourceCount]partialState
	generation        uint64
	disabled          bool
	consecutiveErrors int
	backoffUntil      time.Time
	baseBackoff       time.Duration
	nowFn             func() time.Time
	punchFn           PunchFunc
	candidateFencedFn func()

	ranges        atomic.Uint64
	bytes         atomic.Uint64
	errors        atomic.Uint64
	unsupported   atomic.Uint64
	skippedRanges atomic.Uint64
}

// SetPunchFunc overrides the platform deallocation call (useful for tests).
func (s *Scheduler) SetPunchFunc(fn PunchFunc) { s.punchFn = fn }

// SetNowFunc overrides time.Now for deterministic backoff tests.
func (s *Scheduler) SetNowFunc(fn func() time.Time) { s.nowFn = fn }

// SetBaseBackoff overrides MinBackoff for deterministic backoff tests.
func (s *Scheduler) SetBaseBackoff(d time.Duration) { s.baseBackoff = d }

// SetCandidateFencedHook installs an optional hook invoked immediately after
// candidate discovery completes (while the caller still holds its fence).
func (s *Scheduler) SetCandidateFencedHook(fn func()) { s.candidateFencedFn = fn }

// Disabled reports whether hole punching was permanently disabled after an
// unsupported platform response.
func (s *Scheduler) Disabled() bool { return s != nil && s.disabled }

// Generation returns the highest authoritative generation recorded.
func (s *Scheduler) Generation() uint64 {
	if s == nil {
		return 0
	}
	return s.generation
}

// ReusableCursor returns the current offset-sweep cursor for the reusable
// source.
func (s *Scheduler) ReusableCursor() uint64 {
	if s == nil {
		return 0
	}
	return s.reusableCursor
}

// PendingCursor returns the current cursor for the pending source.
func (s *Scheduler) PendingCursor() Cursor {
	if s == nil {
		return Cursor{}
	}
	return s.pendingCursor
}

// AbsorbedCursor returns the current index cursor for the absorbed source.
func (s *Scheduler) AbsorbedCursor() uint64 {
	if s == nil {
		return 0
	}
	return s.absorbedCursor
}

// SetCursors explicitly sets the three source cursors (for tests or restore).
func (s *Scheduler) SetCursors(reusable uint64, pending Cursor, absorbed uint64) {
	s.reusableCursor = reusable
	s.pendingCursor = pending
	s.absorbedCursor = absorbed
}

// ResetAbsorbedCursor resets the absorbed-retirement index cursor to zero.
func (s *Scheduler) ResetAbsorbedCursor() { s.absorbedCursor = 0 }

// InBackoff reports whether transient errors have temporarily paused punching.
func (s *Scheduler) InBackoff() bool {
	return s != nil && !s.backoffUntil.IsZero() && s.now().Before(s.backoffUntil)
}

// CanRun reports whether the scheduler is eligible to run for generation.
func (s *Scheduler) CanRun(generation uint64) bool {
	return s != nil && generation != 0 && !s.disabled &&
		!s.InBackoff() && generation > s.generation
}

// RecordGeneration advances the recorded authoritative generation if
// authority is higher and the scheduler is not in backoff.
func (s *Scheduler) RecordGeneration(authority uint64) {
	if s != nil && authority > s.generation && !s.InBackoff() {
		s.generation = authority
	}
}

// Metrics returns a snapshot of the scheduler's atomic counters.
func (s *Scheduler) Metrics() Metrics {
	if s == nil {
		return Metrics{}
	}
	return Metrics{
		Ranges:        s.ranges.Load(),
		Bytes:         s.bytes.Load(),
		Errors:        s.errors.Load(),
		Unsupported:   s.unsupported.Load(),
		SkippedRanges: s.skippedRanges.Load(),
	}
}

// RewindReusable makes a newly added or coalesced physical range visible to
// the offset sweep without discarding progress below offset.
func (s *Scheduler) RewindReusable(offset uint64) {
	if s == nil || offset == 0 || s.reusableCursor == 0 {
		return
	}
	if s.reusableCursor == OffsetSweepDone || offset < s.reusableCursor {
		s.reusableCursor = offset
	}
}

func (s *Scheduler) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Scheduler) recordTransientError() {
	s.consecutiveErrors++
	base := s.baseBackoff
	if base <= 0 {
		base = MinBackoff
	}
	shift := min(s.consecutiveErrors-1, 9)
	backoff := base << shift
	if backoff <= 0 || backoff > MaxBackoff {
		backoff = MaxBackoff
	}
	s.backoffUntil = s.now().Add(backoff)
}

func completionSlot(extent Extent) int {
	hash := extent.Offset ^ extent.Length<<17 ^ extent.Length>>47 ^
		extent.RetiredGeneration*0x9e3779b97f4a7c15
	hash ^= hash >> 30
	hash *= 0xbf58476d1ce4e5b9
	hash ^= hash >> 27
	return int(hash & (CompletionSlots - 1))
}

// Completed reports whether extent is currently recorded in the completion set.
func (s *Scheduler) Completed(extent Extent) bool {
	base := completionSlot(extent)
	for probe := range CompletionSlots {
		entry := s.completions[(base+probe)&(CompletionSlots-1)]
		if entry.RetiredGeneration == 0 {
			return false
		}
		if entry == extent {
			return true
		}
	}
	return false
}

// RememberCompletion records extent in the open-addressed completion set.
func (s *Scheduler) RememberCompletion(extent Extent) {
	base := completionSlot(extent)
	for probe := range CompletionSlots {
		entry := &s.completions[(base+probe)&(CompletionSlots-1)]
		if *entry == extent || entry.RetiredGeneration == 0 {
			*entry = extent
			return
		}
	}
	way := int(s.completionVictim % CompletionSlots)
	s.completionVictim++
	s.completions[way] = extent
}

// ClearCompletions clears the completion table.
func (s *Scheduler) ClearCompletions() {
	clear(s.completions[:])
	s.completionVictim = 0
}

// AppendOffsetWindow copies one non-circular fixed window from an
// offset-sorted slice starting at or after cursor.
func AppendOffsetWindow(dst, src []Extent, cursor uint64, limit int) ([]Extent, uint64) {
	if limit <= 0 || len(dst) == cap(dst) || cursor == OffsetSweepDone {
		return dst, cursor
	}
	if len(src) == 0 {
		return dst, OffsetSweepDone
	}
	start := 0
	if cursor != 0 {
		low, high := 0, len(src)
		for low < high {
			middle := int(uint(low+high) >> 1)
			if src[middle].Offset < cursor {
				low = middle + 1
			} else {
				high = middle
			}
		}
		if low == len(src) {
			return dst, OffsetSweepDone
		}
		start = low
	}
	copied := min(len(src)-start, limit, cap(dst)-len(dst))
	dst = append(dst, src[start:start+copied]...)
	if start+copied == len(src) {
		return dst, OffsetSweepDone
	}
	return dst, src[start+copied].Offset
}

// AppendIndexWindow copies one bounded window from an append-only slice
// starting at cursor.
func AppendIndexWindow(dst, src []Extent, cursor uint64, limit int) ([]Extent, uint64) {
	if len(src) == 0 || limit <= 0 || len(dst) == cap(dst) {
		return dst, cursor
	}
	if cursor >= uint64(len(src)) {
		return dst, uint64(len(src))
	}
	start := int(cursor)
	copied := min(len(src)-start, limit, cap(dst)-len(dst))
	dst = append(dst, src[start:start+copied]...)
	return dst, uint64(start + copied)
}

// Adjacent reports whether left immediately precedes right without overflow.
func Adjacent(left, right Extent) bool {
	return left.Length != 0 &&
		left.Offset <= ^uint64(0)-left.Length &&
		left.Offset+left.Length == right.Offset
}

// RunContinues reports whether right can be coalesced onto a run of runBytes
// ending at left without exceeding FairBytes.
func RunContinues(left, right Extent, runBytes uint64) bool {
	return Adjacent(left, right) &&
		runBytes <= FairBytes &&
		right.Length <= FairBytes-runBytes
}

// CandidatePrefix returns the prefix of identities and coalesced runs fitting
// within rangeLimit while treating completed identities as run boundaries.
func CandidatePrefix(src []Extent, completed []bool, rangeLimit int) (identities, ranges int) {
	if len(src) == 0 || rangeLimit <= 0 {
		return 0, 0
	}
	open := false
	runBytes := uint64(0)
	var previous Extent
	for rank, extent := range src {
		if rank < len(completed) && completed[rank] {
			open = false
			runBytes = 0
			continue
		}
		if open && RunContinues(previous, extent, runBytes) {
			previous = extent
			runBytes += extent.Length
			continue
		}
		if ranges == rangeLimit {
			return rank, ranges
		}
		ranges++
		open = true
		previous = extent
		runBytes = extent.Length
	}
	return len(src), ranges
}

// ValidateExtent verifies alignment, non-zero size/generation, int64 bounds,
// and fileEnd containment.
func ValidateExtent(extent Extent, dataStart, pageSize, fileEnd uint64) error {
	if pageSize == 0 || extent.Offset < dataStart || extent.Length == 0 ||
		extent.RetiredGeneration == 0 ||
		extent.Offset%pageSize != 0 || extent.Length%pageSize != 0 ||
		extent.Offset > math.MaxInt64 || extent.Length > math.MaxInt64 ||
		extent.Offset > ^uint64(0)-extent.Length {
		return fmt.Errorf("%w: invalid extent %+v", ErrCorruptExtent, extent)
	}
	end := extent.Offset + extent.Length
	if end > fileEnd || end > math.MaxInt64 {
		return fmt.Errorf("%w: out-of-bounds extent %+v fileEnd=%d", ErrCorruptExtent, extent, fileEnd)
	}
	return nil
}

// Discover copies a bounded, fair three-source candidate window into batch.
// Callers hold their reader fence during Discover and release it before
// calling Execute.
func (s *Scheduler) Discover(b *Batch, in BatchInput) {
	*b = Batch{
		Ranges:            in.Scratch[:0],
		Limit:             min(cap(in.Scratch), CandidateWindow),
		ReusableCursor:    s.reusableCursor,
		PendingCursor:     s.pendingCursor,
		AbsorbedCursor:    s.absorbedCursor,
		Source:            int(s.candidateSource % SourceCount),
		CurrentGeneration: in.CurrentGeneration,
		FallbackGen:       in.FallbackGeneration,
		PhysicalFileEnd:   in.PhysicalFileEnd,
		LogicalFileEnd:    max(in.PhysicalFileEnd, in.LogicalFileEnd),
	}
	s.probeSources(b, in)
	remainingIdentities := b.Limit
	remainingRuns := CandidateRuns
	for round := 0; round < SourceCount &&
		b.activeCount != 0 && remainingIdentities != 0 && remainingRuns != 0; round++ {
		roundActive := b.activeCount
		roundIdentities := remainingIdentities
		roundRuns := remainingRuns
		activeRank := 0
		progress := false
		for turn := 0; turn < SourceCount; turn++ {
			candidateSource := (b.Source + turn) % SourceCount
			if !b.sourceActive[candidateSource] {
				continue
			}
			identityShare := roundIdentities / roundActive
			if activeRank < roundIdentities%roundActive {
				identityShare++
			}
			runShare := roundRuns / roundActive
			if activeRank < roundRuns%roundActive {
				runShare++
			}
			activeRank++
			identities, runs, done := s.appendSource(b, in, candidateSource, identityShare, runShare)
			remainingIdentities -= identities
			remainingRuns -= runs
			progress = progress || identities != 0 || runs != 0
			if done {
				b.sourceActive[candidateSource] = false
				b.activeCount--
			}
		}
		if !progress {
			break
		}
	}
	if s.candidateFencedFn != nil {
		s.candidateFencedFn()
	}
}

func (s *Scheduler) probeSources(b *Batch, in BatchInput) {
	for turn := 0; turn < SourceCount; turn++ {
		candidateSource := (b.Source + turn) % SourceCount
		switch candidateSource {
		case 0:
			copied, next := AppendOffsetWindow(s.probe[:0], in.Reusable, b.ReusableCursor, 1)
			b.sourceActive[candidateSource] = len(copied) != 0
			if !b.sourceActive[candidateSource] {
				b.ReusableCursor = next
			}
		case 1:
			if in.AppendPending == nil {
				b.sourceActive[candidateSource] = false
			} else {
				copied, next, _ := in.AppendPending(s.probe[:0], b.CurrentGeneration, b.FallbackGen, b.PendingCursor, 1)
				b.sourceActive[candidateSource] = len(copied) != 0
				if !b.sourceActive[candidateSource] {
					b.PendingCursor = next
				}
			}
		case 2:
			copied, next := AppendIndexWindow(s.probe[:0], in.Absorbed, b.AbsorbedCursor, 1)
			b.sourceActive[candidateSource] = len(copied) != 0
			if !b.sourceActive[candidateSource] {
				b.AbsorbedCursor = next
			}
		}
		if b.sourceActive[candidateSource] {
			b.activeCount++
		}
	}
}

func (s *Scheduler) appendSource(
	b *Batch, in BatchInput, candidateSource, identityLimit, rangeLimit int,
) (identities, candidateRuns int, done bool) {
	if identityLimit <= 0 || rangeLimit <= 0 {
		return 0, 0, false
	}
	before := len(b.Ranges)
	beforeReusable, beforePending, beforeAbsorbed := b.ReusableCursor, b.PendingCursor, b.AbsorbedCursor
	appendFn := func(limit int) bool {
		switch candidateSource {
		case 0:
			b.Ranges, b.ReusableCursor = AppendOffsetWindow(b.Ranges, in.Reusable, beforeReusable, limit)
			return b.ReusableCursor == OffsetSweepDone
		case 1:
			if in.AppendPending == nil {
				return true
			}
			var finished bool
			b.Ranges, b.PendingCursor, finished = in.AppendPending(
				b.Ranges, b.CurrentGeneration, b.FallbackGen, beforePending, limit,
			)
			return finished
		default:
			b.Ranges, b.AbsorbedCursor = AppendIndexWindow(b.Ranges, in.Absorbed, beforeAbsorbed, limit)
			return b.AbsorbedCursor >= uint64(len(in.Absorbed))
		}
	}
	done = appendFn(identityLimit)
	for rank := before; rank < len(b.Ranges); rank++ {
		b.completed[rank] = s.Completed(b.Ranges[rank])
	}
	if kept, _ := CandidatePrefix(b.Ranges[before:], b.completed[before:len(b.Ranges)], rangeLimit); kept < len(b.Ranges)-before {
		if candidateSource == 2 {
			b.Ranges = b.Ranges[:before+kept]
			b.AbsorbedCursor = beforeAbsorbed + uint64(kept)
		} else {
			b.Ranges = b.Ranges[:before]
			appendFn(kept)
			for rank := before; rank < len(b.Ranges); rank++ {
				b.completed[rank] = s.Completed(b.Ranges[rank])
			}
		}
		done = false
	}
	identities = len(b.Ranges) - before
	candidateRuns = recordCandidateRuns(b, candidateSource, before)
	return identities, candidateRuns, done
}

func recordCandidateRuns(b *Batch, candidateSource, before int) int {
	candidateRuns := 0
	first, previous := -1, -1
	runBytes := uint64(0)
	for rank := before; rank <= len(b.Ranges); rank++ {
		completed := rank < len(b.Ranges) && b.completed[rank]
		if completed {
			if first >= 0 {
				b.candidateRanges[b.candidateCount] = [2]int{first, rank}
				b.candidateSources[b.candidateCount] = uint8(candidateSource)
				b.candidateCount++
				candidateRuns++
				b.sourceCandidates[candidateSource]++
				first, previous, runBytes = -1, -1, 0
			}
			continue
		}
		if rank != len(b.Ranges) && first < 0 {
			first, previous = rank, rank
			runBytes = b.Ranges[rank].Length
			continue
		}
		if rank != len(b.Ranges) && previous >= 0 &&
			RunContinues(b.Ranges[previous], b.Ranges[rank], runBytes) {
			previous = rank
			runBytes += b.Ranges[rank].Length
			continue
		}
		if first >= 0 {
			b.candidateRanges[b.candidateCount] = [2]int{first, rank}
			b.candidateSources[b.candidateCount] = uint8(candidateSource)
			b.candidateCount++
			candidateRuns++
			b.sourceCandidates[candidateSource]++
		}
		if rank != len(b.Ranges) {
			first, previous = rank, rank
			runBytes = b.Ranges[rank].Length
		}
	}
	return candidateRuns
}

// Execute validates, coalesces, budgets, sorts, and punches candidates from b.
// Callers must release their reader fence before calling Execute so syscalls
// never block new readers.
func (s *Scheduler) Execute(file *os.File, b *Batch, dataStart, pageSize uint64) error {
	s.refreshCompletions(b)
	if len(b.Ranges) == 0 || b.candidateCount == 0 {
		s.reusableCursor = b.ReusableCursor
		s.pendingCursor = b.PendingCursor
		s.absorbedCursor = b.AbsorbedCursor
		s.candidateSource = uint8((b.Source + 1) % SourceCount)
		if len(b.Ranges) != 0 {
			clear(s.completions[:])
		}
		return nil
	}
	if err := validateAndCoalesceRuns(b, dataStart, pageSize); err != nil {
		return err
	}
	if err := s.planBudgetsAndPartials(b, pageSize); err != nil {
		return err
	}
	if !s.executeBatch(file, b) {
		return nil
	}
	s.finalizeCursors(b)
	return nil
}

func (s *Scheduler) refreshCompletions(b *Batch) {
	var retained [CandidateWindow]Extent
	retainedCount := 0
	for rank := range len(b.Ranges) {
		if b.completed[rank] {
			retained[retainedCount] = b.Ranges[rank]
			retainedCount++
		}
	}
	s.ClearCompletions()
	for rank := range retainedCount {
		s.RememberCompletion(retained[rank])
	}
}

func validateAndCoalesceRuns(b *Batch, dataStart, pageSize uint64) error {
	for candidate := 0; candidate < b.candidateCount; candidate++ {
		first, last := b.candidateRanges[candidate][0], b.candidateRanges[candidate][1]
		for rank := first; rank < last; rank++ {
			validationFileEnd := b.PhysicalFileEnd
			if b.candidateSources[candidate] != 1 {
				validationFileEnd = b.LogicalFileEnd
			}
			if err := ValidateExtent(b.Ranges[rank], dataStart, pageSize, validationFileEnd); err != nil {
				return err
			}
			if b.Ranges[rank].Offset+b.Ranges[rank].Length > b.PhysicalFileEnd {
				b.deferred[candidate] = true
			}
		}
		extent := b.Ranges[first]
		end := extent.Offset + extent.Length
		for rank := first + 1; rank < last; rank++ {
			next := b.Ranges[rank]
			if next.Offset != end {
				return fmt.Errorf("%w: non-adjacent range %+v after end %d", ErrCorruptExtent, next, end)
			}
			end += next.Length
			extent.RetiredGeneration = max(extent.RetiredGeneration, next.RetiredGeneration)
		}
		extent.Length = end - extent.Offset
		b.physical[candidate] = extent
	}
	for i := 0; i < b.candidateCount; i++ {
		iEnd := b.physical[i].Offset + b.physical[i].Length
		for j := 0; j < i; j++ {
			jEnd := b.physical[j].Offset + b.physical[j].Length
			if b.physical[i].Offset < jEnd && b.physical[j].Offset < iEnd {
				return fmt.Errorf("%w: overlapping candidates %+v and %+v", ErrCorruptExtent, b.physical[j], b.physical[i])
			}
		}
	}
	return nil
}

func (s *Scheduler) planBudgetsAndPartials(b *Batch, pageSize uint64) error {
	if pageSize == 0 {
		return fmt.Errorf("%w: zero page size", ErrCorruptExtent)
	}
	var activeSources [SourceCount]bool
	spendActiveCount := 0
	for candidate := 0; candidate < b.candidateCount; candidate++ {
		sourceIndex := int(b.candidateSources[candidate])
		if !b.deferred[candidate] && !activeSources[sourceIndex] {
			activeSources[sourceIndex] = true
			spendActiveCount++
		}
	}
	if spendActiveCount != 0 {
		budgetPages := SelectedBytes / pageSize
		activeRank := 0
		for turn := 0; turn < SourceCount; turn++ {
			candidateSource := (b.Source + turn) % SourceCount
			if !activeSources[candidateSource] {
				continue
			}
			pages := budgetPages / uint64(spendActiveCount)
			if uint64(activeRank) < budgetPages%uint64(spendActiveCount) {
				pages++
			}
			b.sourceByteBudget[candidateSource] = pages * pageSize
			activeRank++
		}
	}
	activeOversize := [SourceCount]int{-1, -1, -1}
	firstOversize := [SourceCount]int{-1, -1, -1}
	for candidate := 0; candidate < b.candidateCount; candidate++ {
		sourceIndex := int(b.candidateSources[candidate])
		if b.deferred[candidate] || b.physical[candidate].Length <= b.sourceByteBudget[sourceIndex] {
			continue
		}
		first, last := b.candidateRanges[candidate][0], b.candidateRanges[candidate][1]
		if last != first+1 {
			return fmt.Errorf("%w: oversized coalesced candidate %+v", ErrCorruptExtent, b.physical[candidate])
		}
		if firstOversize[sourceIndex] < 0 {
			firstOversize[sourceIndex] = candidate
		}
		partial := s.partials[sourceIndex]
		if partial.completed != 0 && partial.extent == b.Ranges[first] {
			activeOversize[sourceIndex] = candidate
		}
	}
	for sourceIndex := range SourceCount {
		if activeOversize[sourceIndex] < 0 {
			activeOversize[sourceIndex] = firstOversize[sourceIndex]
		}
	}
	for candidate := 0; candidate < b.candidateCount; candidate++ {
		sourceIndex := int(b.candidateSources[candidate])
		if b.physical[candidate].Length <= b.sourceByteBudget[sourceIndex] {
			continue
		}
		if candidate != activeOversize[sourceIndex] {
			b.deferred[candidate] = true
			continue
		}
		parent := b.Ranges[b.candidateRanges[candidate][0]]
		progress := uint64(0)
		partial := s.partials[sourceIndex]
		if partial.extent == parent && partial.completed < parent.Length {
			progress = partial.completed
		}
		chunk := min(parent.Length-progress, b.sourceByteBudget[sourceIndex])
		b.physical[candidate] = Extent{
			Offset:            parent.Offset + progress,
			Length:            chunk,
			RetiredGeneration: parent.RetiredGeneration,
		}
		b.partialCandidate[candidate] = true
		b.partialProgress[candidate] = progress
		b.partialFinishes[candidate] = progress+chunk == parent.Length
	}
	sortCandidatesDescending(b)
	return nil
}

func sortCandidatesDescending(b *Batch) {
	for left := 0; left < b.candidateCount; left++ {
		largest := left
		for right := left + 1; right < b.candidateCount; right++ {
			if b.physical[right].Length > b.physical[largest].Length {
				largest = right
			}
		}
		b.physical[left], b.physical[largest] = b.physical[largest], b.physical[left]
		b.candidateRanges[left], b.candidateRanges[largest] = b.candidateRanges[largest], b.candidateRanges[left]
		b.candidateSources[left], b.candidateSources[largest] = b.candidateSources[largest], b.candidateSources[left]
		b.deferred[left], b.deferred[largest] = b.deferred[largest], b.deferred[left]
		b.partialCandidate[left], b.partialCandidate[largest] = b.partialCandidate[largest], b.partialCandidate[left]
		b.partialFinishes[left], b.partialFinishes[largest] = b.partialFinishes[largest], b.partialFinishes[left]
		b.partialProgress[left], b.partialProgress[largest] = b.partialProgress[largest], b.partialProgress[left]
	}
}

func (s *Scheduler) selectAndPunchCandidate(file *os.File, b *Batch, candidate int) bool {
	extent := b.physical[candidate]
	first, last := b.candidateRanges[candidate][0], b.candidateRanges[candidate][1]
	if b.attempted[candidate] || b.deferred[candidate] ||
		b.selected == SelectedCalls ||
		extent.Length > SelectedBytes-b.selectedBytes {
		return true
	}
	b.attempted[candidate] = true
	constituents := b.Ranges[first:last]
	if b.partialCandidate[candidate] {
		constituents = nil
	}
	if !s.PunchConstituents(file, extent, constituents) {
		return false
	}
	b.selected++
	b.selectedBytes += extent.Length
	sourceIndex := int(b.candidateSources[candidate])
	if !b.partialCandidate[candidate] {
		b.sourceResolved[sourceIndex]++
		return true
	}
	parent := b.Ranges[first]
	if b.partialFinishes[candidate] {
		s.RememberCompletion(parent)
		s.partials[sourceIndex] = partialState{}
		b.sourceResolved[sourceIndex]++
		return true
	}
	s.partials[sourceIndex] = partialState{
		extent:    parent,
		completed: b.partialProgress[candidate] + extent.Length,
	}
	return true
}

func (s *Scheduler) executeBatch(file *os.File, b *Batch) bool {
	for turn := 0; turn < SourceCount; turn++ {
		candidateSource := (b.Source + turn) % SourceCount
		for candidate := 0; candidate < b.candidateCount; candidate++ {
			if int(b.candidateSources[candidate]) != candidateSource ||
				b.deferred[candidate] ||
				b.physical[candidate].Length > b.sourceByteBudget[candidateSource] {
				continue
			}
			if !s.selectAndPunchCandidate(file, b, candidate) {
				return false
			}
			break
		}
	}
	for candidate := 0; candidate < b.candidateCount; candidate++ {
		if !s.selectAndPunchCandidate(file, b, candidate) {
			return false
		}
	}
	return true
}

func (s *Scheduler) finalizeCursors(b *Batch) {
	allResolved := true
	for sourceIndex := range SourceCount {
		if b.sourceResolved[sourceIndex] != b.sourceCandidates[sourceIndex] {
			allResolved = false
			continue
		}
		switch sourceIndex {
		case 0:
			s.reusableCursor = b.ReusableCursor
		case 1:
			s.pendingCursor = b.PendingCursor
		case 2:
			s.absorbedCursor = b.AbsorbedCursor
		}
	}
	s.candidateSource = uint8((b.Source + 1) % SourceCount)
	if allResolved {
		s.ClearCompletions()
	}
}

// PunchExtent performs at most one deallocation call for a single durable free
// identity, returning true on a completion-table hit or successful punch.
func (s *Scheduler) PunchExtent(file *os.File, extent Extent) bool {
	if s != nil && s.Completed(extent) {
		return true
	}
	constituents := [1]Extent{extent}
	return s.PunchConstituents(file, extent, constituents[:])
}

// PunchConstituents deallocates one adjacent physical union, then records each
// exact source constituent it covered.
func (s *Scheduler) PunchConstituents(file *os.File, extent Extent, constituents []Extent) bool {
	if s == nil || s.disabled || s.InBackoff() {
		return false
	}
	punch := s.punchFn
	if punch == nil {
		punch = PunchHole
	}
	supported, punchErr := punch(file, extent.Offset, extent.Length)
	if !supported {
		s.disabled = true
		s.unsupported.Add(1)
		s.skippedRanges.Add(1)
		return false
	}
	if punchErr != nil {
		s.errors.Add(1)
		s.skippedRanges.Add(1)
		s.recordTransientError()
		return false
	}
	s.consecutiveErrors = 0
	s.backoffUntil = time.Time{}
	s.ranges.Add(1)
	s.bytes.Add(extent.Length)
	for _, constituent := range constituents {
		s.RememberCompletion(constituent)
	}
	return true
}
