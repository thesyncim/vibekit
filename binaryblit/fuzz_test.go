package binaryblit

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func FuzzSwapAndFrame(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		n32 := len(data) / 4
		gotSwap32, err := SwapInt32LEToBEInto(nil, data, n32)
		if err != nil {
			t.Fatal(err)
		}
		wantSwap32 := make([]byte, n32*4)
		for i := range n32 {
			binary.BigEndian.PutUint32(wantSwap32[i*4:], binary.LittleEndian.Uint32(data[i*4:]))
		}
		if !bytes.Equal(gotSwap32, wantSwap32) {
			t.Fatalf("swap32 mismatch for len=%d", len(data))
		}
		gotFrame32, err := FrameInt32LEInto(nil, data, n32)
		if err != nil {
			t.Fatal(err)
		}
		for i := range n32 {
			if binary.BigEndian.Uint32(gotFrame32[i*8:]) != 4 ||
				!bytes.Equal(gotFrame32[i*8+4:i*8+8], wantSwap32[i*4:i*4+4]) {
				t.Fatalf("frame32 mismatch at i=%d", i)
			}
		}

		n64 := len(data) / 8
		gotSwap64, err := SwapInt64LEToBEInto(nil, data, n64)
		if err != nil {
			t.Fatal(err)
		}
		gotFrame64, err := FrameInt64LEInto(nil, data, n64)
		if err != nil {
			t.Fatal(err)
		}
		for i := range n64 {
			want := binary.LittleEndian.Uint64(data[i*8:])
			if binary.BigEndian.Uint64(gotSwap64[i*8:]) != want {
				t.Fatalf("swap64 mismatch at i=%d", i)
			}
			if binary.BigEndian.Uint32(gotFrame64[i*12:]) != 8 ||
				binary.BigEndian.Uint64(gotFrame64[i*12+4:]) != want {
				t.Fatalf("frame64 mismatch at i=%d", i)
			}
		}
	})
}
