package pgv3enc

import (
	"encoding/hex"
	"strings"

	"github.com/thesyncim/vibekit/textscan"
)

// IsSQLSpace reports whether b is an ASCII SQL whitespace byte.
func IsSQLSpace(b byte) bool {
	return textscan.IsSpace(b)
}

// TrimASCII trims leading and trailing ASCII SQL whitespace from raw without
// allocating.
func TrimASCII[S ~[]byte | ~string](raw S) S {
	start := 0
	for start < len(raw) && IsSQLSpace(raw[start]) {
		start++
	}
	end := len(raw)
	for end > start && IsSQLSpace(raw[end-1]) {
		end--
	}
	return raw[start:end]
}

// TrimASCIIBytes trims leading and trailing ASCII SQL whitespace from raw and
// caps the returned slice's capacity to its length.
func TrimASCIIBytes(raw []byte) []byte {
	trimmed := TrimASCII(raw)
	return trimmed[:len(trimmed):len(trimmed)]
}

func eqFoldASCIIUpper(s, upper string) bool {
	if len(s) != len(upper) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c != upper[i] {
			return false
		}
	}
	return true
}

// ParseBoolGUC interprets a PostgreSQL boolean GUC setting string ("1", "on",
// "yes", "true", ignoring surrounding quotes and whitespace).
func ParseBoolGUC(v string) bool {
	s := strings.TrimSpace(strings.Trim(v, "'\""))
	switch len(s) {
	case 1:
		return s[0] == '1'
	case 2:
		return eqFoldASCIIUpper(s, "ON")
	case 3:
		return eqFoldASCIIUpper(s, "YES")
	case 4:
		return eqFoldASCIIUpper(s, "TRUE")
	default:
		return false
	}
}

// IsCanonicalLowerUUID reports whether raw is a 36-byte lowercase hyphenated
// RFC 4122 UUID ("xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx").
func IsCanonicalLowerUUID(raw []byte) bool {
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return false
	}
	for i, b := range raw {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !((b >= '0' && b <= '9') || (b >= 'a' && b <= 'f')) {
			return false
		}
	}
	return true
}

// ParseUUIDBytes decodes an ASCII UUID string containing 32 hex digits and any
// number of '-' separators into out.
func ParseUUIDBytes(s []byte, out *[16]byte) bool {
	var clean [32]byte
	n := 0
	for _, b := range s {
		if b == '-' {
			continue
		}
		if n >= 32 {
			return false
		}
		clean[n] = b
		n++
	}
	if n != 32 {
		return false
	}
	_, err := hex.Decode(out[:], clean[:])
	return err == nil
}

// ParseCanonicalUUIDBytes decodes a hyphenated (36-byte), compact (32-byte),
// or braced (38-byte) RFC 4122 UUID into out without allocations.
func ParseCanonicalUUIDBytes(text []byte, out *[16]byte) bool {
	switch len(text) {
	case 38:
		if text[0] != '{' || text[37] != '}' {
			return false
		}
		text = text[1:37]
		fallthrough
	case 36:
		if text[8] != '-' || text[13] != '-' || text[18] != '-' || text[23] != '-' {
			return false
		}
		return decodeUUIDPairs(text, [16]int{
			0, 2, 4, 6, 9, 11, 14, 16,
			19, 21, 24, 26, 28, 30, 32, 34,
		}, out)
	case 32:
		return decodeUUIDPairs(text, [16]int{
			0, 2, 4, 6, 8, 10, 12, 14,
			16, 18, 20, 22, 24, 26, 28, 30,
		}, out)
	default:
		return false
	}
}

func decodeUUIDPairs(text []byte, offsets [16]int, out *[16]byte) bool {
	var invalid byte
	var tmp [16]byte
	for i, off := range offsets {
		hi := textscan.HexDigit(text[off])
		lo := textscan.HexDigit(text[off+1])
		invalid |= (hi | lo) & 0xf0
		tmp[i] = (hi << 4) | lo
	}
	if invalid != 0 {
		return false
	}
	*out = tmp
	return true
}

const hexDigitsLower = "0123456789abcdef"

// AppendUUID appends the canonical 36-byte lowercase hyphenated RFC 4122 form
// of u to dst without allocations.
func AppendUUID(dst []byte, u *[16]byte) []byte {
	var buf [36]byte
	j := 0
	for i, b := range u {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			buf[j] = '-'
			j++
		}
		buf[j] = hexDigitsLower[b>>4]
		buf[j+1] = hexDigitsLower[b&0x0f]
		j += 2
	}
	return append(dst, buf[:]...)
}
