// Package saslprep implements RFC 4013 SASLprep (built on RFC 3454) in pure Go
// without external Unicode dependencies.
package saslprep

import (
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrInvalidUTF8 reports an input byte sequence that is not valid UTF-8.
	ErrInvalidUTF8 = errors.New("saslprep: invalid UTF-8")
	// ErrProhibited reports a rune forbidden by RFC 4013 §2.3.
	ErrProhibited = errors.New("saslprep: prohibited character")
	// ErrInvalidBidi reports a string violating RFC 3454 §6 bidirectional rules.
	ErrInvalidBidi = errors.New("saslprep: invalid bidirectional character sequence")
)

// Normalize applies RFC 4013 SASLprep to s:
//  1. Zero-allocation fast path for printable ASCII (0x20..0x7E); ASCII
//     control characters (C.2.1) are rejected immediately.
//  2. Mapping: RFC 3454 Table B.1 (commonly mapped to nothing) -> deleted,
//     Table C.1.2 (non-ASCII space) -> ASCII space (0x20).
//  3. Normalization: pure-Go NFKC covering algorithmic Hangul (Unicode §3.12),
//     fullwidth ASCII, common compatibility sequences (ligatures, Roman
//     numerals, superscripts/subscripts, fractions), and canonical
//     decomposition/CCC-reordering/composition for Latin-1 and Latin Extended-A
//     with combining diacritical marks (U+0300..U+034E).
//     Full Unicode NFKC tables for rare scripts require golang.org/x/text,
//     which is intentionally not a dependency of this module.
//  4. Prohibition check: C.1.2, C.2.1, C.2.2, C.3, C.4, C.5, C.6, C.7, C.8, C.9.
//  5. Bidirectional check: RFC 3454 §6 (Appendix D.1 RandALCat and D.2 LCat).
func Normalize(s string) (string, error) {
	// Zero-allocation ASCII fast path.
	allASCII := true
	for i := range len(s) {
		c := s[i]
		if c >= 0x80 {
			allASCII = false
			break
		}
		if c < 0x20 || c == 0x7f {
			return "", fmt.Errorf("%w: U+%04X", ErrProhibited, rune(c))
		}
	}
	if allASCII {
		return s, nil
	}

	if !utf8.ValidString(s) {
		return "", ErrInvalidUTF8
	}

	// Step 1: Map B.1 -> nothing and C.1.2 -> ASCII space (0x20),
	// and Step 2a: decompose into a rune slice.
	runes := make([]rune, 0, len(s))
	for _, r := range s {
		if isMappedToNothing(r) {
			continue
		}
		if isNonASCIISpace(r) {
			runes = append(runes, ' ')
			continue
		}
		runes = appendDecomposed(runes, r)
	}

	// Step 2b: canonical ordering by combining class, then composition.
	reorderCombiningMarks(runes)
	runes = composeRunes(runes)

	// Step 3: reject prohibited characters.
	for _, r := range runes {
		if isProhibited(r) {
			return "", fmt.Errorf("%w: U+%04X", ErrProhibited, r)
		}
	}

	// Step 4: RFC 3454 §6 bidirectional check.
	if len(runes) > 0 {
		var hasRandAL, hasL bool
		for _, r := range runes {
			if isRandALCat(r) {
				hasRandAL = true
			} else if isLCat(r) {
				hasL = true
			}
		}
		if hasRandAL && (hasL || !isRandALCat(runes[0]) || !isRandALCat(runes[len(runes)-1])) {
			return "", ErrInvalidBidi
		}
	}

	return string(runes), nil
}

// isMappedToNothing implements RFC 3454 Table B.1.
func isMappedToNothing(r rune) bool {
	switch r {
	case 0x00AD, 0x034F, 0x1806, 0x180B, 0x180C, 0x180D,
		0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF:
		return true
	}
	return r >= 0xFE00 && r <= 0xFE0F
}

