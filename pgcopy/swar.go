package pgcopy

import (
	"encoding/binary"
	"math"
	"math/bits"
	"strconv"

	"github.com/thesyncim/vibekit/fastconv"
	"github.com/thesyncim/vibekit/pgproto"
	"github.com/thesyncim/vibekit/textscan"
)

const (
	swarMask01 = uint64(0x0101010101010101)
	swarMask7F = uint64(0x7f7f7f7f7f7f7f7f)
	swarMask80 = uint64(0x8080808080808080)

	// pgEpochUnixDays is 2000-01-01 relative to Unix epoch 1970-01-01 in days.
	pgEpochUnixDays int64 = 10957
	microsPerDay    int64 = 86_400_000_000
	microsPerSecond int64 = 1_000_000

	minISODateDays        int32 = -730119
	maxISODateDays        int32 = 2921939
	minISOTimestampMicros int64 = -63_082_281_600_000_000
	maxISOTimestampMicros int64 = 252_455_615_999_999_999
)

// CivilFromDays converts days since Unix epoch 1970-01-01 to proleptic Gregorian
// (year, month, day) using Howard Hinnant's branch-minimal algorithm.
func CivilFromDays(z int64) (y, m, d int) {
	z += 719468
	era := z / 146097
	if z < 0 && z%146097 != 0 {
		era--
	}
	doe := uint64(z - era*146097)
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y = int(int64(yoe) + era*400)
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = int(doy - (153*mp+2)/5 + 1)
	if mp < 10 {
		m = int(mp + 3)
	} else {
		m = int(mp - 9)
	}
	if m <= 2 {
		y++
	}
	return y, m, d
}

// FindAny2 returns the index of the first byte equal to a or b, or -1.
func FindAny2(src []byte, a, b byte) int { return textscan.FindEither(src, a, b) }

// FindAny4 returns the index of the first byte matching a, b, c, or d, or -1.
func FindAny4(src []byte, a, b, c, d byte) int {
	return FindAny5(src, a, b, c, d, a)
}

// FindAny5 returns the index of the first byte matching a, b, c, d, or e, or -1.
func FindAny5(src []byte, a, b, c, d, e byte) int {
	ma, mb, mc, md, me := uint64(a)*swarMask01, uint64(b)*swarMask01, uint64(c)*swarMask01, uint64(d)*swarMask01, uint64(e)*swarMask01
	i := 0
	for len(src)-i >= 8 {
		w := binary.LittleEndian.Uint64(src[i : i+8])
		if m := textscan.HasByteMask(w^ma, 0) | textscan.HasByteMask(w^mb, 0) | textscan.HasByteMask(w^mc, 0) | textscan.HasByteMask(w^md, 0) | textscan.HasByteMask(w^me, 0); m != 0 {
			return i + bits.TrailingZeros64(m)>>3
		}
		i += 8
	}
	for ; i < len(src); i++ {
		if x := src[i]; x == a || x == b || x == c || x == d || x == e {
			return i
		}
	}
	return -1
}

// FindTextEscape returns the index of the first byte in src requiring
// PostgreSQL COPY TEXT escaping ('\\', delimiter, or control '\b'..'\r'),
// or -1 if src can be copied verbatim.
func FindTextEscape(src []byte, delimiter byte) int {
	const bsMask = uint64('\\') * swarMask01
	const lt0E = uint64(0x0e) * swarMask01
	checkDelim := delimiter < '\b' || delimiter > '\r'
	delimMask := uint64(delimiter) * swarMask01
	i := 0
	for len(src)-i >= 8 {
		w := binary.LittleEndian.Uint64(src[i : i+8])
		m := ((w - lt0E) &^ w) | textscan.HasByteMask(w^bsMask, 0)
		if checkDelim {
			m |= textscan.HasByteMask(w^delimMask, 0)
		}
		if m&swarMask80 != 0 {
			for j := i; j < i+8; j++ {
				if c := src[j]; c == '\\' || (checkDelim && c == delimiter) || (c >= '\b' && c <= '\r') {
					return j
				}
			}
		}
		i += 8
	}
	for ; i < len(src); i++ {
		if c := src[i]; c == '\\' || (checkDelim && c == delimiter) || (c >= '\b' && c <= '\r') {
			return i
		}
	}
	return -1
}

