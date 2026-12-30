package pgv3enc

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strconv"

	"github.com/thesyncim/vibekit/fastconv"
)

// PostgreSQL binary wire constants for numeric values.
const (
	NumericPos        = 0x0000
	NumericNeg        = 0x4000
	NumericNaN        = 0xC000
	NumericPInf       = 0xD000
	NumericNInf       = 0xF000
	NumericDScaleMask = 0x3FFF
	NumericMaxDScale  = 16383
)

var (
	// ErrInvalidNumeric reports malformed binary numeric framing, sign,
	// display scale, or out-of-range base-10000 digit.
	ErrInvalidNumeric = errors.New("pgv3enc: invalid binary numeric encoding")
	// ErrNumericNaN reports a binary numeric NaN when a finite decimal is required.
	ErrNumericNaN = errors.New("pgv3enc: binary numeric is NaN")
	// ErrNumericInfinity reports a binary numeric infinity when a finite decimal is required.
	ErrNumericInfinity = errors.New("pgv3enc: binary numeric is infinite")
	// ErrNumericScaleOutOfRange reports a decoded numeric whose scale exceeds NumericMaxDScale.
	ErrNumericScaleOutOfRange = errors.New("pgv3enc: binary numeric exceeds maximum decimal scale")
)

var numericPow10 = [4]uint16{1, 10, 100, 1000}

// NumericSpec is a parsed ASCII decimal prepared for zero-allocation encoding
// into PostgreSQL's binary numeric wire format.
type NumericSpec[S ~[]byte | ~string] struct {
	intPart  S
	fracPart S
	exp      int64
	firstNZ  int
	lastNZ   int
	weight   int16
	ndigits  int
	sign     uint16
	dscale   uint16
	wireLen  int
	isNaN    bool
	isZero   bool
}

// WireLen returns the encoded binary numeric body length in bytes (excluding
// any outer PGv3 4-byte column length prefix).
func (s NumericSpec[S]) WireLen() int { return s.wireLen }

// IsNaN reports whether the parsed numeric is NaN.
func (s NumericSpec[S]) IsNaN() bool { return s.isNaN }

// IsZero reports whether the parsed numeric is zero.
func (s NumericSpec[S]) IsZero() bool { return s.isZero }

// Weight returns the base-10000 exponent of the most-significant digit group.
func (s NumericSpec[S]) Weight() int16 { return s.weight }

// NDigits returns the number of base-10000 digits in the encoded representation.
func (s NumericSpec[S]) NDigits() int { return s.ndigits }

// Sign returns NumericPos, NumericNeg, or NumericNaN.
func (s NumericSpec[S]) Sign() uint16 {
	if s.isNaN {
		return NumericNaN
	}
	return s.sign
}

// DScale returns the display scale (digits after the decimal point).
func (s NumericSpec[S]) DScale() uint16 { return s.dscale }