// isNonASCIISpace implements RFC 3454 Table C.1.2.
func isNonASCIISpace(r rune) bool {
	switch r {
	case 0x00A0, 0x1680, 0x202F, 0x205F, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200B
}

// isProhibited implements RFC 4013 §2.3 (RFC 3454 Tables C.1.2, C.2.1, C.2.2,
// C.3, C.4, C.5, C.6, C.7, C.8, and C.9).
func isProhibited(r rune) bool {
	// Fast accept for printable ASCII.
	if r >= 0x20 && r <= 0x7E {
		return false
	}
	// C.2.1 ASCII control characters.
	if r < 0x20 || r == 0x7F {
		return true
	}
	// C.1.2 non-ASCII space characters.
	if isNonASCIISpace(r) {
		return true
	}
	// C.2.2 non-ASCII control characters.
	if (r >= 0x0080 && r <= 0x009F) ||
		r == 0x06DD || r == 0x070F || r == 0x180E ||
		r == 0x200C || r == 0x200D ||
		r == 0x2028 || r == 0x2029 ||
		(r >= 0x2060 && r <= 0x2063) ||
		(r >= 0x206A && r <= 0x206F) ||
		r == 0xFEFF ||
		(r >= 0xFFF9 && r <= 0xFFFC) ||
		(r >= 0x1D173 && r <= 0x1D17A) {
		return true
	}
	// C.3 private use.
	if (r >= 0xE000 && r <= 0xF8FF) ||
		(r >= 0xF0000 && r <= 0xFFFFD) ||
		(r >= 0x100000 && r <= 0x10FFFD) {
		return true
	}
	// C.4 non-character code points.
	if (r >= 0xFDD0 && r <= 0xFDEF) || (r <= 0x10FFFF && r&0xFFFE == 0xFFFE) {
		return true
	}
	// C.5 surrogate code points.
	if r >= 0xD800 && r <= 0xDFFF {
		return true
	}
	// C.6 inappropriate for plain text.
	if r >= 0xFFF9 && r <= 0xFFFD {
		return true
	}
	// C.7 inappropriate for canonical representation.
	if r >= 0x2FF0 && r <= 0x2FFB {
		return true
	}
	// C.8 change display properties or deprecated.
	switch r {
	case 0x0340, 0x0341, 0x200E, 0x200F:
		return true
	}
	if r >= 0x202A && r <= 0x202E {
		return true
	}
	// C.9 tagging characters.
	if r == 0xE0001 || (r >= 0xE0020 && r <= 0xE007F) {
		return true
	}
	return false
}

// isRandALCat implements RFC 3454 Appendix D.1 (right-to-left / Arabic letters).
func isRandALCat(r rune) bool {
	if r < 0x05BE {
		return false
	}
	switch r {
	case 0x05BE, 0x05C0, 0x05C3, 0x061B, 0x061F, 0x06DD, 0x0710, 0x07B1,
		0x200F, 0xFB1D, 0xFB3E:
		return true
	}
	switch {
	case r >= 0x05D0 && r <= 0x05EA,
		r >= 0x05F0 && r <= 0x05F4,
		r >= 0x0621 && r <= 0x063A,
		r >= 0x0640 && r <= 0x064A,
		r >= 0x066D && r <= 0x066F,
		r >= 0x0671 && r <= 0x06D5,
		r >= 0x06E5 && r <= 0x06E6,
		r >= 0x06FA && r <= 0x06FE,
		r >= 0x0700 && r <= 0x070D,
		r >= 0x0712 && r <= 0x072C,
		r >= 0x0780 && r <= 0x07A5,
		r >= 0xFB1F && r <= 0xFB28,
		r >= 0xFB2A && r <= 0xFB36,
		r >= 0xFB38 && r <= 0xFB3C,
		r >= 0xFB40 && r <= 0xFB41,
		r >= 0xFB43 && r <= 0xFB44,
		r >= 0xFB46 && r <= 0xFBB1,
		r >= 0xFBD3 && r <= 0xFD3D,
		r >= 0xFD50 && r <= 0xFD8F,
		r >= 0xFD92 && r <= 0xFDC7,
		r >= 0xFDF0 && r <= 0xFDFC,
		r >= 0xFE70 && r <= 0xFE74,
		r >= 0xFE76 && r <= 0xFEFC:
		return true
	}
	return false
}

// isLCat approximates RFC 3454 Appendix D.2 (strong left-to-right characters).
func isLCat(r rune) bool {
	if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
		return true
	}
	if r < 0x0080 || isRandALCat(r) {
		return false
	}
	return unicode.IsLetter(r)
}