// FindCSVSpecial returns the index of the first byte matching delim, quote,
// escape, '\n', or '\r', or -1 if src contains none of them.
func FindCSVSpecial(src []byte, delim, quote, escape byte) int {
	return FindAny5(src, delim, quote, escape, '\n', '\r')
}

func swarNextQuoteOrEscape(buf []byte, pos int, sameEsc bool, quoteMask, escMask uint64) int {
	n := len(buf)
	for n-pos >= 8 {
		w := binary.LittleEndian.Uint64(buf[pos : pos+8])
		xq := w ^ quoteMask
		m := (xq - swarMask01) &^ xq
		if !sameEsc {
			xe := w ^ escMask
			m |= (xe - swarMask01) &^ xe
		}
		if m &= swarMask80; m != 0 {
			return pos + bits.TrailingZeros64(m)>>3
		}
		pos += 8
	}
	return pos
}

func swarNext3CarryFree(buf []byte, i, wordPos int, wordMask, m1, m2, m3 uint64) (pos, nextI, nextWordPos int, nextMask uint64, ok bool) {
	if wordMask != 0 {
		off := bits.TrailingZeros64(wordMask) >> 3
		return wordPos + off, i, wordPos, wordMask & (wordMask - 1), true
	}
	n := len(buf)
	for n-i >= 8 {
		w := binary.LittleEndian.Uint64(buf[i : i+8])
		x1, x2, x3 := w^m1, w^m2, w^m3
		m := ^((((x1&swarMask7F)+swarMask7F)|x1)&
			(((x2&swarMask7F)+swarMask7F)|x2)&
			(((x3&swarMask7F)+swarMask7F)|x3) | swarMask7F)
		if m != 0 {
			off := bits.TrailingZeros64(m) >> 3
			return i + off, i + 8, i, m & (m - 1), true
		}
		i += 8
	}
	b1, b2, b3 := byte(m1), byte(m2), byte(m3)
	for ; i < n; i++ {
		if c := buf[i]; c == b1 || c == b2 || c == b3 {
			return i, i + 1, wordPos, 0, true
		}
	}
	return i, i, wordPos, 0, false
}

// FindCSVRecord returns the index of the first unquoted '\n' in buf using
// 8-byte SWAR scanning, or -1 if buf ends mid-record.
func FindCSVRecord(buf []byte, delim, quote, escape byte) int {
	n := len(buf)
	delimMask := uint64(delim) * swarMask01
	quoteMask := uint64(quote) * swarMask01
	escMask := uint64(escape) * swarMask01
	const nlMask = uint64('\n') * swarMask01
	sameEsc := escape == quote
	inQuote := false
	atFieldStart := true
	i := 0
	for i < n {
		if inQuote {
			i = swarNextQuoteOrEscape(buf, i, sameEsc, quoteMask, escMask)
			if i >= n {
				return -1
			}
			c := buf[i]
			if c == escape {
				if sameEsc {
					if i+1 < n {
						if buf[i+1] == quote {
							i += 2
							continue
						}
						inQuote = false
						i++
						continue
					}
					return -1
				}
				if i+1 < n {
					i += 2
					continue
				}
				return -1
			}
			if c == quote {
				inQuote = false
			}
			i++
			continue
		}
		if !atFieldStart {
			for n-i >= 8 {
				w := binary.LittleEndian.Uint64(buf[i : i+8])
				xd := w ^ delimMask
				xn := w ^ nlMask
				if m := (((xd - swarMask01) &^ xd) | ((xn - swarMask01) &^ xn)) & swarMask80; m != 0 {
					i += bits.TrailingZeros64(m) >> 3
					break
				}
				i += 8
			}
			if i >= n {
				return -1
			}
		}
		c := buf[i]
		if atFieldStart && c == quote {
			inQuote = true
			atFieldStart = false
			i++
			continue
		}
		if c == '\n' {
			return i
		}
		atFieldStart = (c == delim)
		i++
	}
	return -1
}

