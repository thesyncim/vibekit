package pgv3enc

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/thesyncim/vibekit/fastconv"
	"github.com/thesyncim/vibekit/textscan"
)

var pow10Table = [20]uint64{
	1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9,
	1e10, 1e11, 1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19,
}

// Pow10 returns 10^n for n in [0, 19].
func Pow10(n int) uint64 {
	return pow10Table[n]
}

// AppendUint32 appends v in big-endian byte order to dst.
func AppendUint32(dst []byte, v uint32) []byte {
	return binary.BigEndian.AppendUint32(dst, v)
}

// AppendFixed8 appends a length-prefixed 8-byte big-endian unsigned integer.
func AppendFixed8(dst []byte, v uint64) []byte {
	return AppendInt64Bin(dst, int64(v))
}

// WriteInt64TextAt writes a length-prefixed base-10 int64 directly into
// buf[pos:] and returns the updated offset. Callers must ensure
// len(buf)-pos >= 24 (4-byte length prefix + at most 20 bytes for MinInt64).
func WriteInt64TextAt(buf []byte, pos int, v int64) int {
	out := buf[pos:]
	if uint64(v) < 10000 {
		if v < 10 {
			out[0], out[1], out[2], out[3], out[4] = 0, 0, 0, 1, byte('0'+v)
			return pos + 5
		}
		if v < 100 {
			r := v * 2
			out[0], out[1], out[2], out[3] = 0, 0, 0, 2
			out[4], out[5] = fastconv.DigitPairs[r], fastconv.DigitPairs[r+1]
			return pos + 6
		}
		q := v / 100
		r := (v - q*100) * 2
		if q < 10 {
			out[0], out[1], out[2], out[3] = 0, 0, 0, 3
			out[4], out[5], out[6] = byte('0'+q), fastconv.DigitPairs[r], fastconv.DigitPairs[r+1]
			return pos + 7
		}
		p := q * 2
		out[0], out[1], out[2], out[3] = 0, 0, 0, 4
		out[4], out[5], out[6], out[7] = fastconv.DigitPairs[p], fastconv.DigitPairs[p+1], fastconv.DigitPairs[r], fastconv.DigitPairs[r+1]
		return pos + 8
	}
	return writeInt64TextSlowAt(buf, pos, v)
}

func writeInt64TextSlowAt(buf []byte, pos int, v int64) int {
	u, sign := uint64(v), 0
	if v < 0 {
		u, sign = -u, 1
	}
	// 1233/4096 approximates log10(2); the table settles the last digit.
	n := bits.Len64(u|1) * 1233 >> 12
	if u >= pow10Table[n] {
		n++
	}
	n = max(n, 1) + sign
	out := buf[pos : pos+4+n]
	out[0], out[1], out[2], out[3] = 0, 0, 0, byte(n)
	digits := out[4:]
	if sign != 0 {
		digits[0] = '-'
	}
	i := len(digits)
	for u >= 100 {
		q := u / 100
		r := (u - q*100) * 2
		u = q
		i -= 2
		digits[i], digits[i+1] = fastconv.DigitPairs[r], fastconv.DigitPairs[r+1]
	}
	if u >= 10 {
		digits[i-2], digits[i-1] = fastconv.DigitPairs[u*2], fastconv.DigitPairs[u*2+1]
	} else {
		digits[i-1] = byte('0' + u)
	}
	return pos + 4 + n
}

// AppendIntField appends v's 4-byte length prefix and base-10 digits to dst,
// writing directly into dst's spare capacity when at least 24 bytes are
// available.
func AppendIntField(dst []byte, v int64) []byte {
	if cap(dst)-len(dst) < 24 {
		dst = slices.Grow(dst, 24)
	}
	at := len(dst)
	end := WriteInt64TextAt(dst[:cap(dst)], at, v)
	return dst[:end]
}

// ParseASCIIInt64 parses an optional sign followed by one or more ASCII digits
// into an int64 without heap allocations. It returns strconv.ErrSyntax or
// strconv.ErrRange on invalid or out-of-range input.
func ParseASCIIInt64[S ~[]byte | ~string](s S) (int64, error) {
	if len(s) == 0 {
		return 0, strconv.ErrSyntax
	}
	neg := false
	i := 0
	switch s[0] {
	case '-':
		neg = true
		i = 1
	case '+':
		i = 1
	}
	if i >= len(s) {
		return 0, strconv.ErrSyntax
	}
	var mag uint64
	const maxNeg = uint64(1) << 63
	for ; i < len(s); i++ {
		b := s[i]
		if b < '0' || b > '9' {
			return 0, strconv.ErrSyntax
		}
		d := uint64(b - '0')
		if mag > (maxNeg-d)/10 {
			return 0, strconv.ErrRange
		}
		mag = mag*10 + d
	}
	if neg {
		if mag == maxNeg {
			return math.MinInt64, nil
		}
		return -int64(mag), nil
	}
	if mag > math.MaxInt64 {
		return 0, strconv.ErrRange
	}
	return int64(mag), nil
}