// Hangul algorithmic constants (Unicode Standard §3.12).
const (
	hangulSBase  = 0xAC00
	hangulLBase  = 0x1100
	hangulVBase  = 0x1161
	hangulTBase  = 0x11A7
	hangulLCount = 19
	hangulVCount = 21
	hangulTCount = 28
	hangulNCount = hangulVCount * hangulTCount // 588
	hangulSCount = hangulLCount * hangulNCount // 11172
)

type canonPair struct {
	base rune
	mark rune
}

// latinDecomp maps precomposed Latin-1 Supplement and Latin Extended-A runes
// to their canonical (base, combining mark) decomposition.
var latinDecomp = map[rune]canonPair{
	// Latin-1 uppercase
	0x00C0: {'A', 0x0300}, 0x00C1: {'A', 0x0301}, 0x00C2: {'A', 0x0302}, 0x00C3: {'A', 0x0303},
	0x00C4: {'A', 0x0308}, 0x00C5: {'A', 0x030A}, 0x00C7: {'C', 0x0327},
	0x00C8: {'E', 0x0300}, 0x00C9: {'E', 0x0301}, 0x00CA: {'E', 0x0302}, 0x00CB: {'E', 0x0308},
	0x00CC: {'I', 0x0300}, 0x00CD: {'I', 0x0301}, 0x00CE: {'I', 0x0302}, 0x00CF: {'I', 0x0308},
	0x00D1: {'N', 0x0303},
	0x00D2: {'O', 0x0300}, 0x00D3: {'O', 0x0301}, 0x00D4: {'O', 0x0302}, 0x00D5: {'O', 0x0303}, 0x00D6: {'O', 0x0308},
	0x00D9: {'U', 0x0300}, 0x00DA: {'U', 0x0301}, 0x00DB: {'U', 0x0302}, 0x00DC: {'U', 0x0308},
	0x00DD: {'Y', 0x0301},
	// Latin-1 lowercase
	0x00E0: {'a', 0x0300}, 0x00E1: {'a', 0x0301}, 0x00E2: {'a', 0x0302}, 0x00E3: {'a', 0x0303},
	0x00E4: {'a', 0x0308}, 0x00E5: {'a', 0x030A}, 0x00E7: {'c', 0x0327},
	0x00E8: {'e', 0x0300}, 0x00E9: {'e', 0x0301}, 0x00EA: {'e', 0x0302}, 0x00EB: {'e', 0x0308},
	0x00EC: {'i', 0x0300}, 0x00ED: {'i', 0x0301}, 0x00EE: {'i', 0x0302}, 0x00EF: {'i', 0x0308},
	0x00F1: {'n', 0x0303},
	0x00F2: {'o', 0x0300}, 0x00F3: {'o', 0x0301}, 0x00F4: {'o', 0x0302}, 0x00F5: {'o', 0x0303}, 0x00F6: {'o', 0x0308},
	0x00F9: {'u', 0x0300}, 0x00FA: {'u', 0x0301}, 0x00FB: {'u', 0x0302}, 0x00FC: {'u', 0x0308},
	0x00FD: {'y', 0x0301}, 0x00FF: {'y', 0x0308},
	// Latin Extended-A
	0x0100: {'A', 0x0304}, 0x0101: {'a', 0x0304}, 0x0102: {'A', 0x0306}, 0x0103: {'a', 0x0306},
	0x0104: {'A', 0x0328}, 0x0105: {'a', 0x0328}, 0x0106: {'C', 0x0301}, 0x0107: {'c', 0x0301},
	0x0108: {'C', 0x0302}, 0x0109: {'c', 0x0302}, 0x010A: {'C', 0x0307}, 0x010B: {'c', 0x0307},
	0x010C: {'C', 0x030C}, 0x010D: {'c', 0x030C}, 0x010E: {'D', 0x030C}, 0x010F: {'d', 0x030C},
	0x0112: {'E', 0x0304}, 0x0113: {'e', 0x0304}, 0x0114: {'E', 0x0306}, 0x0115: {'e', 0x0306},
	0x0116: {'E', 0x0307}, 0x0117: {'e', 0x0307}, 0x0118: {'E', 0x0328}, 0x0119: {'e', 0x0328},
	0x011A: {'E', 0x030C}, 0x011B: {'e', 0x030C}, 0x011C: {'G', 0x0302}, 0x011D: {'g', 0x0302},
	0x011E: {'G', 0x0306}, 0x011F: {'g', 0x0306}, 0x0120: {'G', 0x0307}, 0x0121: {'g', 0x0307},
	0x0122: {'G', 0x0327}, 0x0123: {'g', 0x0327}, 0x0124: {'H', 0x0302}, 0x0125: {'h', 0x0302},
	0x0128: {'I', 0x0303}, 0x0129: {'i', 0x0303}, 0x012A: {'I', 0x0304}, 0x012B: {'i', 0x0304},
	0x012C: {'I', 0x0306}, 0x012D: {'i', 0x0306}, 0x012E: {'I', 0x0328}, 0x012F: {'i', 0x0328},
	0x0130: {'I', 0x0307}, 0x0134: {'J', 0x0302}, 0x0135: {'j', 0x0302}, 0x0136: {'K', 0x0327},
	0x0137: {'k', 0x0327}, 0x0139: {'L', 0x0301}, 0x013A: {'l', 0x0301}, 0x013B: {'L', 0x0327},
	0x013C: {'l', 0x0327}, 0x013D: {'L', 0x030C}, 0x013E: {'l', 0x030C}, 0x0143: {'N', 0x0301},
	0x0144: {'n', 0x0301}, 0x0145: {'N', 0x0327}, 0x0146: {'n', 0x0327}, 0x0147: {'N', 0x030C},
	0x0148: {'n', 0x030C}, 0x014C: {'O', 0x0304}, 0x014D: {'o', 0x0304}, 0x014E: {'O', 0x0306},
	0x014F: {'o', 0x0306}, 0x0150: {'O', 0x030B}, 0x0151: {'o', 0x030B}, 0x0154: {'R', 0x0301},
	0x0155: {'r', 0x0301}, 0x0156: {'R', 0x0327}, 0x0157: {'r', 0x0327}, 0x0158: {'R', 0x030C},
	0x0159: {'r', 0x030C}, 0x015A: {'S', 0x0301}, 0x015B: {'s', 0x0301}, 0x015C: {'S', 0x0302},
	0x015D: {'s', 0x0302}, 0x015E: {'S', 0x0327}, 0x015F: {'s', 0x0327}, 0x0160: {'S', 0x030C},
	0x0161: {'s', 0x030C}, 0x0162: {'T', 0x0327}, 0x0163: {'t', 0x0327}, 0x0164: {'T', 0x030C},
	0x0165: {'t', 0x030C}, 0x0168: {'U', 0x0303}, 0x0169: {'u', 0x0303}, 0x016A: {'U', 0x0304},
	0x016B: {'u', 0x0304}, 0x016C: {'U', 0x0306}, 0x016D: {'u', 0x0306}, 0x016E: {'U', 0x030A},
	0x016F: {'u', 0x030A}, 0x0170: {'U', 0x030B}, 0x0171: {'u', 0x030B}, 0x0172: {'U', 0x0328},
	0x0173: {'u', 0x0328}, 0x0174: {'W', 0x0302}, 0x0175: {'w', 0x0302}, 0x0176: {'Y', 0x0302},
	0x0177: {'y', 0x0302}, 0x0178: {'Y', 0x0308}, 0x0179: {'Z', 0x0301}, 0x017A: {'z', 0x0301},
	0x017B: {'Z', 0x0307}, 0x017C: {'z', 0x0307}, 0x017D: {'Z', 0x030C}, 0x017E: {'z', 0x030C},
}

