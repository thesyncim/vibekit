package pgv3enc

import (
	"github.com/thesyncim/vibekit/fastconv"
	"github.com/thesyncim/vibekit/textscan"
)

// PostgreSQL binary wire bounds for temporal scalar parameters.
const (
	// MinISODateDays is 0001-01-01 relative to PostgreSQL's 2000-01-01 epoch.
	MinISODateDays int32 = -730119
	// MaxISODateDays is 9999-12-31 relative to PostgreSQL's 2000-01-01 epoch.
	MaxISODateDays int32 = 2921939

	// MaxPGTimeMicros is 24:00:00 in microseconds (inclusive).
	MaxPGTimeMicros int64 = 86_400_000_000

	// MinISOTimestampMicros is 0001-01-01 00:00:00.000000 relative to
	// PostgreSQL's 2000-01-01 00:00:00 UTC epoch.
	MinISOTimestampMicros int64 = -63_082_281_600_000_000
	// MaxISOTimestampMicros is 9999-12-31 23:59:59.999999 relative to
	// PostgreSQL's 2000-01-01 00:00:00 UTC epoch.
	MaxISOTimestampMicros int64 = 252_455_615_999_999_999
)

// DaysFromCivil returns days since 1970-01-01 for a valid proleptic Gregorian
// civil date via fastconv.FastDaysFromCivil.
func DaysFromCivil(y, m, d int) int64 {
	return int64(fastconv.FastDaysFromCivil(y, m, d))
}

// CivilFromDays is the exact inverse of DaysFromCivil (Howard Hinnant's
// days-to-civil algorithm), mapping days since 1970-01-01 to proleptic
// Gregorian (y, m, d) without allocations.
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

// DaysInMonth returns the number of days in the proleptic Gregorian month.
func DaysInMonth(year, month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if (year%4 == 0 && year%100 != 0) || year%400 == 0 {
			return 29
		}
		return 28
	default:
		return 0
	}
}

// AppendISODate appends YYYY-MM-DD to dst using zero-allocation digit pairs.
func AppendISODate(dst []byte, year, month, day int) []byte {
	if year < 0 || year > 9999 {
		dst = fastconv.AppendInt64(dst, int64(year))
		var tail [6]byte
		tail[0] = '-'
		tail[1] = fastconv.DigitPairs[month*2]
		tail[2] = fastconv.DigitPairs[month*2+1]
		tail[3] = '-'
		tail[4] = fastconv.DigitPairs[day*2]
		tail[5] = fastconv.DigitPairs[day*2+1]
		return append(dst, tail[:]...)
	}
	var buf [10]byte
	hi := (year / 100) * 2
	lo := (year % 100) * 2
	buf[0] = fastconv.DigitPairs[hi]
	buf[1] = fastconv.DigitPairs[hi+1]
	buf[2] = fastconv.DigitPairs[lo]
	buf[3] = fastconv.DigitPairs[lo+1]
	buf[4] = '-'
	buf[5] = fastconv.DigitPairs[month*2]
	buf[6] = fastconv.DigitPairs[month*2+1]
	buf[7] = '-'
	buf[8] = fastconv.DigitPairs[day*2]
	buf[9] = fastconv.DigitPairs[day*2+1]
	return append(dst, buf[:]...)
}

// AppendISOTime appends HH:MM:SS or HH:MM:SS.ffffff (with trailing fractional
// zeros stripped) to dst without allocations.
func AppendISOTime(dst []byte, hour, minute, second, micros int) []byte {
	var buf [15]byte
	buf[0] = fastconv.DigitPairs[hour*2]
	buf[1] = fastconv.DigitPairs[hour*2+1]
	buf[2] = ':'
	buf[3] = fastconv.DigitPairs[minute*2]
	buf[4] = fastconv.DigitPairs[minute*2+1]
	buf[5] = ':'
	buf[6] = fastconv.DigitPairs[second*2]
	buf[7] = fastconv.DigitPairs[second*2+1]
	if micros == 0 {
		return append(dst, buf[:8]...)
	}
	buf[8] = '.'
	hi := (micros / 10000) * 2
	mid := ((micros / 100) % 100) * 2
	lo := (micros % 100) * 2
	buf[9] = fastconv.DigitPairs[hi]
	buf[10] = fastconv.DigitPairs[hi+1]
	buf[11] = fastconv.DigitPairs[mid]
	buf[12] = fastconv.DigitPairs[mid+1]
	buf[13] = fastconv.DigitPairs[lo]
	buf[14] = fastconv.DigitPairs[lo+1]
	n := 15
	for n > 9 && buf[n-1] == '0' {
		n--
	}
	return append(dst, buf[:n]...)
}