// ParseInt64SWAR parses signed base-10 ASCII integers using fastconv SWAR
// 8-digit and 4-digit chunk conversion (zero unsafe, zero allocations).
func ParseInt64SWAR(raw []byte) (int64, bool) {
	n := len(raw)
	if n == 0 {
		return 0, false
	}
	neg := raw[0] == '-'
	i := 0
	if neg || raw[0] == '+' {
		i = 1
	}
	digits := n - i
	if digits <= 0 {
		return 0, false
	}
	if digits > 19 {
		v, err := strconv.ParseInt(string(raw), 10, 64)
		return v, err == nil
	}
	var u uint64
	for digits >= 8 {
		v, ok := fastconv.SWARParse8DigitsLE(binary.LittleEndian.Uint64(raw[i : i+8]))
		if !ok {
			return 0, false
		}
		u = u*100_000_000 + v
		i += 8
		digits -= 8
	}
	if digits >= 4 {
		v, ok := fastconv.SWARParse4DigitsLE(binary.LittleEndian.Uint32(raw[i : i+4]))
		if !ok {
			return 0, false
		}
		u = u*10_000 + uint64(v)
		i += 4
	}
	for ; i < n; i++ {
		d := raw[i] - '0'
		if d > 9 {
			return 0, false
		}
		u = u*10 + uint64(d)
	}
	if neg {
		if u > uint64(math.MaxInt64)+1 {
			return 0, false
		}
		if u == uint64(math.MaxInt64)+1 {
			return math.MinInt64, true
		}
		return -int64(u), true
	}
	if u > math.MaxInt64 {
		return 0, false
	}
	return int64(u), true
}

// ParseFloat64Fast parses float64 via fastconv.ParseFloat64Fast with a
// strconv.ParseFloat fallback for edge cases and extended exponents.
func ParseFloat64Fast(raw []byte) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	if v, ok := fastconv.ParseFloat64Fast(raw); ok {
		return v, true
	}
	v, err := strconv.ParseFloat(string(raw), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func putDigitPair(out []byte, val int) {
	p := val * 2
	out[0], out[1] = fastconv.DigitPairs[p], fastconv.DigitPairs[p+1]
}

func writeDateYYYYMMDD(out []byte, y, m, d int) {
	yh := y / 100
	putDigitPair(out[0:2], yh)
	putDigitPair(out[2:4], y-yh*100)
	out[4] = '-'
	putDigitPair(out[5:7], m)
	out[7] = '-'
	putDigitPair(out[8:10], d)
}

// AppendPGDateDaysDirect decodes PostgreSQL's 4-byte big-endian int32 days
// since 2000-01-01 directly into canonical "YYYY-MM-DD".
func AppendPGDateDaysDirect(dst, raw []byte) ([]byte, error) {
	if len(raw) != 4 {
		return dst, badBinaryLen("date", len(raw), 4)
	}
	days := int32(binary.BigEndian.Uint32(raw))
	if days == math.MinInt32 || days == math.MaxInt32 {
		return dst, pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, "a binary date parameter is infinite")
	}
	if days < minISODateDays || days > maxISODateDays {
		return dst, pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, "a binary date parameter is out of supported range")
	}
	y, m, d := CivilFromDays(int64(days) + pgEpochUnixDays)
	start := len(dst)
	if cap(dst)-start < 10 {
		dst = append(dst, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	} else {
		dst = dst[:start+10]
	}
	writeDateYYYYMMDD(dst[start:start+10], y, m, d)
	return dst, nil
}

// TimestampCache caches the most recently formatted UTC date and second
// prefixes within a single COPY batch to avoid repeated calendar divisions.
type TimestampCache struct {
	dayStartUS int64
	secStartUS int64
	hasDays    bool
	hasDaySec  bool
	prefixBuf  [19]byte
}