var latinCompose = func() map[canonPair]rune {
	m := make(map[canonPair]rune, len(latinDecomp))
	for comp, pair := range latinDecomp {
		m[pair] = comp
	}
	return m
}()

var romanUpper = [16]string{
	"I", "II", "III", "IV", "V", "VI", "VII", "VIII",
	"IX", "X", "XI", "XII", "L", "C", "D", "M",
}

var romanLower = [16]string{
	"i", "ii", "iii", "iv", "v", "vi", "vii", "viii",
	"ix", "x", "xi", "xii", "l", "c", "d", "m",
}

func appendDecomposed(dst []rune, r rune) []rune {
	// Algorithmic Hangul decomposition.
	if r >= hangulSBase && r < hangulSBase+hangulSCount {
		sIdx := r - hangulSBase
		l := hangulLBase + sIdx/hangulNCount
		v := hangulVBase + (sIdx%hangulNCount)/hangulTCount
		t := sIdx % hangulTCount
		dst = append(dst, l, v)
		if t != 0 {
			dst = append(dst, hangulTBase+t)
		}
		return dst
	}
	// Fullwidth ASCII variants U+FF01..U+FF5E -> 0x21..0x7E.
	if r >= 0xFF01 && r <= 0xFF5E {
		return append(dst, r-0xFEE0)
	}
	// Roman numerals U+2160..U+217F.
	if r >= 0x2160 && r <= 0x216F {
		return append(dst, []rune(romanUpper[r-0x2160])...)
	}
	if r >= 0x2170 && r <= 0x217F {
		return append(dst, []rune(romanLower[r-0x2170])...)
	}
	// Superscript/subscript digits.
	if r >= 0x2074 && r <= 0x2079 {
		return append(dst, '0'+(r-0x2070))
	}
	if r >= 0x2080 && r <= 0x2089 {
		return append(dst, '0'+(r-0x2080))
	}
	// Common compatibility decompositions.
	switch r {
	case 0x00AA:
		return append(dst, 'a')
	case 0x00B2:
		return append(dst, '2')
	case 0x00B3:
		return append(dst, '3')
	case 0x00B5:
		return append(dst, 0x03BC)
	case 0x00B9:
		return append(dst, '1')
	case 0x00BA:
		return append(dst, 'o')
	case 0x00BC:
		return append(dst, '1', 0x2044, '4')
	case 0x00BD:
		return append(dst, '1', 0x2044, '2')
	case 0x00BE:
		return append(dst, '3', 0x2044, '4')
	case 0x0132:
		return append(dst, 'I', 'J')
	case 0x0133:
		return append(dst, 'i', 'j')
	case 0x013F:
		return append(dst, 'L', 0x00B7)
	case 0x0140:
		return append(dst, 'l', 0x00B7)
	case 0x0149:
		return append(dst, 0x02BC, 'n')
	case 0x017F:
		return append(dst, 's')
	case 0x2024:
		return append(dst, '.')
	case 0x2025:
		return append(dst, '.', '.')
	case 0x2026:
		return append(dst, '.', '.', '.')
	case 0x2070:
		return append(dst, '0')
	case 0x2116:
		return append(dst, 'N', 'o')
	case 0x2122:
		return append(dst, 'T', 'M')
	case 0x2126:
		return append(dst, 0x03A9)
	case 0x212A:
		return append(dst, 'K')
	case 0x212B:
		return append(dst, 'A', 0x030A)
	case 0xFB00:
		return append(dst, 'f', 'f')
	case 0xFB01:
		return append(dst, 'f', 'i')
	case 0xFB02:
		return append(dst, 'f', 'l')
	case 0xFB03:
		return append(dst, 'f', 'f', 'i')
	case 0xFB04:
		return append(dst, 'f', 'f', 'l')
	case 0xFB05, 0xFB06:
		return append(dst, 's', 't')
	}
	if pair, ok := latinDecomp[r]; ok {
		return append(dst, pair.base, pair.mark)
	}
	return append(dst, r)
}