// ParseISODateStrict parses an exact 10-byte YYYY-MM-DD proleptic Gregorian
// calendar date.
func ParseISODateStrict(s []byte) (year, month, day int, ok bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return 0, 0, 0, false
	}
	for _, idx := range [...]int{0, 1, 2, 3, 5, 6, 8, 9} {
		if s[idx] < '0' || s[idx] > '9' {
			return 0, 0, 0, false
		}
	}
	year = int(s[0]-'0')*1000 + int(s[1]-'0')*100 + int(s[2]-'0')*10 + int(s[3]-'0')
	month = int(s[5]-'0')*10 + int(s[6]-'0')
	day = int(s[8]-'0')*10 + int(s[9]-'0')
	if month < 1 || month > 12 || day < 1 || day > DaysInMonth(year, month) {
		return 0, 0, 0, false
	}
	return year, month, day, true
}

func parse2Digits(a, b byte) (int, bool) {
	if a < '0' || a > '9' || b < '0' || b > '9' {
		return 0, false
	}
	return int(a-'0')*10 + int(b-'0'), true
}

func twoDigits(a, b byte) uint {
	x, y := uint(a)-'0', uint(b)-'0'
	if x > 9 || y > 9 {
		return 1 << 20
	}
	return x*10 + y
}

// ParsePGTimeText parses a PostgreSQL text-format time (00:00 through 24:00:00
// inclusive, with optional seconds and 1..9 fractional digits) into
// microseconds since midnight.
func ParsePGTimeText(s []byte) (int64, bool) {
	if len(s) < 4 {
		return 0, false
	}
	i := 0
	if s[i] < '0' || s[i] > '9' {
		return 0, false
	}
	hour := int(s[i] - '0')
	i++
	if i < len(s) && s[i] >= '0' && s[i] <= '9' {
		hour = hour*10 + int(s[i]-'0')
		i++
	}
	if i >= len(s) || s[i] != ':' {
		return 0, false
	}
	i++
	if i+2 > len(s) {
		return 0, false
	}
	minute, ok := parse2Digits(s[i], s[i+1])
	if !ok {
		return 0, false
	}
	i += 2

	second := 0
	micros := int64(0)
	nonZeroSubMicro := false
	if i < len(s) {
		if s[i] != ':' {
			return 0, false
		}
		i++
		if i+2 > len(s) {
			return 0, false
		}
		second, ok = parse2Digits(s[i], s[i+1])
		if !ok {
			return 0, false
		}
		i += 2
		if i < len(s) {
			if s[i] != '.' {
				return 0, false
			}
			i++
			fracLen := len(s) - i
			if fracLen == 0 || fracLen > 9 {
				return 0, false
			}
			scale := int64(100_000)
			for j := 0; j < fracLen; j++ {
				ch := s[i+j]
				if ch < '0' || ch > '9' {
					return 0, false
				}
				d := int64(ch - '0')
				if scale > 0 {
					micros += d * scale
					scale /= 10
				} else if d != 0 {
					nonZeroSubMicro = true
				}
			}
		}
	}

	if hour == 24 {
		if minute != 0 || second != 0 || micros != 0 || nonZeroSubMicro {
			return 0, false
		}
		return MaxPGTimeMicros, true
	}
	if hour > 23 || minute > 59 || second > 59 {
		return 0, false
	}
	return (int64(hour)*3600+int64(minute)*60+int64(second))*1_000_000 + micros, true
}

