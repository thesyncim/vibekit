package orderedkey

import (
	"bytes"
	"testing"
)

func FuzzOrderedKeyRoundTrip(f *testing.F) {
	f.Add([]byte("hello\x00world"), []byte("123.4500"), int64(-42), uint8(0))
	f.Add([]byte(""), []byte("-0.0"), int64(0), uint8(1))
	f.Add([]byte("a"), []byte("1e+20"), int64(9223372036854775807), uint8(2))
	f.Add([]byte{0xff, 0x00, 0x01}, []byte("-9.87e-5"), int64(-9223372036854775808), uint8(3))

	f.Fuzz(func(t *testing.T, s, num []byte, iv int64, flags uint8) {
		dir := Ascending
		if flags&1 != 0 {
			dir = Descending
		}

		// String round-trip (both directions): AppendString rejects invalid UTF-8.
		if sk, ok := AppendString(nil, s, dir); ok {
			comp, buf, next, err := DecodeComponent(nil, sk, 0)
			if err != nil {
				t.Fatalf("DecodeComponent(string): %v", err)
			}
			if comp.Kind != KindString || comp.Descending != (dir == Descending) || next != len(sk) {
				t.Fatalf("string component mismatch: comp=%+v next=%d len=%d", comp, next, len(sk))
			}
			if !bytes.Equal(buf[comp.PayloadStart:comp.PayloadEnd], s) {
				t.Fatalf("string payload mismatch: got %x want %x", buf[comp.PayloadStart:comp.PayloadEnd], s)
			}
		}

		// Int64 ascending fast path round-trip & SmallInteger check.
		ik := AppendInt64Ascending(nil, iv)
		if end, ok := AscendingNumberEnd(ik, 0); !ok || end != len(ik) {
			t.Fatalf("AscendingNumberEnd(int64 %d): ok=%v end=%d len=%d", iv, ok, end, len(ik))
		}
		icomp, ibuf, inext, err := DecodeComponent(nil, ik, 0)
		if err != nil {
			t.Fatalf("DecodeComponent(int64 %d): %v", iv, err)
		}
		if icomp.Kind != KindNumber || icomp.Descending || inext != len(ik) {
			t.Fatalf("int64 component mismatch: %+v next=%d len=%d", icomp, inext, len(ik))
		}
		reenc, ok := AppendNumber(nil, ibuf[icomp.PayloadStart:icomp.PayloadEnd], Ascending)
		if !ok || !bytes.Equal(reenc, ik) {
			t.Fatalf("int64 re-encode mismatch for %d: got %x want %x", iv, reenc, ik)
		}

		// Arbitrary number syntax: if accepted, must decode and re-encode identically.
		if nk, ok := AppendNumber(nil, num, dir); ok {
			if dir == Ascending {
				if end, ok := AscendingNumberEnd(nk, 0); !ok || end != len(nk) {
					t.Fatalf("AscendingNumberEnd(%q): ok=%v end=%d len=%d", num, ok, end, len(nk))
				}
			}
			nc, nbuf, nnext, err := DecodeComponent(nil, nk, 0)
			if err != nil {
				t.Fatalf("DecodeComponent(number %q): %v", num, err)
			}
			if nc.Kind != KindNumber || nc.Descending != (dir == Descending) || nnext != len(nk) {
				t.Fatalf("number component mismatch for %q: %+v", num, nc)
			}
			re, ok := AppendNumber(nil, nbuf[nc.PayloadStart:nc.PayloadEnd], dir)
			if !ok || !bytes.Equal(re, nk) {
				t.Fatalf("number re-encode mismatch for %q: got %x want %x", num, re, nk)
			}
		}

		// Fail-closed decode of arbitrary bytes.
		_, _, _, _ = DecodeComponent(nil, s, 0)
	})
}
