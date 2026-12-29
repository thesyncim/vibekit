package pgcopy

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/thesyncim/vibekit/pgproto"
	"github.com/thesyncim/vibekit/textscan"
)

// DefaultBatchRows is the default row capacity per column-major slab emitted
// by ColumnarStage.
const DefaultBatchRows = 4096

// ColumnKind identifies the physical slab layout for one column.
type ColumnKind uint8

const (
	ColInt64 ColumnKind = iota
	ColFloat64
	ColBool
	ColBytes
)

// ColumnSpec describes the typed column slab and binary wire decoding rule for
// one COPY target column.
type ColumnSpec struct {
	Kind    ColumnKind
	IntBits uint8 // 16, 32, or 64 (0 defaults to 64) for ColInt64
	binKind BinaryKind
}

func SpecInt(bits uint8) ColumnSpec {
	k := BinInt8
	switch bits {
	case 16:
		k = BinInt2
	case 32:
		k = BinInt4
	default:
		bits = 64
	}
	return ColumnSpec{Kind: ColInt64, IntBits: bits, binKind: k}
}

func SpecFloat64() ColumnSpec     { return ColumnSpec{Kind: ColFloat64, binKind: BinFloat8} }
func SpecFloat32() ColumnSpec     { return ColumnSpec{Kind: ColFloat64, binKind: BinFloat4} }
func SpecFloatAny() ColumnSpec    { return ColumnSpec{Kind: ColFloat64, binKind: BinFloatAny} }
func SpecBool() ColumnSpec        { return ColumnSpec{Kind: ColBool, binKind: BinBool} }
func SpecText() ColumnSpec        { return ColumnSpec{Kind: ColBytes, binKind: BinText} }
func SpecBytea() ColumnSpec       { return ColumnSpec{Kind: ColBytes, binKind: BinBytea} }
func SpecUUID() ColumnSpec        { return ColumnSpec{Kind: ColBytes, binKind: BinUUID} }
func SpecDate() ColumnSpec        { return ColumnSpec{Kind: ColBytes, binKind: BinDate} }
func SpecTimestamp() ColumnSpec   { return ColumnSpec{Kind: ColBytes, binKind: BinTimestamp} }
func SpecTimestamptz() ColumnSpec { return ColumnSpec{Kind: ColBytes, binKind: BinTimestamptz} }
func SpecJSON() ColumnSpec        { return ColumnSpec{Kind: ColBytes, binKind: BinJSON} }
func SpecJSONB() ColumnSpec       { return ColumnSpec{Kind: ColBytes, binKind: BinJSONB} }

// StageOptions configures ColumnarStage decoding.
type StageOptions struct {
	Format       Format
	Delimiter    byte   // default '\t' for TEXT, ',' for CSV
	Quote        byte   // default '"' for CSV
	Escape       byte   // default '"' for CSV
	NullStr      string // default `\N` for TEXT, "" for CSV
	NullSet      bool   // distinguishes explicit empty NullStr from default
	Header       bool
	BatchRows    int // default DefaultBatchRows
	ValidateJSON func([]byte) bool
}

func (opts *StageOptions) setDefaults() {
	if opts.BatchRows <= 0 {
		opts.BatchRows = DefaultBatchRows
	}
	if opts.Format != FormatBinary {
		if opts.Delimiter == 0 {
			if opts.Format == FormatCSV {
				opts.Delimiter = ','
			} else {
				opts.Delimiter = '\t'
			}
		}
		if opts.Format == FormatCSV {
			if opts.Quote == 0 {
				opts.Quote = '"'
			}
			if opts.Escape == 0 {
				opts.Escape = opts.Quote
			}
		}
		if !opts.NullSet {
			if opts.Format == FormatText {
				opts.NullStr = `\N`
			} else {
				opts.NullStr = ""
			}
		}
	}
}

// ColumnSlab holds one column's values for up to BatchRows rows in contiguous
// column-major layout. Bit r in Nulls is 1 when row r is NULL. Slices remain
// valid only during the synchronous onBatch callback invocation.
type ColumnSlab struct {
	Kind      ColumnKind
	Ints      []int64
	Floats    []float64
	Bools     []bool
	Data      []byte
	Offsets   []uint32
	Nulls     []uint64
	NullCount int
}

