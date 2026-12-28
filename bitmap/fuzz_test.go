package bitmap

import (
	"encoding/binary"
	"testing"
)

func FuzzBitmapOps(f *testing.F) {
	f.Add([]byte{0, 0, 1, 0, 2, 0, 255, 255}, []byte{1, 0, 2, 0, 3, 0})
	f.Add([]byte{}, []byte{0, 0, 10, 0})
	f.Fuzz(func(t *testing.T, rawA, rawB []byte) {
		decodeIDs := func(b []byte) []uint32 {
			// Limit domain to two 64K-doc chunks (131072) so dense Arena tests stay fast.
			n := len(b) / 2
			if n > 256 {
				n = 256
			}
			out := make([]uint32, n)
			for i := range n {
				lo := uint32(binary.LittleEndian.Uint16(b[i*2 : i*2+2]))
				hi := uint32(0)
				if i%3 == 0 && b[i*2]&1 == 1 {
					hi = 1 << ChunkBits
				}
				out[i] = hi | lo
			}
			return out
		}

		idsA := decodeIDs(rawA)
		idsB := decodeIDs(rawB)
		setA := make(map[uint32]struct{}, len(idsA))
		setB := make(map[uint32]struct{}, len(idsB))
		for _, id := range idsA {
			setA[id] = struct{}{}
		}
		for _, id := range idsB {
			setB[id] = struct{}{}
		}

		bmA := Build(idsA)
		bmB := Build(idsB)

		// Marshal/Unmarshal round-trip for bmA.
		if bmA != nil {
			frame, err := bmA.MarshalAppend(nil)
			if err != nil {
				t.Fatalf("MarshalAppend: %v", err)
			}
			var rt Bitmap
			if err := UnmarshalInto(frame, &rt); err != nil {
				t.Fatalf("UnmarshalInto: %v", err)
			}
			if rt.Card != bmA.Card || rt.Card != uint32(len(setA)) {
				t.Fatalf("round-trip card = %d, want %d (ref %d)", rt.Card, bmA.Card, len(setA))
			}
			for id := range setA {
				if !rt.Contains(id) {
					t.Fatalf("round-trip missing id %d", id)
				}
			}
		}

		// AndInto matches set intersection.
		if bmA != nil && bmB != nil {
			var dst Bitmap
			var sc Scratch
			AndInto(&dst, []*Bitmap{bmA, bmB}, &sc)
			wantCard := 0
			for id := range setA {
				if _, ok := setB[id]; ok {
					wantCard++
					if !dst.Contains(id) {
						t.Fatalf("AndInto missing %d", id)
					}
				} else if dst.Contains(id) {
					t.Fatalf("AndInto unexpectedly contains %d", id)
				}
			}
			if int(dst.Card) != wantCard {
				t.Fatalf("AndInto card = %d, want %d", dst.Card, wantCard)
			}
		}

		// Fail-closed UnmarshalInto on arbitrary bytes.
		var sink Bitmap
		_ = UnmarshalInto(rawA, &sink)
	})
}
