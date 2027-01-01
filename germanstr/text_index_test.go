package germanstr

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func TestTextIndexSWARBorrowRegression(t *testing.T) {
	cases := []struct {
		name   string
		text   []byte
		needle []byte
	}{
		{
			name:   "000_vs_001_uuid",
			text:   []byte("001c0898-1234-5678-9abc-def012345678"),
			needle: []byte("000"),
		},
		{
			name:   "gap1_00_vs_01",
			text:   []byte("01010101010101010101"),
			needle: []byte("00"),
		},
		{
			name:   "gap1_nul_00_vs_01",
			text:   []byte("\x00\x01\x02\x03\x04\x05\x06\x07"),
			needle: []byte("\x00\x00"),
		},
		{
			name:   "gap2_nul_000_vs_001",
			text:   []byte("\x00\x00\x01\x02\x03\x04\x05\x06"),
			needle: []byte("\x00\x00\x00"),
		},
		{
			name:   "borrow_in_last_byte_lane",
			text:   []byte("xx001001xxxxxxxx"),
			needle: []byte("000"),
		},
		{
			name:   "borrow_before_real_match",
			text:   []byte("001c0898-000-end"),
			needle: []byte("000"),
		},
		{
			name:   "gap1_borrow_before_real_match",
			text:   []byte("\x00\x01\x00\x00zzzz"),
			needle: []byte("\x00\x00"),
		},
		{
			name:   "borrow_run_0001_vs_0000",
			text:   []byte("\x00\x00\x00\x01\x01\x01\x01\x01"),
			needle: []byte("\x00\x00\x00\x00"),
		},
	}

	// Test each case at offsets covering the 32-byte SWAR loop, the 8-byte SWAR
	// loop, and the trailing bytes.Index fallback.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, prefixLen := range []int{0, 1, 7, 8, 15, 31, 32, 33, 63, 64, 71} {
				for _, suffixLen := range []int{0, 1, 8, 32, 64, 96} {
					hay := make([]byte, 0, prefixLen+len(tc.text)+suffixLen)
					hay = append(hay, bytes.Repeat([]byte("z"), prefixLen)...)
					hay = append(hay, tc.text...)
					hay = append(hay, bytes.Repeat([]byte("z"), suffixLen)...)
					want := bytes.Index(hay, tc.needle)
					got := TextIndex(hay, tc.needle)
					if got != want {
						t.Fatalf("prefix=%d suffix=%d needle=%q hay=%q: got %d want %d",
							prefixLen, suffixLen, tc.needle, hay, got, want)
					}
				}
			}
		})
	}
}

func TestTextIndexDifferential(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x5741525f424f5252, 0x0000000000000001))

	alphabets := []struct {
		name  string
		bytes []byte
	}{
		{name: "digits_012", bytes: []byte("012")},
		{name: "binary_012", bytes: []byte{0x00, 0x01, 0x02}},
		{name: "high_bits", bytes: []byte{0x7f, 0x80, 0x81, 0xfe, 0xff, 0x00, 0x01}},
		{name: "ascii_printable", bytes: []byte("0123456789abcdef-XYZ")},
		{name: "full_byte", bytes: nil},
	}

	const iterationsPerAlphabet = 1200 // 5 * 1200 = 6000 randomized haystacks
	for _, alpha := range alphabets {
		t.Run(alpha.name, func(t *testing.T) {
			hayBuf := make([]byte, 512)
			needleBuf := make([]byte, 32)
			fill := func(dst []byte) {
				if len(alpha.bytes) == 0 {
					for i := range dst {
						dst[i] = byte(rng.IntN(256))
					}
					return
				}
				for i := range dst {
					dst[i] = alpha.bytes[rng.IntN(len(alpha.bytes))]
				}
			}

			for i := range iterationsPerAlphabet {
				hayLen := 64 + rng.IntN(512-64+1)
				hay := hayBuf[:hayLen]
				fill(hay)

				needleLen := 1 + rng.IntN(32)
				needle := needleBuf[:needleLen]
				if i%2 == 0 {
					fill(needle)
				} else {
					start := rng.IntN(hayLen - needleLen + 1)
					copy(needle, hay[start:start+needleLen])
					if i%4 == 1 && needleLen > 1 {
						// Mutate one byte to create near-miss candidates.
						pos := rng.IntN(needleLen)
						needle[pos] ^= 1
					}
				}

				want := bytes.Index(hay, needle)
				got := TextIndex(hay, needle)
				if got != want {
					t.Fatalf("iter=%d hayLen=%d needle=%x hay=%x: got %d want %d",
						i, hayLen, needle, hay, got, want)
				}
			}
		})
	}
}