// IsNull reports whether row is NULL.
func (c *ColumnSlab) IsNull(row int) bool {
	return (c.Nulls[row>>6] & (uint64(1) << (uint(row) & 63))) != 0
}

// BytesAt returns the flat arena slice for a non-null ColBytes row.
func (c *ColumnSlab) BytesAt(row int) []byte {
	return c.Data[c.Offsets[row]:c.Offsets[row+1]]
}

func (c *ColumnSlab) setNull(row int) {
	c.Nulls[row>>6] |= uint64(1) << (uint(row) & 63)
	c.NullCount++
}

func (c *ColumnSlab) setNullAt(row int) {
	c.setNull(row)
	if c.Kind == ColBytes {
		c.Offsets = append(c.Offsets, uint32(len(c.Data)))
	}
}

func (c *ColumnSlab) reset(capRows int) {
	c.NullCount = 0
	clear(c.Nulls)
	switch c.Kind {
	case ColInt64:
		c.Ints = c.Ints[:capRows]
	case ColFloat64:
		c.Floats = c.Floats[:capRows]
	case ColBool:
		c.Bools = c.Bools[:capRows]
	case ColBytes:
		c.Data = c.Data[:0]
		c.Offsets = c.Offsets[:1]
		c.Offsets[0] = 0
	}
}

// ColumnarStage decodes PostgreSQL COPY TEXT, CSV, or BINARY streams in a
// single pass directly into pre-allocated column-major slabs.
type ColumnarStage struct {
	specs     []ColumnSpec
	slabs     []ColumnSlab
	batchRows int
	opts      StageOptions

	rowsInBatch   int
	totalRows     int64
	lineNum       int64
	headerSkipped bool
	headerDone    bool
	eofSeen       bool

	pending      []byte
	fieldScratch []byte
}

// NewColumnarStage allocates a reusable columnar COPY staging decoder.
func NewColumnarStage(specs []ColumnSpec, opts StageOptions) (*ColumnarStage, error) {
	if len(specs) == 0 {
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "COPY columnar stage requires at least one column")
	}
	if opts.Format == FormatBinary && opts.Header {
		return nil, pgproto.NewError(pgproto.SQLStateFeatureNotSupported, "COPY HEADER is not supported in binary format")
	}
	opts.setDefaults()

	copiedSpecs := make([]ColumnSpec, len(specs))
	slabs := make([]ColumnSlab, len(specs))
	nullWords := (opts.BatchRows + 63) / 64
	for i, sp := range specs {
		if sp.Kind == ColInt64 && sp.IntBits == 0 {
			sp.IntBits = 64
			if sp.binKind == 0 {
				sp.binKind = BinInt8
			}
		}
		if sp.Kind == ColFloat64 && sp.binKind == 0 {
			sp.binKind = BinFloat8
		}
		if sp.Kind == ColBool && sp.binKind == 0 {
			sp.binKind = BinBool
		}
		copiedSpecs[i] = sp
		slab := ColumnSlab{Kind: sp.Kind, Nulls: make([]uint64, nullWords)}
		switch sp.Kind {
		case ColInt64:
			slab.Ints = make([]int64, opts.BatchRows)
		case ColFloat64:
			slab.Floats = make([]float64, opts.BatchRows)
		case ColBool:
			slab.Bools = make([]bool, opts.BatchRows)
		case ColBytes:
			slab.Data = make([]byte, 0, opts.BatchRows*24)
			slab.Offsets = make([]uint32, 1, opts.BatchRows+1)
			slab.Offsets[0] = 0
		}
		slabs[i] = slab
	}
	return &ColumnarStage{
		specs:        copiedSpecs,
		slabs:        slabs,
		batchRows:    opts.BatchRows,
		opts:         opts,
		pending:      make([]byte, 0, 4096),
		fieldScratch: make([]byte, 0, 256),
	}, nil
}

// Reset clears stream and batch state while retaining all slab capacities.
func (s *ColumnarStage) Reset() {
	s.rowsInBatch = 0
	s.totalRows = 0
	s.lineNum = 0
	s.headerSkipped = false
	s.headerDone = false
	s.eofSeen = false
	s.pending = s.pending[:0]
	s.fieldScratch = s.fieldScratch[:0]
	for i := range s.slabs {
		s.slabs[i].reset(s.batchRows)
	}
}