// ParsePGTimestampText parses an ISO-like PostgreSQL date or timestamp with
// optional fractional seconds (1..9 digits) and optional UTC offset.
func ParsePGTimestampText(s []byte) (y, m, d, h, mi, se, micros, offsetSec int, ok bool) {
	if len(s) < 10 {
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	y, m, d, ok = ParseISODateStrict(s[:10])
	if !ok {
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	if len(s) == 10 {
		return y, m, d, 0, 0, 0, 0, 0, true
	}
	if s[10] != ' ' && s[10] != 'T' && s[10] != 't' {
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	i := 11
	if i+8 > len(s) || s[i+2] != ':' || s[i+5] != ':' {
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	var okH, okM, okS bool
	h, okH = parse2Digits(s[i], s[i+1])
	mi, okM = parse2Digits(s[i+3], s[i+4])
	se, okS = parse2Digits(s[i+6], s[i+7])
	if !okH || !okM || !okS || h > 23 || mi > 59 || se > 59 {
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	i += 8
	if i < len(s) && s[i] == '.' {
		i++
		fracStart := i
		scale := 100_000
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if scale > 0 {
				micros += int(s[i]-'0') * scale
				scale /= 10
			}
			i++
		}
		fracLen := i - fracStart
		if fracLen == 0 || fracLen > 9 {
			return 0, 0, 0, 0, 0, 0, 0, 0, false
		}
	}
	if i == len(s) {
		return y, m, d, h, mi, se, micros, 0, true
	}
	switch s[i] {
	case 'Z', 'z':
		if i+1 != len(s) {
			return 0, 0, 0, 0, 0, 0, 0, 0, false
		}
		return y, m, d, h, mi, se, micros, 0, true
	case '+', '-':
		tzSign := 1
		if s[i] == '-' {
			tzSign = -1
		}
		i++
		if i+2 > len(s) {
			return 0, 0, 0, 0, 0, 0, 0, 0, false
		}
		tzH, okTH := parse2Digits(s[i], s[i+1])
		if !okTH || tzH > 23 {
			return 0, 0, 0, 0, 0, 0, 0, 0, false
		}
		i += 2
		tzM, tzS := 0, 0
		rem := s[i:]
		switch len(rem) {
		case 0:
		case 2:
			var okTM bool
			tzM, okTM = parse2Digits(rem[0], rem[1])
			if !okTM || tzM > 59 {
				return 0, 0, 0, 0, 0, 0, 0, 0, false
			}
		case 3:
			if rem[0] != ':' {
				return 0, 0, 0, 0, 0, 0, 0, 0, false
			}
			var okTM bool
			tzM, okTM = parse2Digits(rem[1], rem[2])
			if !okTM || tzM > 59 {
				return 0, 0, 0, 0, 0, 0, 0, 0, false
			}
		case 6:
			if rem[0] != ':' || rem[3] != ':' {
				return 0, 0, 0, 0, 0, 0, 0, 0, false
			}
			var okTM, okTS bool
			tzM, okTM = parse2Digits(rem[1], rem[2])
			tzS, okTS = parse2Digits(rem[4], rem[5])
			if !okTM || !okTS || tzM > 59 || tzS > 59 {
				return 0, 0, 0, 0, 0, 0, 0, 0, false
			}
		default:
			return 0, 0, 0, 0, 0, 0, 0, 0, false
		}
		offsetSec = tzSign * (tzH*3600 + tzM*60 + tzS)
		return y, m, d, h, mi, se, micros, offsetSec, true
	default:
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
}

// ParsePGDateDays parses a PostgreSQL text date or timestamp into days since
// PostgreSQL's 2000-01-01 epoch.
func ParsePGDateDays(text []byte) (int32, bool) {
	trimmed := TrimASCIIBytes(text)
	if y, m, d, ok := ParseISODateStrict(trimmed); ok {
		return int32(DaysFromCivil(y, m, d) - PGEpochDays), true
	}
	if y, m, d, _, _, _, _, _, ok := ParsePGTimestampText(trimmed); ok {
		return int32(DaysFromCivil(y, m, d) - PGEpochDays), true
	}
	return 0, false
}

// ParsePGTimestampMicros parses a PostgreSQL text timestamp into microseconds
// since 2000-01-01 00:00:00 (UTC-adjusted when withTZ is true).
func ParsePGTimestampMicros(text []byte, withTZ bool) (int64, bool) {
	y, m, d, h, mi, se, micros, offsetSec, ok := ParsePGTimestampText(TrimASCIIBytes(text))
	if !ok {
		return 0, false
	}
	days := DaysFromCivil(y, m, d) - PGEpochDays
	sec := days*86400 + int64(h)*3600 + int64(mi)*60 + int64(se)
	if withTZ {
		sec -= int64(offsetSec)
	}
	return sec*1_000_000 + int64(micros), true
}

// ISOTime holds the broken-down components of YYYY-MM-DD HH:MM:SS.
type ISOTime struct {
	Century, Year, Month, Day, Hour, Minute, Second uint
}

// Micros returns microseconds since PostgreSQL's 2000-01-01 00:00:00 epoch for
// t and its validated optional fractional slice (including leading '.').
func (t ISOTime) Micros(fraction []byte) int64 {
	us := 0
	if len(fraction) != 0 {
		for _, c := range fraction[1:] {
			us = us*10 + int(c-'0')
		}
		us *= int(pow10Table[7-len(fraction)])
	}
	days := DaysFromCivil(int(t.Century*100+t.Year), int(t.Month), int(t.Day)) - PGEpochDays
	return (days*86400+int64(t.Hour*3600+t.Minute*60+t.Second))*1e6 + int64(us)
}

// ParseISOTimestamp fast-parses a UTC timestamp with space or 'T' separator,
// optional 1..6 fractional digits, and optional trailing 'Z'. Days 29..31 are
// rejected so the caller can fall back to calendar-aware ParsePGTimestampText.
func ParseISOTimestamp(text []byte) (at ISOTime, fraction []byte, ok bool) {
	if len(text) < 19 || text[4] != '-' || text[7] != '-' || (text[10] != ' ' && text[10] != 'T') ||
		text[13] != ':' || text[16] != ':' {
		return at, nil, false
	}
	at.Century, at.Year = twoDigits(text[0], text[1]), twoDigits(text[2], text[3])
	at.Month, at.Day = twoDigits(text[5], text[6]), twoDigits(text[8], text[9])
	at.Hour, at.Minute, at.Second = twoDigits(text[11], text[12]), twoDigits(text[14], text[15]), twoDigits(text[17], text[18])
	if at.Century > 99 || at.Year > 99 || at.Month-1 > 11 || at.Day-1 > 27 ||
		at.Hour > 23 || at.Minute > 59 || at.Second > 59 {
		return at, nil, false
	}
	fraction = text[19:]
	if n := len(fraction); n != 0 && fraction[n-1] == 'Z' {
		fraction = fraction[:n-1]
	}
	if len(fraction) == 0 {
		return at, nil, true
	}
	if len(fraction) < 2 || len(fraction) > 7 || fraction[0] != '.' {
		return at, nil, false
	}
	for _, c := range fraction[1:] {
		if c-'0' > 9 {
			return at, nil, false
		}
	}
	return at, fraction, true
}

// AppendTimestampText appends timestamp_out's or, at UTC, timestamptz_out's
// spelling. It returns false for non-finite or unparseable values so callers
// can emit them unchanged.
func AppendTimestampText(dst, text []byte, withTZ bool) ([]byte, bool) {
	if _, fraction, ok := ParseISOTimestamp(text); ok {
		n := len(fraction)
		for n > 1 && fraction[n-1] == '0' {
			n--
		}
		if n == 1 {
			n = 0 // trailing decimal point
		}
		at := len(dst)
		dst = append(append(dst, text[:19]...), fraction[:n]...)
		dst[at+10] = ' '
		if withTZ {
			dst = append(dst, "+00"...)
		}
		return dst, true
	}
	y, m, d, h, mi, se, micros, offset, ok := ParsePGTimestampText(TrimASCIIBytes(text))
	if !ok {
		return dst, false
	}
	if withTZ && offset != 0 {
		sec := DaysFromCivil(y, m, d)*86400 + int64(h)*3600 + int64(mi)*60 + int64(se) - int64(offset)
		days := sec / 86400
		if sec %= 86400; sec < 0 {
			sec += 86400
			days--
		}
		if y, m, d = CivilFromDays(days); y < 0 || y > 9999 {
			return dst, false
		}
		h, mi, se = int(sec/3600), int(sec%3600/60), int(sec%60)
	}
	dst = append(AppendISODate(dst, y, m, d), ' ')
	dst = AppendISOTime(dst, h, mi, se, micros)
	if withTZ {
		dst = append(dst, "+00"...)
	}
	return dst, true
}

// IsPGInfinity reports whether trimmed is case-insensitively "infinity",
// "+infinity", or "-infinity".
func IsPGInfinity(trimmed []byte) bool {
	switch len(trimmed) {
	case 8:
		return textscan.EqualFoldUpper(trimmed, "INFINITY")
	case 9:
		return (trimmed[0] == '-' || trimmed[0] == '+') && textscan.EqualFoldUpper(trimmed[1:], "INFINITY")
	default:
		return false
	}
}
