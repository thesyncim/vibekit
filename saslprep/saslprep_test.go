package saslprep

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeRFC4013Examples(t *testing.T) {
	// RFC 4013 §3 examples.
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "soft hyphen mapped to nothing", in: "I\u00ADX", want: "IX"},
		{name: "lowercase ascii", in: "user", want: "user"},
		{name: "uppercase ascii preserved", in: "USER", want: "USER"},
		{name: "feminine ordinal indicator", in: "\u00AA", want: "a"},
		{name: "roman numeral nine", in: "\u2168", want: "IX"},
		{name: "bell control prohibited", in: "\u0007", wantErr: ErrProhibited},
		{name: "bidi alef and digit", in: "\u0627\u0031", wantErr: ErrInvalidBidi},
		{name: "bidi alef digit beh valid", in: "\u0627\u0031\u0628", want: "\u0627\u0031\u0628"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.in)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Normalize(%q) error = %v, want %v", tc.in, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Normalize(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("Normalize(%q) = %q (%x), want %q (%x)", tc.in, got, []rune(got), tc.want, []rune(tc.want))
			}
		})
	}
}

func TestNormalizeASCIIFastPath(t *testing.T) {
	// Empty string.
	if got, err := Normalize(""); err != nil || got != "" {
		t.Fatalf("Normalize(\"\") = (%q, %v), want (\"\", nil)", got, err)
	}

	// All printable ASCII characters (0x20..0x7E) pass through unchanged.
	var b strings.Builder
	for r := rune(0x20); r <= 0x7E; r++ {
		b.WriteRune(r)
	}
	printable := b.String()
	got, err := Normalize(printable)
	if err != nil {
		t.Fatalf("Normalize(printable ASCII) unexpected error: %v", err)
	}
	if got != printable {
		t.Fatalf("Normalize(printable ASCII) = %q, want %q", got, printable)
	}

	// Zero-allocation guarantee for ASCII fast path.
	longASCII := strings.Repeat("user:pass-0123456789!~", 16)
	for _, tc := range []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"short", "postgres"},
		{"long", longASCII},
	} {
		allocs := testing.AllocsPerRun(100, func() {
			out, err := Normalize(tc.in)
			if err != nil || out != tc.in {
				t.Fatalf("Normalize(%q) = (%q, %v)", tc.in, out, err)
			}
		})
		if allocs != 0 {
			t.Fatalf("ASCII fast path %s allocated %v times, want 0", tc.name, allocs)
		}
	}
}

func TestNormalizeInvalidUTF8(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"single continuation", "\x80"},
		{"truncated 2-byte", "\xc3"},
		{"truncated 3-byte", "\xe2\x82"},
		{"truncated 4-byte", "\xf0\x9f\x98"},
		{"overlong slash", "\xc0\xaf"},
		{"utf8 encoded high surrogate", "\xed\xa0\x80"},
		{"utf8 encoded low surrogate", "\xed\xbf\xbf"},
		{"beyond unicode max", "\xf4\x90\x80\x80"},
		{"valid prefix then invalid", "alice\xff"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Normalize(tc.in); !errors.Is(err, ErrInvalidUTF8) {
				t.Fatalf("Normalize(%x) error = %v, want %v", tc.in, err, ErrInvalidUTF8)
			}
		})
	}
}

func TestNormalizeTableB1MappedToNothing(t *testing.T) {
	runes := []rune{
		0x00AD, 0x034F, 0x1806, 0x180B, 0x180C, 0x180D,
		0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF,
	}
	for r := rune(0xFE00); r <= 0xFE0F; r++ {
		runes = append(runes, r)
	}

	for _, r := range runes {
		in := "a" + string(r) + "b"
		got, err := Normalize(in)
		if err != nil {
			t.Fatalf("Normalize(a+U+%04X+b) unexpected error: %v", r, err)
		}
		if got != "ab" {
			t.Fatalf("Normalize(a+U+%04X+b) = %q, want %q", r, got, "ab")
		}
	}

	// Only B.1 runes reduce to empty string.
	if got, err := Normalize("\u00AD\u200B\u2060\uFE00\uFEFF"); err != nil || got != "" {
		t.Fatalf("Normalize(only B.1) = (%q, %v), want (\"\", nil)", got, err)
	}
}