// RowsDecoded returns the total number of rows emitted across flushed batches.
func (s *ColumnarStage) RowsDecoded() int64 { return s.totalRows }

// Feed decodes chunk directly into column slabs, invoking onBatch whenever
// BatchRows rows accumulate and immediately resetting slabs for reuse.
func (s *ColumnarStage) Feed(chunk []byte, onBatch func(cols []ColumnSlab, rows int) error) error {
	if len(chunk) == 0 {
		return nil
	}
	if s.opts.Format == FormatBinary {
		return s.feedBinaryFast(chunk, onBatch)
	}
	if s.eofSeen {
		return nil
	}
	if s.opts.Format == FormatText {
		return s.feedTextFast(chunk, onBatch)
	}
	return s.feedCSVFast(chunk, onBatch)
}

// Finish completes the COPY stream, validating binary framing or unterminated
// records and flushing any partial trailing batch.
func (s *ColumnarStage) Finish(onBatch func(cols []ColumnSlab, rows int) error) error {
	if s.opts.Format == FormatBinary {
		if err := ParseBinaryTrailer(s.pending, s.headerDone, s.eofSeen); err != nil {
			return err
		}
	} else if !s.eofSeen && len(s.pending) > 0 {
		s.pending = append(s.pending, '\n')
		var err error
		if s.opts.Format == FormatCSV {
			err = s.feedCSVFast(nil, onBatch)
			if err == nil && len(s.pending) > 0 {
				s.pending = s.pending[:0]
				return pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, "invalid CSV line: unterminated quoted field")
			}
		} else {
			err = s.feedTextFast(nil, onBatch)
		}
		if err != nil {
			return err
		}
	}
	return s.flushBatch(onBatch)
}

func (s *ColumnarStage) flushBatch(onBatch func(cols []ColumnSlab, rows int) error) error {
	rows := s.rowsInBatch
	if rows == 0 {
		return nil
	}
	if onBatch != nil {
		if err := onBatch(s.slabs, rows); err != nil {
			return err
		}
	}
	s.totalRows += int64(rows)
	s.rowsInBatch = 0
	for i := range s.slabs {
		s.slabs[i].reset(s.batchRows)
	}
	return nil
}

func (s *ColumnarStage) rollbackPartialRow(row, colsWritten int) {
	word := row >> 6
	bit := uint64(1) << (uint(row) & 63)
	for c := range colsWritten {
		slab := &s.slabs[c]
		if (slab.Nulls[word] & bit) != 0 {
			slab.Nulls[word] &^= bit
			slab.NullCount--
		}
		if slab.Kind == ColBytes {
			slab.Offsets = slab.Offsets[:row+1]
			slab.Data = slab.Data[:slab.Offsets[row]]
		}
	}
}

type copyTextErrKind uint8

const (
	copyTextErrNone copyTextErrKind = iota
	copyTextErrIntSyntax
	copyTextErrIntRange
	copyTextErrFloatSyntax
	copyTextErrFloatRange
	copyTextErrBoolSyntax
	copyTextErrArenaOverflow
)

func copyTextParseErr(kind copyTextErrKind, lineNum int64) error {
	switch kind {
	case copyTextErrIntSyntax:
		return pgproto.NewError(pgproto.SQLStateInvalidTextRepresentation, fmt.Sprintf("invalid input syntax for type integer at line %d", lineNum))
	case copyTextErrIntRange:
		return pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, fmt.Sprintf("integer out of range at line %d", lineNum))
	case copyTextErrFloatSyntax:
		return pgproto.NewError(pgproto.SQLStateInvalidTextRepresentation, fmt.Sprintf("invalid input syntax for type double precision at line %d", lineNum))
	case copyTextErrFloatRange:
		return pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, fmt.Sprintf("non-finite float value at line %d", lineNum))
	case copyTextErrBoolSyntax:
		return pgproto.NewError(pgproto.SQLStateInvalidTextRepresentation, fmt.Sprintf("invalid input syntax for type boolean at line %d", lineNum))
	default:
		return pgproto.NewError("54000", "COPY column byte arena exceeds 4 GiB")
	}
}