// ParseNumericSpec parses an ASCII decimal number (with optional sign,
// fraction, exponent, or "NaN") into a NumericSpec without allocations.
func ParseNumericSpec[S ~[]byte | ~string](raw S) (NumericSpec[S], error) {
	s := TrimASCII(raw)
	if len(s) == 0 {
		return NumericSpec[S]{}, strconv.ErrSyntax
	}
	if len(s) == 3 && (s[0]|0x20) == 'n' && (s[1]|0x20) == 'a' && (s[2]|0x20) == 'n' {
		return NumericSpec[S]{isNaN: true, wireLen: 8}, nil
	}
	var sign uint16
	switch s[0] {
	case '-':
		sign = NumericNeg
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if len(s) == 0 {
		return NumericSpec[S]{}, strconv.ErrSyntax
	}

	dot := -1
	eIdx := -1
	firstNZ := -1
	lastNZ := -1
	digitIdx := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= '0' && b <= '9' {
			if b != '0' {
				if firstNZ < 0 {
					firstNZ = digitIdx
				}
				lastNZ = digitIdx
			}
			digitIdx++
			continue
		}
		if b == '.' && dot < 0 {
			dot = i
			continue
		}
		if b == 'e' || b == 'E' {
			eIdx = i
			break
		}
		return NumericSpec[S]{}, strconv.ErrSyntax
	}
	if digitIdx == 0 {
		return NumericSpec[S]{}, strconv.ErrSyntax
	}

	mantEnd := len(s)
	var exp int64
	if eIdx >= 0 {
		mantEnd = eIdx
		var err error
		exp, err = ParseASCIIInt64(s[eIdx+1:])
		if err != nil {
			return NumericSpec[S]{}, err
		}
	}

	var intPart, fracPart S
	if dot >= 0 {
		intPart = s[:dot]
		fracPart = s[dot+1 : mantEnd]
	} else {
		intPart = s[:mantEnd]
	}

	nFrac := int64(len(fracPart))
	var dscale64 int64
	if exp < 0 {
		if nFrac > math.MaxInt64+exp {
			return NumericSpec[S]{}, strconv.ErrRange
		}
		dscale64 = nFrac - exp
	} else if nFrac > exp {
		dscale64 = nFrac - exp
	}
	if dscale64 > NumericMaxDScale {
		return NumericSpec[S]{}, strconv.ErrRange
	}

	if firstNZ < 0 {
		return NumericSpec[S]{
			isZero:  true,
			dscale:  uint16(dscale64),
			wireLen: 8,
		}, nil
	}

	nInt := int64(len(intPart))
	pHiBase := nInt - 1 - int64(firstNZ)
	pLoBase := nInt - 1 - int64(lastNZ)
	if (exp > 0 && pHiBase > math.MaxInt64-exp) || (exp < 0 && pLoBase < math.MinInt64-exp) {
		return NumericSpec[S]{}, strconv.ErrRange
	}
	pHi := pHiBase + exp
	pLo := pLoBase + exp

	gHi := pHi >> 2
	gLo := pLo >> 2
	if gHi < math.MinInt16 || gHi > math.MaxInt16 {
		return NumericSpec[S]{}, strconv.ErrRange
	}
	ndigits64 := gHi - gLo + 1
	if ndigits64 < 0 || ndigits64 > math.MaxInt16 {
		return NumericSpec[S]{}, strconv.ErrRange
	}
	ndigits := int(ndigits64)
	return NumericSpec[S]{
		intPart:  intPart,
		fracPart: fracPart,
		exp:      exp,
		firstNZ:  firstNZ,
		lastNZ:   lastNZ,
		weight:   int16(gHi),
		ndigits:  ndigits,
		sign:     sign,
		dscale:   uint16(dscale64),
		wireLen:  8 + 2*ndigits,
	}, nil
}

// AppendNumericBinarySpec encodes spec into PostgreSQL's binary numeric wire
// format (ndigits, weight, sign, dscale, base-10000 digits) without a 4-byte
// column length prefix.
func AppendNumericBinarySpec[S ~[]byte | ~string](dst []byte, spec NumericSpec[S]) []byte {
	if spec.isNaN {
		return append(dst, 0, 0, 0, 0, 0xC0, 0x00, 0, 0)
	}
	if spec.isZero {
		return append(dst, 0, 0, 0, 0, 0, 0, byte(spec.dscale>>8), byte(spec.dscale))
	}
	dst = slices.Grow(dst, spec.wireLen)
	start := len(dst)
	dst = dst[:start+spec.wireLen]
	out := dst[start:]

	nd := uint16(spec.ndigits)
	w := uint16(spec.weight)
	out[0] = byte(nd >> 8)
	out[1] = byte(nd)
	out[2] = byte(w >> 8)
	out[3] = byte(w)
	out[4] = byte(spec.sign >> 8)
	out[5] = byte(spec.sign)
	out[6] = byte(spec.dscale >> 8)
	out[7] = byte(spec.dscale)

	pos := 8
	nInt := len(spec.intPart)
	pHi := int64(nInt-1-spec.firstNZ) + spec.exp
	slot := int(pHi & 3)
	var cur uint16

	packPart := func(part S, from, to int) {
		i := from
		for i <= to && slot != 3 {
			cur = cur*10 + uint16(part[i]-'0')
			i++
			if slot == 0 {
				out[pos], out[pos+1], pos, cur, slot = byte(cur>>8), byte(cur), pos+2, 0, 3
				break
			}
			slot--
		}
		for i+3 <= to {
			v := uint16(part[i]-'0')*1000 + uint16(part[i+1]-'0')*100 + uint16(part[i+2]-'0')*10 + uint16(part[i+3]-'0')
			out[pos], out[pos+1], pos, i = byte(v>>8), byte(v), pos+2, i+4
		}
		for ; i <= to; i++ {
			cur = cur*10 + uint16(part[i]-'0')
			if slot == 0 {
				out[pos], out[pos+1], pos, cur, slot = byte(cur>>8), byte(cur), pos+2, 0, 3
			} else {
				slot--
			}
		}
	}
	if spec.firstNZ < nInt {
		packPart(spec.intPart, spec.firstNZ, min(spec.lastNZ, nInt-1))
	}
	if spec.lastNZ >= nInt {
		packPart(spec.fracPart, max(0, spec.firstNZ-nInt), spec.lastNZ-nInt)
	}

	if slot != 3 {
		cur *= numericPow10[slot+1]
		out[pos] = byte(cur >> 8)
		out[pos+1] = byte(cur)
	}
	return dst
}