func TestNormalizeTableC12NonASCIISpace(t *testing.T) {
	spaces := []rune{
		0x00A0, 0x1680,
		0x2000, 0x2001, 0x2002, 0x2003, 0x2004,
		0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A,
		0x202F, 0x205F, 0x3000,
	}
	for _, r := range spaces {
		if !isProhibited(r) {
			t.Fatalf("isProhibited(U+%04X) = false, want true", r)
		}
		in := "x" + string(r) + "y"
		got, err := Normalize(in)
		if err != nil {
			t.Fatalf("Normalize(x+U+%04X+y) unexpected error: %v", r, err)
		}
		if got != "x y" {
			t.Fatalf("Normalize(x+U+%04X+y) = %q, want %q", r, got, "x y")
		}
	}

	// U+200B is in both B.1 and C.1.2; B.1 mapping deletes it.
	if !isProhibited(0x200B) {
		t.Fatal("isProhibited(U+200B) = false, want true")
	}
	if got, err := Normalize("x\u200By"); err != nil || got != "xy" {
		t.Fatalf("Normalize(x+U+200B+y) = (%q, %v), want (\"xy\", nil)", got, err)
	}
}

func TestNormalizeProhibitedTables(t *testing.T) {
	// C.2.1: all ASCII control characters 0x00..0x1F and 0x7F.
	for r := rune(0x00); r <= 0x1F; r++ {
		if _, err := Normalize(string(r)); !errors.Is(err, ErrProhibited) {
			t.Fatalf("C.2.1 Normalize(U+%04X) error = %v, want ErrProhibited", r, err)
		}
		if _, err := Normalize("ok" + string(r) + "ok"); !errors.Is(err, ErrProhibited) {
			t.Fatalf("C.2.1 Normalize(embedded U+%04X) error = %v, want ErrProhibited", r, err)
		}
	}
	if _, err := Normalize(string(rune(0x7F))); !errors.Is(err, ErrProhibited) {
		t.Fatalf("C.2.1 Normalize(U+007F) error = %v, want ErrProhibited", err)
	}

	cases := []struct {
		table string
		runes []rune
	}{
		{
			table: "C.2.2",
			runes: []rune{
				0x0080, 0x0085, 0x009F,
				0x06DD, 0x070F, 0x180E,
				0x2028, 0x2029,
				0x2061, 0x2062, 0x2063,
				0x206A, 0x206F,
				0xFFF9, 0xFFFA, 0xFFFB, 0xFFFC,
				0x1D173, 0x1D176, 0x1D17A,
			},
		},
		{
			table: "C.3",
			runes: []rune{
				0xE000, 0xE123, 0xF8FF,
				0xF0000, 0xFFFFD,
				0x100000, 0x10FFFD,
			},
		},
		{
			table: "C.4",
			runes: []rune{
				0xFDD0, 0xFDE0, 0xFDEF,
				0xFFFE, 0xFFFF,
				0x1FFFE, 0x1FFFF,
				0x10FFFE, 0x10FFFF,
			},
		},
		{
			table: "C.6",
			runes: []rune{0xFFF9, 0xFFFA, 0xFFFB, 0xFFFC, 0xFFFD},
		},
		{
			table: "C.7",
			runes: []rune{0x2FF0, 0x2FF5, 0x2FFB},
		},
		{
			table: "C.8",
			runes: []rune{0x0340, 0x0341, 0x200E, 0x200F, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E},
		},
		{
			table: "C.9",
			runes: []rune{0xE0001, 0xE0020, 0xE0041, 0xE007F},
		},
	}

	for _, tc := range cases {
		t.Run(tc.table, func(t *testing.T) {
			for _, r := range tc.runes {
				if _, err := Normalize("a" + string(r) + "b"); !errors.Is(err, ErrProhibited) {
					t.Fatalf("%s Normalize(a+U+%04X+b) error = %v, want ErrProhibited", tc.table, r, err)
				}
			}
		})
	}

	// Verify C.2.2 runes shadowed by B.1 mapping are still flagged by isProhibited.
	for _, r := range []rune{0x200C, 0x200D, 0x2060, 0xFEFF} {
		if !isProhibited(r) {
			t.Fatalf("isProhibited(U+%04X) = false, want true", r)
		}
	}

	// C.5 surrogates cannot appear in valid UTF-8, so verify isProhibited directly.
	for _, r := range []rune{0xD800, 0xDBFF, 0xDC00, 0xDFFF} {
		if !isProhibited(r) {
			t.Fatalf("C.5 isProhibited(U+%04X) = false, want true", r)
		}
	}
}