func compactPending(pending *[]byte, usingPending bool, body []byte, consumed int) {
	if usingPending {
		if consumed == len(*pending) {
			*pending = (*pending)[:0]
		} else if consumed > 0 {
			rem := copy(*pending, (*pending)[consumed:])
			*pending = (*pending)[:rem]
		}
	} else if consumed < len(body) {
		*pending = append((*pending)[:0], body[consumed:]...)
	}
}

func (s *ColumnarStage) prepareChunkBuf(chunk []byte) ([]byte, bool) {
	if len(s.pending) > 0 {
		s.pending = append(s.pending, chunk...)
		return s.pending, true
	}
	return chunk, false
}

func (s *ColumnarStage) bytesArenaSafe(maxAdd uint64) bool {
	for c := range s.slabs {
		if s.slabs[c].Kind == ColBytes && uint64(len(s.slabs[c].Data))+maxAdd > math.MaxUint32 {
			return false
		}
	}
	return true
}

func advanceWordMask(skip, i, wordPos int, wordMask uint64, allowNeg bool) (int, uint64) {
	if wordMask != 0 {
		off := skip - wordPos
		if off >= 8 || (allowNeg && off < 0) {
			return skip, 0
		}
		return i, wordMask &^ ((uint64(1) << uint(off*8)) - 1)
	}
	if allowNeg || skip > i {
		return skip, 0
	}
	return i, 0
}

func (s *ColumnarStage) commitRow(row int, onBatch func(cols []ColumnSlab, rows int) error) error {
	s.rowsInBatch = row + 1
	if s.rowsInBatch >= s.batchRows {
		if err := s.flushBatch(onBatch); err != nil {
			s.pending = s.pending[:0]
			return err
		}
	}
	return nil
}

// ParseBool parses PostgreSQL boolean text input ("t","true","y","yes","1","on"
// and their false counterparts) case-insensitively.
func ParseBool(raw []byte) (bool, bool) {
	var buf [5]byte
	if len(raw) == 0 || len(raw) > len(buf) {
		return false, false
	}
	for i, b := range raw {
		buf[i] = textscan.Lower(b)
	}
	switch string(buf[:len(raw)]) {
	case "t", "y", "1", "on", "yes", "true":
		return true, true
	case "f", "n", "0", "no", "off", "false":
		return false, true
	}
	return false, false
}

func (s *ColumnarStage) storeUnescapedScalar(colIdx, row int, raw []byte, arenaSafe bool) copyTextErrKind {
	slab := &s.slabs[colIdx]
	switch slab.Kind {
	case ColInt64:
		v, ok := ParseInt64SWAR(raw)
		if !ok {
			return copyTextErrIntSyntax
		}
		if !intFits(v, s.specs[colIdx].IntBits) {
			return copyTextErrIntRange
		}
		slab.Ints[row] = v
	case ColFloat64:
		v, ok := ParseFloat64Fast(raw)
		if !ok {
			return copyTextErrFloatSyntax
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return copyTextErrFloatRange
		}
		slab.Floats[row] = v
	case ColBool:
		if len(raw) == 1 && (raw[0] == 't' || raw[0] == 'f') {
			slab.Bools[row] = raw[0] == 't'
		} else if len(raw) == 4 && binary.LittleEndian.Uint32(raw) == uint32('t')|uint32('r')<<8|uint32('u')<<16|uint32('e')<<24 {
			slab.Bools[row] = true
		} else if len(raw) == 5 && binary.LittleEndian.Uint32(raw) == uint32('f')|uint32('a')<<8|uint32('l')<<16|uint32('s')<<24 && raw[4] == 'e' {
			slab.Bools[row] = false
		} else {
			b, ok := ParseBool(raw)
			if !ok {
				return copyTextErrBoolSyntax
			}
			slab.Bools[row] = b
		}
	default:
		if !arenaSafe && uint64(len(slab.Data))+uint64(len(raw)) > math.MaxUint32 {
			return copyTextErrArenaOverflow
		}
		slab.Data = append(slab.Data, raw...)
		slab.Offsets = append(slab.Offsets, uint32(len(slab.Data)))
	}
	return 0
}

func (s *ColumnarStage) failData(msg string) error {
	s.pending = s.pending[:0]
	return pgproto.NewError(pgproto.SQLStateBadCopyFileFormat, msg)
}

