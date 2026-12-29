package swissagg

import (
	"fmt"
	"testing"

	"github.com/thesyncim/vibekit/hyperexec"
)

func TestSwissInt64Agg(t *testing.T) {
	agg := NewSwissInt64Agg(16, true)
	agg.AddInt64(1, 10)
	agg.AddInt64(1, -5)
	agg.AddInt64(2, 7)
	agg.AddInt64Key(3)
	if agg.Len() != 3 {
		t.Fatalf("got len %d, want 3", agg.Len())
	}
	if agg.BytesUsed() <= 0 {
		t.Fatal("expected positive BytesUsed")
	}

	// High-cardinality batch dispatches through hyperexec.
	const n = 40_000
	keys := make([]int64, n)
	vals := make([]int64, n)
	want := make(map[int64]int64)
	for i := range n {
		k := int64(i % 503)
		v := int64(i % 7)
		keys[i], vals[i] = k, v
		want[k] += v
	}
	agg.Reset()
	agg.AddInt64Batch(keys, vals, nil)
	if agg.Len() != len(want) {
		t.Fatalf("got len %d, want %d", agg.Len(), len(want))
	}

	agg.Reset()
	groups, err := agg.AddInt64BatchHyper(keys, vals, hyperexec.HyperConfig{Workers: 1})
	if err != nil {
		t.Fatalf("AddInt64BatchHyper failed: %v", err)
	}
	if len(groups) != len(want) {
		t.Fatalf("got %d groups, want %d", len(groups), len(want))
	}
	for _, g := range groups {
		if g.Sum != want[g.Key] {
			t.Fatalf("key %d: got %d, want %d", g.Key, g.Sum, want[g.Key])
		}
	}
}

func FuzzSwissInt64Agg(f *testing.F) {
	f.Add([]byte{1, 2, 1, 3, 2, 2, 4})
	f.Fuzz(func(t *testing.T, keys []byte) {
		agg := NewSwissInt64Agg(len(keys), true)
		want := make(map[int64]int64)
		for i, k := range keys {
			v := int64(i)
			agg.AddInt64(int64(k), v)
			want[int64(k)] += v
		}
		if agg.Len() != len(want) {
			t.Fatalf("got len %d, want %d", agg.Len(), len(want))
		}
	})
}

func ExampleNewSwissInt64Agg() {
	agg := NewSwissInt64Agg(8, true)
	agg.AddInt64(1, 10)
	agg.AddInt64(1, 20)
	agg.AddInt64(2, 5)
	fmt.Println(agg.Len())
	// Output:
	// 2
}
