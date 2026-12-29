package pgproto

import (
	"encoding/binary"
	"math"
)

// MaxBindParamSpans caps the fixed inline parameter span table used by the
// zero-copy Bind fast path.
const MaxBindParamSpans = 16

// ParamSpan records one Bind parameter's byte range inside the raw frontend
// message body. It holds no pointers so the span array is GC-noscan.
type ParamSpan struct {
	Off    uint32
	Len    uint32
	IsNull bool
}

// BindView holds a zero-copy structural index over one raw PGv3 Bind body.
// Byte slices returned by its accessors alias the caller's body slice.
type BindView struct {
	PortalOff, PortalLen uint32
	StmtOff, StmtLen     uint32
	ParamFmtCount        uint16
	ParamFmtOff          uint32
	ParamCount           uint16
	Params               [MaxBindParamSpans]ParamSpan
	ResultFmtCount       uint16
	ResultFmtOff         uint32
}

// ParseBindView parses a raw PGv3 Bind message body strictly into dst with zero
// heap allocations. It returns false on any truncation, invalid length, invalid
// format code, mismatched format count, trailing bytes, oversize body, or
// parameter count exceeding MaxBindParamSpans.
func ParseBindView(body []byte, dst *BindView) bool {
	n := len(body)
	if dst == nil || n > MaxMessageBody {
		return false
	}
	pos := 0
	portalLen := scanNUL(body, pos)
	if portalLen < 0 {
		return false
	}
	dst.PortalOff = uint32(pos)
	dst.PortalLen = uint32(portalLen)
	pos += portalLen + 1

	stmtLen := scanNUL(body, pos)
	if stmtLen < 0 {
		return false
	}
	dst.StmtOff = uint32(pos)
	dst.StmtLen = uint32(stmtLen)
	pos += stmtLen + 1

	paramFmtCount, paramFmtOff, nextPos, ok := parseBindFormats(body, pos, n, false)
	if !ok {
		return false
	}
	dst.ParamFmtCount, dst.ParamFmtOff, pos = paramFmtCount, paramFmtOff, nextPos

	if n-pos < 2 {
		return false
	}
	paramCount := int(binary.BigEndian.Uint16(body[pos : pos+2]))
	pos += 2
	if paramCount > MaxBindParamSpans || (paramFmtCount != 0 && paramFmtCount != 1 && int(paramFmtCount) != paramCount) {
		return false
	}
	dst.ParamCount = uint16(paramCount)
	for i := range paramCount {
		if n-pos < 4 {
			return false
		}
		plen := int32(binary.BigEndian.Uint32(body[pos : pos+4]))
		pos += 4
		if plen < 0 {
			if plen == -1 {
				dst.Params[i] = ParamSpan{IsNull: true}
				continue
			}
			return false
		}
		if int(plen) > n-pos {
			return false
		}
		dst.Params[i] = ParamSpan{Off: uint32(pos), Len: uint32(plen)}
		pos += int(plen)
	}

	resultFmtCount, resultFmtOff, _, ok := parseBindFormats(body, pos, n, true)
	if !ok {
		return false
	}
	dst.ResultFmtCount, dst.ResultFmtOff = resultFmtCount, resultFmtOff
	return true
}

func parseBindFormats(body []byte, pos, n int, exact bool) (uint16, uint32, int, bool) {
	if n-pos < 2 {
		return 0, 0, 0, false
	}
	count := int(binary.BigEndian.Uint16(body[pos : pos+2]))
	pos += 2
	if (exact && n-pos != count*2) || (!exact && n-pos < count*2) {
		return 0, 0, 0, false
	}
	off := uint32(pos)
	for i := 0; i < count*2; i += 2 {
		if body[pos+i] != 0 || body[pos+i+1] > FormatBinary {
			return 0, 0, 0, false
		}
	}
	return uint16(count), off, pos + count*2, true
}

func scanNUL(b []byte, from int) int {
	for i := from; i < len(b); i++ {
		if b[i] == 0 {
			return i - from
		}
	}
	return -1
}