func (s *ColumnarStage) feedTextFast(chunk []byte, onBatch func(cols []ColumnSlab, rows int) error) error {
	buf, usingPending := s.prepareChunkBuf(chunk)
	delim := s.opts.Delimiter
	nullStr := s.opts.NullStr
	nullIsDefault := len(nullStr) == 2 && nullStr[0] == '\\' && nullStr[1] == 'N'
	slabs := s.slabs
	numCols := len(s.specs)
	n := len(buf)
	consumed := 0

	delimMask := uint64(delim) * swarMask01
	bsMask := uint64('\\') * swarMask01
	nlMask := uint64('\n') * swarMask01

	var wordMask uint64
	var wordPos int
	i := 0
	arenaSafe := s.bytesArenaSafe(uint64(n))

	if s.opts.Header && !s.headerSkipped {
		nl := bytes.IndexByte(buf[consumed:], '\n')
		if nl < 0 {
			goto doneText
		}
		line := buf[consumed : consumed+nl]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		s.lineNum++
		if len(line) == 2 && line[0] == '\\' && line[1] == '.' {
			s.eofSeen = true
			s.pending = s.pending[:0]
			return nil
		}
		s.headerSkipped = true
		consumed += nl + 1
		i = consumed
	}

	for consumed < n {
		if buf[consumed] == '\\' && n-consumed >= 2 && buf[consumed+1] == '.' {
			if n-consumed == 2 || (n-consumed == 3 && buf[consumed+2] == '\r') {
				break
			}
			if buf[consumed+2] == '\n' || (buf[consumed+2] == '\r' && buf[consumed+3] == '\n') {
				s.lineNum++
				s.eofSeen = true
				s.pending = s.pending[:0]
				return nil
			}
		}

		rowStart := consumed
		start := consumed
		colIdx := 0
		hasBackslash := false
		row := s.rowsInBatch
		complete := false

		for {
			var pos int
			var found bool
			pos, i, wordPos, wordMask, found = swarNext3CarryFree(buf, i, wordPos, wordMask, delimMask, bsMask, nlMask)
			if !found {
				break
			}
			c := buf[pos]
			if c == '\\' {
				if pos+1 >= n || (buf[pos+1] == '\r' && pos+2 >= n) {
					break
				}
				if buf[pos+1] == '\n' || (buf[pos+1] == '\r' && buf[pos+2] == '\n') {
					s.lineNum++
					return s.failData("invalid TEXT line: trailing backslash at end of line")
				}
				hasBackslash = true
				i, wordMask = advanceWordMask(pos+2, i, wordPos, wordMask, false)
				continue
			}

			var fieldEnd int
			isEOL := c == '\n'
			if isEOL {
				fieldEnd = pos
				if fieldEnd > start && buf[fieldEnd-1] == '\r' {
					fieldEnd--
				}
				s.lineNum++
				if colIdx != numCols-1 {
					return s.failData(fmt.Sprintf("missing or extra data for columns at line %d: got %d, expected %d", s.lineNum, colIdx+1, numCols))
				}
			} else {
				if colIdx >= numCols {
					s.lineNum++
					return s.failData(fmt.Sprintf("extra data after last expected column at line %d", s.lineNum))
				}
				fieldEnd = pos
			}

			raw := buf[start:fieldEnd]
			if !hasBackslash {
				slab := &slabs[colIdx]
				if !nullIsDefault && len(raw) == len(nullStr) && string(raw) == nullStr {
					slab.setNullAt(row)
				} else if ek := s.storeUnescapedScalar(colIdx, row, raw, arenaSafe); ek != 0 {
					s.pending = s.pending[:0]
					return copyTextParseErr(ek, s.lineNum)
				}
			} else {
				if err := s.storeTextField(colIdx, row, raw, true, nullStr, true); err != nil {
					s.pending = s.pending[:0]
					return err
				}
				hasBackslash = false
			}

			if isEOL {
				consumed = pos + 1
				complete = true
				break
			}
			colIdx++
			start = pos + 1
		}

		if !complete {
			s.rollbackPartialRow(row, colIdx)
			consumed = rowStart
			break
		}
		if err := s.commitRow(row, onBatch); err != nil {
			return err
		}
	}

doneText:
	compactPending(&s.pending, usingPending, chunk, consumed)
	return nil
}