// HasExponent reports whether number contains an ASCII 'e' or 'E'.
func HasExponent(number []byte) bool {
	for _, c := range number {
		if c|0x20 == 'e' {
			return true
		}
	}
	return false
}

// IsZeroNumber reports whether no digit before number's exponent is non-zero.
func IsZeroNumber(number []byte) bool {
	for _, c := range number {
		if c|0x20 == 'e' {
			break
		}
		if c >= '1' && c <= '9' {
			return false
		}
	}
	return true
}

// AppendBPCharField appends a blank-padded CHAR(width) text-format field to
// dst, returning ErrRowTooLarge if the field would extend past byte offset end.
func AppendBPCharField(dst, text []byte, width int32, end int) ([]byte, error) {
	pad := int(width) - utf8.RuneCount(text)
	if pad <= 0 {
		if len(dst)+4+len(text) > end {
			return dst, ErrRowTooLarge
		}
		return AppendBytes(dst, text), nil
	}
	if len(dst)+4+len(text)+pad > end {
		return dst, ErrRowTooLarge
	}
	dst = AppendUint32(dst, uint32(len(text)+pad))
	dst = append(dst, text...)
	for range pad {
		dst = append(dst, ' ')
	}
	return dst, nil
}

// IsHexBytea reports whether text is valid PostgreSQL hex-encoded bytea
// (`\x` or `\X` followed by an even number of ASCII hex digits).
func IsHexBytea(text []byte) bool {
	if len(text) < 2 || text[0] != '\\' || (text[1] != 'x' && text[1] != 'X') || (len(text)-2)%2 != 0 {
		return false
	}
	for _, b := range text[2:] {
		if textscan.HexDigit(b) >= 16 {
			return false
		}
	}
	return true
}

// AppendByteaField appends a length-prefixed PGv3 bytea column value in either
// text (`\x...`) or binary (raw bytes) wire format, converting hex-encoded
// input as needed. It returns ErrRowTooLarge if the encoded field would extend
// past byte offset end.
func AppendByteaField(dst, text []byte, bin bool, end int) ([]byte, error) {
	encoded := IsHexBytea(text)
	size := len(text)
	switch {
	case encoded && bin:
		size = hex.DecodedLen(len(text) - 2)
	case !encoded && !bin:
		size = 2 + hex.EncodedLen(len(text))
	}
	if size > end-len(dst)-4 {
		return dst, ErrRowTooLarge
	}
	dst = AppendUint32(dst, uint32(size))
	if encoded != bin {
		return append(dst, text...), nil
	}
	if bin {
		dst, _ = hex.AppendDecode(dst, text[2:])
		return dst, nil
	}
	return hex.AppendEncode(append(dst, '\\', 'x'), text), nil
}

var (
	// ErrInvalidByteaHexDigit reports a non-hex byte inside a `\x` bytea value.
	ErrInvalidByteaHexDigit = errors.New("pgv3enc: invalid hexadecimal digit in bytea value")
	// ErrOddByteaHexDigits reports an odd count of hex digits in a `\x` bytea value.
	ErrOddByteaHexDigits = errors.New("pgv3enc: odd number of hexadecimal digits in bytea value")
)

// NormalizeTextByteaHex validates a PostgreSQL `\x`/`\X` hex-format bytea
// parameter (allowing embedded SQL whitespace and uppercase hex digits). When
// raw is already canonical lowercase `\x...` with no whitespace, it returns
// (dst, true, nil) without writing to dst. Otherwise it appends the canonical
// lowercase `\x...` form to dst and returns (out, false, nil).
func NormalizeTextByteaHex(dst, raw []byte) (out []byte, canonical bool, err error) {
	if len(raw) < 2 || raw[0] != '\\' || (raw[1] != 'x' && raw[1] != 'X') {
		return dst, false, ErrInvalidByteaHexDigit
	}
	canonical = raw[1] == 'x'
	hexCount := 0
	for i := 2; i < len(raw); i++ {
		b := raw[i]
		switch {
		case b >= '0' && b <= '9', b >= 'a' && b <= 'f':
			hexCount++
		case b >= 'A' && b <= 'F':
			canonical = false
			hexCount++
		case IsSQLSpace(b):
			canonical = false
		default:
			return dst, false, ErrInvalidByteaHexDigit
		}
	}
	if hexCount%2 != 0 {
		return dst, false, ErrOddByteaHexDigits
	}
	if canonical {
		return dst, true, nil
	}
	out = append(dst, '\\', 'x')
	for i := 2; i < len(raw); i++ {
		b := raw[i]
		if IsSQLSpace(b) {
			continue
		}
		if b >= 'A' && b <= 'F' {
			b += 'a' - 'A'
		}
		out = append(out, b)
	}
	return out, false, nil
}