// AppendNumericBinary encodes an ASCII decimal number into PostgreSQL's binary
// numeric wire format (without an outer 4-byte column length prefix).
func AppendNumericBinary[S ~[]byte | ~string](dst []byte, raw S) ([]byte, error) {
	spec, err := ParseNumericSpec(raw)
	if err != nil {
		return nil, err
	}
	return AppendNumericBinarySpec(dst, spec), nil
}

// AppendNumericBinaryField appends a 4-byte length-prefixed PostgreSQL binary
// numeric column parsed from raw, returning ErrCellNotBinary if raw is invalid
// or ErrRowTooLarge if the field would extend past byte offset end.
func AppendNumericBinaryField(dst, raw []byte, end int) ([]byte, error) {
	spec, err := ParseNumericSpec(raw)
	if err != nil {
		return dst, ErrCellNotBinary
	}
	if len(dst)+4+spec.wireLen > end {
		return dst, ErrRowTooLarge
	}
	return AppendNumericBinarySpec(AppendUint32(dst, uint32(spec.wireLen)), spec), nil
}

// AppendNumericBinaryUnchecked appends a 4-byte length-prefixed binary numeric
// field for pre-validated raw ASCII decimal bytes.
func AppendNumericBinaryUnchecked(dst, raw []byte) []byte {
	spec, _ := ParseNumericSpec(raw)
	at := len(dst)
	dst = append(dst, 0, 0, 0, 0)
	dst = AppendNumericBinarySpec(dst, spec)
	binary.BigEndian.PutUint32(dst[at:], uint32(len(dst)-at-4))
	return dst
}

// AppendNumericField appends a length-prefixed PostgreSQL binary numeric
// representation of digits / 10^scale. Callers must ensure digits <= 10^16
// unless scale == 0 (so digits*10^((-scale)&3) does not overflow uint64) and
// scale >= 0.
func AppendNumericField(dst []byte, neg bool, digits uint64, scale int) []byte {
	pad := -scale & 3
	var sign uint16
	if neg && digits != 0 {
		sign = NumericNeg
	}
	return AppendAlignedBase10000(dst, digits*pow10Table[pad], (scale+pad)/4, sign, uint16(scale))
}

// AppendAlignedBase10000 appends a length-prefixed PostgreSQL binary numeric
// encoded from an already decimal-point-aligned uint64 value.
func AppendAlignedBase10000(dst []byte, u uint64, fracGroups int, sign, dscale uint16) []byte {
	var groups [8]uint16
	n := 0
	for u > 0 {
		q := u / 10000
		groups[n] = uint16(u - q*10000)
		u = q
		n++
	}
	weight := n - 1 - fracGroups
	if n == 0 {
		weight = 0
	}
	lo := 0
	for lo < n && groups[lo] == 0 {
		lo++
	}
	ndigits := n - lo
	wireLen := uint32(8 + ndigits*2)
	dst = AppendUint32(dst, wireLen)
	dst = binary.BigEndian.AppendUint16(dst, uint16(ndigits))
	dst = binary.BigEndian.AppendUint16(dst, uint16(int16(weight)))
	dst = binary.BigEndian.AppendUint16(dst, sign)
	dst = binary.BigEndian.AppendUint16(dst, dscale)
	for i := n - 1; i >= lo; i-- {
		dst = binary.BigEndian.AppendUint16(dst, groups[i])
	}
	return dst
}

// BinaryNumericMaxLen returns an O(1) upper bound on the ASCII decimal length
// decoded from a PostgreSQL binary numeric body. Malformed, NaN, or infinite
// headers return 0 because AppendDecodedBinaryNumeric rejects them before
// appending output bytes.
func BinaryNumericMaxLen(raw []byte) int {
	if len(raw) < 8 {
		return 0
	}
	ndigits := int(int16(binary.BigEndian.Uint16(raw[0:2])))
	weight := int(int16(binary.BigEndian.Uint16(raw[2:4])))
	sign := binary.BigEndian.Uint16(raw[4:6])
	dscale := int(binary.BigEndian.Uint16(raw[6:8]))
	if ndigits < 0 || len(raw) != 8+2*ndigits {
		return 0
	}
	if sign != NumericPos && sign != NumericNeg {
		return 0
	}
	if dscale&^NumericDScaleMask != 0 {
		return 0
	}
	if ndigits == 0 {
		if dscale == 0 {
			return 1
		}
		return 2 + dscale
	}
	intChars := 1
	if weight >= 0 {
		intChars = (weight + 1) * 4
	}
	maxFrac := dscale
	if low := ndigits - 1 - weight; low > 0 {
		if low*4 > maxFrac {
			maxFrac = min(low*4, NumericMaxDScale)
		}
	}
	total := 1 + intChars // optional '-' + integer digits
	if maxFrac > 0 {
		total += 1 + maxFrac // '.' + fractional digits
	}
	return total
}

