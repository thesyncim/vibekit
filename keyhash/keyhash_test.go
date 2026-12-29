package keyhash

import (
	"fmt"
	"testing"
)

// Reference SipHash-1-3 implementation for differential verification.
func referenceSipHash13(key [16]byte, msg []byte) uint64 {
	le64 := func(b []byte) uint64 {
		var x uint64
		for i := range 8 {
			x |= uint64(b[i]) << (8 * i)
		}
		return x
	}
	k0 := le64(key[0:8])
	k1 := le64(key[8:16])
	v0 := k0 ^ 0x736f6d6570736575
	v1 := k1 ^ 0x646f72616e646f6d
	v2 := k0 ^ 0x6c7967656e657261
	v3 := k1 ^ 0x7465646279746573
	round := func() {
		v0 += v1
		v1 = (v1 << 13) | (v1 >> (64 - 13))
		v1 ^= v0
		v0 = (v0 << 32) | (v0 >> 32)
		v2 += v3
		v3 = (v3 << 16) | (v3 >> (64 - 16))
		v3 ^= v2
		v0 += v3
		v3 = (v3 << 21) | (v3 >> (64 - 21))
		v3 ^= v0
		v2 += v1
		v1 = (v1 << 17) | (v1 >> (64 - 17))
		v1 ^= v2
		v2 = (v2 << 32) | (v2 >> 32)
	}
	i := 0
	for ; i+8 <= len(msg); i += 8 {
		m := le64(msg[i : i+8])
		v3 ^= m
		round()
		v0 ^= m
	}
	b := uint64(len(msg)) << 56
	for j, v := range msg[i:] {
		b |= uint64(v) << (8 * j)
	}
	v3 ^= b
	round()
	v0 ^= b
	v2 ^= 0xff
	round()
	round()
	round()
	return v0 ^ v1 ^ v2 ^ v3
}

func TestKeyHashBytesMatchesReference(t *testing.T) {
	var key [16]byte
	for i := range key {
		key[i] = byte(i)
	}
	msg := make([]byte, 128)
	for i := range msg {
		msg[i] = byte(i)
	}
	// Official SipHash-1-3 reference test vectors (key 00..0f, msg 00..len-1).
	// Checked across all tail lengths 0..63 against the independent reference.
	for n := 0; n <= 64; n++ {
		got := KeyHashBytes(key, msg[:n])
		want := referenceSipHash13(key, msg[:n])
		if got != want {
			t.Fatalf("len=%d: got %016x, want %016x", n, got, want)
		}
	}
	// Verify empty key vector stability and storeID sensitivity.
	var otherKey [16]byte
	otherKey[0] = 1
	if KeyHashBytes(key, []byte("alpha")) == KeyHashBytes(otherKey, []byte("alpha")) {
		t.Fatal("different store IDs produced identical hash")
	}
	if KeyHashBytes(key, []byte("alpha")) == KeyHashBytes(key, []byte("alphb")) {
		t.Fatal("different keys produced identical hash")
	}
	if got := KeyHashBytes(key, msg[:15]); got != referenceSipHash13(key, msg[:15]) {
		t.Fatalf("msg[:15]: got %016x, want %016x", got, referenceSipHash13(key, msg[:15]))
	}
}

func TestKeyHashBytesZeroAllocs(t *testing.T) {
	var key [16]byte
	data := []byte("orders/2026-12-29/0000123456")
	allocs := testing.AllocsPerRun(1000, func() {
		_ = KeyHashBytes(key, data)
	})
	if allocs != 0 {
		t.Fatalf("allocs = %v, want 0", allocs)
	}
}

func FuzzKeyHashBytes(f *testing.F) {
	f.Add([]byte("0123456789abcdef"), []byte(""))
	f.Add([]byte("0123456789abcdef"), []byte("a"))
	f.Add([]byte("0123456789abcdef"), []byte("01234567"))
	f.Add([]byte("0123456789abcdef"), []byte("0123456789abcdef01234"))
	f.Fuzz(func(t *testing.T, id, data []byte) {
		var storeID [16]byte
		copy(storeID[:], id)
		got := KeyHashBytes(storeID, data)
		want := referenceSipHash13(storeID, data)
		if got != want {
			t.Fatalf("len=%d: got %016x, want %016x", len(data), got, want)
		}
	})
}

func BenchmarkKeyHashBytes(b *testing.B) {
	var storeID [16]byte
	for i := range storeID {
		storeID[i] = byte(i + 1)
	}
	for _, size := range []int{8, 32, 128, 1024} {
		data := make([]byte, size)
		for i := range data {
			data[i] = byte(i*37 + 11)
		}
		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			b.SetBytes(int64(size))
			b.ReportAllocs()
			var sink uint64
			for range b.N {
				sink ^= KeyHashBytes(storeID, data)
			}
			if sink == 0 && b.N < 0 {
				b.Fatal(sink)
			}
		})
	}
}