// AppendPGTimestampMicrosDirect decodes PostgreSQL's 8-byte big-endian int64
// microseconds since 2000-01-01 00:00:00[Z] directly into dst.
func AppendPGTimestampMicrosDirect(dst, raw []byte, withTZ bool) ([]byte, error) {
	return AppendPGTimestampMicrosCached(dst, raw, withTZ, nil)
}

// AppendPGTimestampMicrosCached writes canonical UTC timestamp text directly
// into dst, optionally reusing cache across rows within one batch.
func AppendPGTimestampMicrosCached(dst, raw []byte, withTZ bool, cache *TimestampCache) ([]byte, error) {
	tsName := "timestamp"
	if withTZ {
		tsName = "timestamptz"
	}
	if len(raw) != 8 {
		return dst, badBinaryLen(tsName, len(raw), 8)
	}
	us := int64(binary.BigEndian.Uint64(raw[:8]))
	if us == math.MinInt64 || us == math.MaxInt64 {
		return dst, pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, "a binary "+tsName+" parameter is infinite")
	}
	if us < minISOTimestampMicros || us > maxISOTimestampMicros {
		return dst, pgproto.NewError(pgproto.SQLStateNumericValueOutOfRange, "a binary "+tsName+" parameter is out of supported range")
	}

	start := len(dst)
	if cap(dst)-start < 27 {
		var grow [27]byte
		dst = append(dst, grow[:]...)
	} else {
		dst = dst[:start+27]
	}
	out := dst[start : start+27]

	sep := byte(' ')
	if withTZ {
		sep = 'T'
	}

	var micros int
	if cache != nil && cache.hasDaySec && us >= cache.secStartUS && us < cache.secStartUS+microsPerSecond {
		micros = int(us - cache.secStartUS)
		copy(out[0:19], cache.prefixBuf[:])
		out[10] = sep
	} else {
		var dayUS int64
		var dayStartUS int64
		if cache != nil && cache.hasDays && us >= cache.dayStartUS && us < cache.dayStartUS+microsPerDay {
			dayStartUS = cache.dayStartUS
			dayUS = us - dayStartUS
			copy(out[0:10], cache.prefixBuf[0:10])
		} else {
			days := us / microsPerDay
			dayUS = us % microsPerDay
			if dayUS < 0 {
				dayUS += microsPerDay
				days--
			}
			dayStartUS = us - dayUS
			y, m, d := CivilFromDays(days + pgEpochUnixDays)
			writeDateYYYYMMDD(out[0:10], y, m, d)
			if cache != nil {
				copy(cache.prefixBuf[0:10], out[0:10])
				cache.dayStartUS = dayStartUS
				cache.hasDays = true
			}
		}
		out[10] = sep
		daySec := int(dayUS / microsPerSecond)
		micros = int(dayUS - int64(daySec)*microsPerSecond)
		h := daySec / 3600
		remSec := daySec - h*3600
		mi := remSec / 60
		putDigitPair(out[11:13], h)
		out[13] = ':'
		putDigitPair(out[14:16], mi)
		out[16] = ':'
		putDigitPair(out[17:19], remSec-mi*60)
		if cache != nil {
			copy(cache.prefixBuf[10:19], out[10:19])
			cache.secStartUS = dayStartUS + int64(daySec)*microsPerSecond
			cache.hasDaySec = true
		}
	}

	n := 19
	if micros > 0 {
		fHi := micros / 10000
		fRem := micros - fHi*10000
		fMid := fRem / 100
		out[19] = '.'
		putDigitPair(out[20:22], fHi)
		putDigitPair(out[22:24], fMid)
		putDigitPair(out[24:26], fRem-fMid*100)
		n = 26
		for n > 20 && out[n-1] == '0' {
			n--
		}
	}
	if withTZ {
		out[n] = 'Z'
		n++
	}
	return dst[:start+n], nil
}