// AppendDecodedBinaryNumeric decodes PostgreSQL binary numeric bytes into a
// canonical RFC 8259 decimal spelling appended to dst. NaN and infinities
// return ErrNumericNaN and ErrNumericInfinity respectively.
func AppendDecodedBinaryNumeric(dst, raw []byte) ([]byte, error) {
	if len(raw) < 8 {
		return dst, ErrInvalidNumeric
	}
	ndigits := int(int16(binary.BigEndian.Uint16(raw[0:2])))
	weight := int(int16(binary.BigEndian.Uint16(raw[2:4])))
	sign := binary.BigEndian.Uint16(raw[4:6])
	dscale := int(binary.BigEndian.Uint16(raw[6:8]))
	if ndigits < 0 || len(raw) != 8+2*ndigits {
		return dst, ErrInvalidNumeric
	}
	switch sign {
	case NumericPos, NumericNeg:
	case NumericNaN:
		return dst, ErrNumericNaN
	case NumericPInf, NumericNInf:
		return dst, ErrNumericInfinity
	default:
		return dst, ErrInvalidNumeric
	}
	if dscale&^NumericDScaleMask != 0 {
		return dst, ErrInvalidNumeric
	}

	firstNZ := -1
	lastNZ := -1
	for i := range ndigits {
		d := binary.BigEndian.Uint16(raw[8+2*i : 10+2*i])
		if d >= 10000 {
			return dst, ErrInvalidNumeric
		}
		if d != 0 {
			if firstNZ < 0 {
				firstNZ = i
			}
			lastNZ = i
		}
	}

	if firstNZ < 0 {
		dst = append(dst, '0')
		if dscale > 0 {
			dst = append(dst, '.')
			for range dscale {
				dst = append(dst, '0')
			}
		}
		return dst, nil
	}

	w := weight - firstNZ
	count := lastNZ - firstNZ + 1
	digitAt := func(k int) uint16 {
		off := 8 + 2*(firstNZ+k)
		return binary.BigEndian.Uint16(raw[off : off+2])
	}

	lastW := w - (count - 1)
	minFracDigits := 0
	if lastW < 0 {
		lastD := digitAt(count - 1)
		trailing := 0
		switch {
		case lastD%1000 == 0:
			trailing = 3
		case lastD%100 == 0:
			trailing = 2
		case lastD%10 == 0:
			trailing = 1
		}
		minFracDigits = (-lastW)*4 - trailing
	}
	if minFracDigits > NumericMaxDScale {
		return dst, ErrNumericScaleOutOfRange
	}
	fracDigits := max(dscale, minFracDigits)

	if sign == NumericNeg {
		dst = append(dst, '-')
	}
	if w < 0 {
		dst = append(dst, '0')
	} else {
		dst = appendBase10000Leading(dst, digitAt(0))
		for k := 1; k <= w; k++ {
			var d uint16
			if k < count {
				d = digitAt(k)
			}
			group := format4Digits(d)
			dst = append(dst, group[:]...)
		}
	}

	if fracDigits > 0 {
		dst = append(dst, '.')
		rem := fracDigits
		for f := 1; rem > 0; f++ {
			k := w + f
			var d uint16
			if k >= 0 && k < count {
				d = digitAt(k)
			}
			group := format4Digits(d)
			take := min(rem, 4)
			dst = append(dst, group[:take]...)
			rem -= take
		}
	}
	return dst, nil
}

func format4Digits(d uint16) [4]byte {
	hi := (d / 100) * 2
	lo := (d % 100) * 2
	return [4]byte{
		fastconv.DigitPairs[hi], fastconv.DigitPairs[hi+1],
		fastconv.DigitPairs[lo], fastconv.DigitPairs[lo+1],
	}
}

func appendBase10000Leading(dst []byte, d uint16) []byte {
	group := format4Digits(d)
	switch {
	case d >= 1000:
		return append(dst, group[:]...)
	case d >= 100:
		return append(dst, group[1:]...)
	case d >= 10:
		return append(dst, group[2:]...)
	default:
		return append(dst, group[3])
	}
}