// combiningClass returns the Unicode Canonical Combining Class for the
// combining diacritical marks block (U+0300..U+034E).
func combiningClass(r rune) uint8 {
	if r < 0x0300 || r > 0x034E {
		return 0
	}
	switch {
	case r == 0x0315 || r == 0x031B || r == 0x031A:
		return mapAboveRight(r)
	case r == 0x0316 || r == 0x0317 || r == 0x0318 || r == 0x0319 ||
		r == 0x031C || r == 0x031D || r == 0x031E || r == 0x031F ||
		r == 0x0320 || (r >= 0x0323 && r <= 0x0326) ||
		(r >= 0x0329 && r <= 0x0333) ||
		(r >= 0x0339 && r <= 0x033C) ||
		r == 0x0347 || r == 0x0348 || r == 0x0349 || r == 0x034D || r == 0x034E:
		return 220 // below
	case r == 0x0321 || r == 0x0322:
		return 202 // attached below
	case r == 0x0327 || r == 0x0328:
		return 202 // attached below / ogonek
	case r == 0x0334 || r == 0x0335 || r == 0x0336 || r == 0x0337 || r == 0x0338:
		return 1 // overlay
	case r == 0x0345:
		return 240 // iota subscript
	case r == 0x0300 || r == 0x0301 || r == 0x0302 || r == 0x0303 ||
		r == 0x0304 || r == 0x0305 || r == 0x0306 || r == 0x0307 ||
		r == 0x0308 || r == 0x0309 || r == 0x030A || r == 0x030B ||
		r == 0x030C || r == 0x030D || r == 0x030E || r == 0x030F ||
		r == 0x0310 || r == 0x0311 || r == 0x0312 || r == 0x0313 ||
		r == 0x0314 || r == 0x033D || r == 0x033E || r == 0x033F ||
		r == 0x0340 || r == 0x0341 || r == 0x0342 || r == 0x0343 ||
		r == 0x0344 || r == 0x0346 || r == 0x034A || r == 0x034B || r == 0x034C:
		return 230 // above
	default:
		return 0
	}
}

