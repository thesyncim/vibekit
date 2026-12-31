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

func TestSwissInt64AggFlushHyperClearsValCounts(t *testing.T) {
	agg := NewSwissInt64Agg(32, true)
	// Lazily allocate valCounts via a nullable batch where values are NULL.
	agg.AddInt64BatchNullable([]int64{1, 2}, []int64{10, 20}, nil, []uint64{0b11}, nil)
	if len(agg.valCounts) != agg.cap {
		t.Fatalf("expected valCounts allocated with len %d, got %d", agg.cap, len(agg.valCounts))
	}

	// Run hyper mode reusing the same slab capacity so flushHyper takes the else branch.
	if _, err := agg.AddInt64BatchHyper([]int64{1, 2, 3}, []int64{10, 20, 30}, hyperexec.HyperConfig{Workers: 1}); err != nil {
		t.Fatalf("AddInt64BatchHyper failed: %v", err)
	}

	got, ok := agg.LookupInt64(1)
	if !ok {
		t.Fatal("missing key 1 after flushHyper")
	}
	if got.Count != 1 || got.ValCount != 1 || got.Sum != 10 || got.Min != 10 || got.Max != 10 {
		t.Fatalf("LookupInt64(1) = %+v, want {Count:1 ValCount:1 Sum:10 Min:10 Max:10}", got)
	}

	agg.AddInt64(1, 5)
	got, ok = agg.LookupInt64(1)
	if !ok || got.Count != 2 || got.ValCount != 2 || got.Sum != 15 || got.Min != 5 || got.Max != 10 {
		t.Fatalf("after AddInt64(1, 5): %+v, want {Count:2 ValCount:2 Sum:15 Min:5 Max:10}", got)
	}

	var seen int
	agg.ForEachInt64(func(k int64, a SwissAgg) {
		seen++
		if a.ValCount != a.Count {
			t.Fatalf("key %d: ValCount=%d != Count=%d", k, a.ValCount, a.Count)
		}
	})
	if seen != 3 {
		t.Fatalf("ForEachInt64 visited %d groups, want 3", seen)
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