func TestNormalizeBidiRules(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr error
	}{
		// Valid bidi sequences.
		{name: "single Arabic letter", in: "\u0627"},
		{name: "Hebrew word", in: "\u05E9\u05DC\u05D5\u05DD"},
		{name: "Arabic with internal digit", in: "\u0627\u0031\u0628"},
		{name: "Hebrew with internal space and digit", in: "\u05D0 42 \u05D1"},
		{name: "Arabic with stripped B.1 suffix", in: "\u0627\u0628\u200B"},
		{name: "Latin with Greek no RandAL", in: "abc\u03B1\u03B2"},
		{name: "ASCII digits and punctuation", in: "123-456"},

		// Invalid bidi sequences (RFC 3454 §6).
		{name: "RandAL followed by digit", in: "\u06271", wantErr: ErrInvalidBidi},
		{name: "digit followed by RandAL", in: "1\u0627", wantErr: ErrInvalidBidi},
		{name: "RandAL with leading space", in: " \u0627", wantErr: ErrInvalidBidi},
		{name: "RandAL with trailing space", in: "\u0627 ", wantErr: ErrInvalidBidi},
		{name: "RandAL mixed with ASCII LCat", in: "\u0627a\u0628", wantErr: ErrInvalidBidi},
		{name: "ASCII LCat then RandAL", in: "a\u0627", wantErr: ErrInvalidBidi},
		{name: "RandAL then ASCII LCat", in: "\u0627Z", wantErr: ErrInvalidBidi},
		{name: "RandAL mixed with Greek LCat", in: "\u0627\u03B1\u0628", wantErr: ErrInvalidBidi},
		{name: "Hebrew mixed with Latin-1 letter", in: "\u05D0\u00E9\u05D1", wantErr: ErrInvalidBidi},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.in)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Normalize(%q) error = %v, want %v", tc.in, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Normalize(%q) unexpected error: %v", tc.in, err)
			}
			want := strings.ReplaceAll(tc.in, "\u200B", "")
			if got != want {
				t.Fatalf("Normalize(%q) = %q, want %q", tc.in, got, want)
			}
		})
	}

	// Spot-check D.1/D.2 helper boundaries.
	if !isRandALCat(0x05BE) || !isRandALCat(0x0627) || !isRandALCat(0xFEFC) {
		t.Fatal("expected RandALCat runes to return true")
	}
	if isRandALCat('A') || isRandALCat('0') || isRandALCat(0x05BD) {
		t.Fatal("expected non-RandALCat runes to return false")
	}
	if !isLCat('A') || !isLCat('z') || !isLCat(0x00E9) || !isLCat(0x03B1) {
		t.Fatal("expected LCat runes to return true")
	}
	if isLCat('0') || isLCat(' ') || isLCat(0x0627) || isLCat(0x05D0) {
		t.Fatal("expected non-LCat runes to return false")
	}
}

func TestNormalizeHangul(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "composed LV stays LV", in: "\uAC00", want: "\uAC00"},
		{name: "composed LVT stays LVT", in: "\uAC01", want: "\uAC01"},
		{name: "last Hangul syllable", in: "\uD7A3", want: "\uD7A3"},
		{name: "L + V composes to LV", in: "\u1100\u1161", want: "\uAC00"},
		{name: "L + V + T composes to LVT", in: "\u1100\u1161\u11A8", want: "\uAC01"},
		{name: "LV + T composes to LVT", in: "\uAC00\u11A8", want: "\uAC01"},
		{name: "last L+V+T", in: "\u1112\u1175\u11C2", want: "\uD7A3"},
		{name: "mixed ASCII and Hangul", in: "ko:\u1100\u1161\u11A8!", want: "ko:\uAC01!"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.in)
			if err != nil {
				t.Fatalf("Normalize(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("Normalize(%x) = %x, want %x", []rune(tc.in), []rune(got), []rune(tc.want))
			}
		})
	}
}