func mapAboveRight(r rune) uint8 {
	if r == 0x031B {
		return 216
	}
	return 232
}

// reorderCombiningMarks performs stable insertion sort on each contiguous run
// of non-zero combining class marks (Unicode UAX #15 Canonical Ordering).
func reorderCombiningMarks(runes []rune) {
	for i := 1; i < len(runes); i++ {
		cc := combiningClass(runes[i])
		if cc == 0 {
			continue
		}
		r := runes[i]
		j := i - 1
		for j >= 0 && combiningClass(runes[j]) > cc {
			runes[j+1] = runes[j]
			j--
		}
		runes[j+1] = r
	}
}

// composeRunes performs Unicode Canonical Composition for Hangul syllables
// and the Latin-1 / Latin Extended-A composition table.
func composeRunes(runes []rune) []rune {
	if len(runes) < 2 {
		return runes
	}
	starterPos := 0
	starter := runes[0]
	starterClass := combiningClass(starter)
	lastClass := starterClass
	writePos := 1
	for i := 1; i < len(runes); i++ {
		ch := runes[i]
		chClass := combiningClass(ch)
		if starterClass == 0 && (lastClass == 0 || lastClass < chClass) {
			if comp, ok := composePair(starter, ch); ok {
				starter = comp
				runes[starterPos] = comp
				continue
			}
		}
		if chClass == 0 {
			starterPos = writePos
			starter = ch
			starterClass = 0
			lastClass = 0
		} else {
			lastClass = chClass
		}
		runes[writePos] = ch
		writePos++
	}
	return runes[:writePos]
}

func composePair(a, b rune) (rune, bool) {
	// Hangul L + V -> LV.
	if a >= hangulLBase && a < hangulLBase+hangulLCount &&
		b >= hangulVBase && b < hangulVBase+hangulVCount {
		return hangulSBase + ((a-hangulLBase)*hangulVCount+(b-hangulVBase))*hangulTCount, true
	}
	// Hangul LV + T -> LVT.
	if a >= hangulSBase && a < hangulSBase+hangulSCount &&
		(a-hangulSBase)%hangulTCount == 0 &&
		b > hangulTBase && b < hangulTBase+hangulTCount {
		return a + (b - hangulTBase), true
	}
	comp, ok := latinCompose[canonPair{a, b}]
	return comp, ok
}