// Portal returns the portal name slice aliasing body.
func (v *BindView) Portal(body []byte) []byte {
	return body[v.PortalOff : v.PortalOff+v.PortalLen]
}

// StmtName returns the prepared statement name slice aliasing body.
func (v *BindView) StmtName(body []byte) []byte {
	return body[v.StmtOff : v.StmtOff+v.StmtLen]
}

// ParamFormat returns the PGv3 format code for parameter i.
func (v *BindView) ParamFormat(body []byte, i int) int16 {
	switch v.ParamFmtCount {
	case 0:
		return FormatText
	case 1:
		off := int(v.ParamFmtOff)
		return int16(binary.BigEndian.Uint16(body[off : off+2]))
	default:
		off := int(v.ParamFmtOff) + i*2
		return int16(binary.BigEndian.Uint16(body[off : off+2]))
	}
}

// ResultFormatsValidFor reports whether the result format vector applies to nCols.
func (v *BindView) ResultFormatsValidFor(nCols int) bool {
	return v.ResultFmtCount == 0 || v.ResultFmtCount == 1 || int(v.ResultFmtCount) == nCols
}

// CopyResultFormats decodes result format codes into dst.
func (v *BindView) CopyResultFormats(dst []int16, body []byte) ([]int16, bool) {
	n := int(v.ResultFmtCount)
	if n == 0 {
		return nil, true
	}
	if n > len(dst) {
		return nil, false
	}
	off := int(v.ResultFmtOff)
	for i := range n {
		dst[i] = int16(binary.BigEndian.Uint16(body[off+i*2 : off+i*2+2]))
	}
	return dst[:n], true
}

// DecodeInt64 decodes parameter i as int64 directly from body without copying.
// Returns (0, true, true) for SQL NULL, (val, false, true) on success, and
// (0, false, false) for malformed or incompatible encodings.
func (v *BindView) DecodeInt64(body []byte, i int, declaredOID int32) (int64, bool, bool) {
	if i < 0 || i >= int(v.ParamCount) {
		return 0, false, false
	}
	sp := v.Params[i]
	if sp.IsNull {
		return 0, true, true
	}
	if sp.Len == 0 {
		return 0, false, false
	}
	val, ok := ParseFusedInt64Param(body[sp.Off:sp.Off+sp.Len], v.ParamFormat(body, i), declaredOID)
	return val, false, ok
}

// ParseFusedInt64Param decodes a text ASCII-decimal or big-endian binary
// int2/int4/int8 parameter value into int64 with zero allocations.
func ParseFusedInt64Param(raw []byte, format int16, declaredOID int32) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	if format == FormatBinary {
		switch len(raw) {
		case 8:
			if declaredOID != 0 && declaredOID != OIDInt8 {
				return 0, false
			}
			return int64(binary.BigEndian.Uint64(raw)), true
		case 4:
			if declaredOID != OIDInt4 {
				return 0, false
			}
			return int64(int32(binary.BigEndian.Uint32(raw))), true
		case 2:
			if declaredOID != OIDInt2 {
				return 0, false
			}
			return int64(int16(binary.BigEndian.Uint16(raw))), true
		default:
			return 0, false
		}
	}
	if format != FormatText {
		return 0, false
	}
	neg := false
	i := 0
	if raw[0] == '-' {
		neg = true
		i = 1
		if len(raw) == 1 {
			return 0, false
		}
	}
	digits := len(raw) - i
	if digits <= 18 {
		var u uint64
		for ; i < len(raw); i++ {
			d := raw[i] - '0'
			if d > 9 {
				return 0, false
			}
			u = u*10 + uint64(d)
		}
		if neg {
			return -int64(u), true
		}
		return int64(u), true
	}
	limit := uint64(math.MaxInt64)
	if neg {
		limit = uint64(math.MaxInt64) + 1
	}
	var u uint64
	for ; i < len(raw); i++ {
		d := raw[i] - '0'
		if d > 9 {
			return 0, false
		}
		if u > (limit-uint64(d))/10 {
			return 0, false
		}
		u = u*10 + uint64(d)
	}
	if neg {
		return -int64(u), true
	}
	return int64(u), true
}