func TestNormalizeLatinDecompositionAndComposition(t *testing.T) {
	// Every entry in latinDecomp must stay precomposed and compose from (base, mark).
	for comp, pair := range latinDecomp {
		precomposed := string(comp)
		decomposed := string([]rune{pair.base, pair.mark})

		gotPre, err := Normalize(precomposed)
		if err != nil {
			t.Fatalf("Normalize(U+%04X) unexpected error: %v", comp, err)
		}
		if gotPre != precomposed {
			t.Fatalf("Normalize(U+%04X) = %x, want %x", comp, []rune(gotPre), []rune(precomposed))
		}

		gotDec, err := Normalize(decomposed)
		if err != nil {
			t.Fatalf("Normalize(U+%04X+U+%04X) unexpected error: %v", pair.base, pair.mark, err)
		}
		if gotDec != precomposed {
			t.Fatalf("Normalize(U+%04X+U+%04X) = %x, want %x", pair.base, pair.mark, []rune(gotDec), []rune(precomposed))
		}
	}

	// Canonical reordering of combining marks (CCC: 202 < 220 < 230).
	reordered1, err := Normalize("e\u0301\u0323")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	reordered2, err := Normalize("e\u0323\u0301")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reordered1 != reordered2 {
		t.Fatalf("reordering mismatch: %x vs %x", []rune(reordered1), []rune(reordered2))
	}
	// U+0323 (220) sorts before U+0301 (230), then e+U+0301 composes to U+00E9
	// because lastClass (220) < chClass (230).
	if got := []rune(reordered1); len(got) != 2 || got[0] != 0x00E9 || got[1] != 0x0323 {
		t.Fatalf("unexpected normalized runes: %x, want [e9 323]", got)
	}
	// Verify reorderCombiningMarks places U+0323 (220) before U+0301 (230).
	marks := []rune{'e', 0x0301, 0x0323}
	reorderCombiningMarks(marks)
	if marks[0] != 'e' || marks[1] != 0x0323 || marks[2] != 0x0301 {
		t.Fatalf("unexpected reordered runes: %x, want [65 323 301]", marks)
	}

	// Cedilla (202) before acute (230) composes with 'c' (U+00E7) while acute remains.
	got, err := Normalize("c\u0301\u0327")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := "\u00E7\u0301"; got != want {
		t.Fatalf("Normalize(c+acute+cedilla) = %x, want %x", []rune(got), []rune(want))
	}

	// Same CCC (230) blocks composition of the second mark with the starter.
	got, err = Normalize("a\u0300\u0301")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := "\u00E0\u0301"; got != want {
		t.Fatalf("Normalize(a+grave+acute) = %x, want %x", []rune(got), []rune(want))
	}

	// Spot-check combining classes.
	cccTests := []struct {
		r    rune
		want uint8
	}{
		{'a', 0},
		{0x0334, 1},
		{0x0327, 202},
		{0x031B, 216},
		{0x0323, 220},
		{0x0301, 230},
		{0x0315, 232},
		{0x0345, 240},
		{0x034F, 0},
	}
	for _, tc := range cccTests {
		if got := combiningClass(tc.r); got != tc.want {
			t.Fatalf("combiningClass(U+%04X) = %d, want %d", tc.r, got, tc.want)
		}
	}
}

func TestNormalizeFullwidthAndCompatibility(t *testing.T) {
	// Every fullwidth ASCII variant U+FF01..U+FF5E maps to 0x21..0x7E.
	for r := rune(0xFF01); r <= 0xFF5E; r++ {
		want := string(r - 0xFEE0)
		got, err := Normalize(string(r))
		if err != nil {
			t.Fatalf("Normalize(U+%04X) unexpected error: %v", r, err)
		}
		if got != want {
			t.Fatalf("Normalize(U+%04X) = %q, want %q", r, got, want)
		}
	}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "fullwidth word", in: "\uFF28\uFF45\uFF4C\uFF4C\uFF4F\uFF01", want: "Hello!"},
		{name: "roman upper", in: "\u2160\u2163\u2168\u216F", want: "IIVIXM"},
		{name: "roman lower", in: "\u2170\u2173\u2178\u217F", want: "iivixm"},
		{name: "superscript digits", in: "\u2070\u00B9\u00B2\u00B3\u2074\u2079", want: "012349"},
		{name: "subscript digits", in: "\u2080\u2085\u2089", want: "059"},
		{name: "ordinals", in: "\u00AA\u00BA", want: "ao"},
		{name: "micro", in: "\u00B5", want: "\u03BC"},
		{name: "fractions", in: "\u00BC \u00BD \u00BE", want: "1\u20444 1\u20442 3\u20444"},
		{name: "IJ/ij/Ldot/ldot/napos/longs", in: "\u0132\u0133\u013F\u0140\u0149\u017F", want: "IJijL\u00B7l\u00B7\u02BCns"},
		{name: "leaders", in: "\u2024\u2025\u2026", want: "......"},
		{name: "symbols", in: "\u2116\u2122\u2126\u212A\u212B", want: "NoTM\u03A9K\u00C5"},
		{name: "ligatures", in: "\uFB00\uFB01\uFB02\uFB03\uFB04\uFB05\uFB06", want: "fffiflffifflstst"},
		{name: "fullwidth plus soft hyphen and ligature", in: "\uFF21\u00AD\uFB01\u00A0\u2162", want: "Afi III"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.in)
			if err != nil {
				t.Fatalf("Normalize(%q) unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("Normalize(%x) = %q (%x), want %q (%x)", []rune(tc.in), got, []rune(got), tc.want, []rune(tc.want))
			}
		})
	}
}
