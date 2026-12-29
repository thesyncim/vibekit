package pagechecksum

import (
	"fmt"
	"hash/crc32"
	"testing"

	"github.com/thesyncim/vibekit/crc32c"
)

func TestChecksumParityAllSizes(t *testing.T) {
	table := crc32.MakeTable(crc32.Castagnoli)
	data := make([]byte, 65536+32)
	for i := range data {
		data[i] = byte(i*131 + i>>4 + 17)
	}
	for size := 0; size <= 65536; size++ {
		input := data[:size]
		if got, want := Checksum(input), crc32.Checksum(input, table); got != want {
			t.Fatalf("size=%d: Checksum=%08x, want %08x", size, got, want)
		}
	}
	boundarySizes := []int{
		0, 1, 15, 16, 63, 64, 127, 128, 129, 143, 144, 145,
		255, 256, 257, 1023, 1024, 1025, 4095, 4096, 4097, 65535, 65536,
	}
	for alignment := 1; alignment < 16; alignment++ {
		for _, size := range boundarySizes {
			input := data[alignment : alignment+size]
			if got, want := Checksum(input), crc32.Checksum(input, table); got != want {
				t.Fatalf("alignment=%d size=%d: Checksum=%08x, want %08x", alignment, size, got, want)
			}
		}
	}
}

func FuzzChecksum(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("hello"))
	f.Add(make([]byte, 128))
	f.Add(make([]byte, 256))
	f.Add(make([]byte, 1024))
	f.Add(make([]byte, 4096))
	f.Fuzz(func(t *testing.T, data []byte) {
		if got, want := Checksum(data), crc32c.Checksum(data); got != want {
			t.Fatalf("len=%d: Checksum=%08x, want %08x", len(data), got, want)
		}
	})
}

func BenchmarkChecksum(b *testing.B) {
	for _, size := range []int{256, 1024, 4096, 65536} {
		data := make([]byte, size)
		for i := range data {
			data[i] = byte(i*131 + i>>4 + 17)
		}
		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			b.SetBytes(int64(size))
			b.ReportAllocs()
			var sink uint32
			for range b.N {
				sink ^= Checksum(data)
			}
			if sink == 0 && b.N < 0 {
				b.Fatal(sink)
			}
		})
		b.Run(fmt.Sprintf("stdlib_%dB", size), func(b *testing.B) {
			b.SetBytes(int64(size))
			b.ReportAllocs()
			var sink uint32
			for range b.N {
				sink ^= crc32c.Checksum(data)
			}
			if sink == 0 && b.N < 0 {
				b.Fatal(sink)
			}
		})
	}
}
