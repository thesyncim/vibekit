package hyperexec

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
)

func TestCooperativeYieldAndContinuationQueue(t *testing.T) {
	var pending atomic.Uint32
	y := CooperativeYield{Pending: &pending}
	if y.Check() || y.Count() != 0 {
		t.Fatal("should not yield when pending is 0")
	}
	pending.Store(1)
	if !y.Check() || y.Count() != 1 {
		t.Fatal("expected yield when pending is 1")
	}

	var q ContinuationQueue
	steps := 0
	n := 0
	q.Enqueue(func() bool {
		steps++
		n++
		return n >= 2
	})
	q.Enqueue(func() bool {
		steps++
		return true
	})
	gotSteps := q.RunBudget(nil, 10)
	if gotSteps != 3 || steps != 3 || !q.Empty() {
		t.Fatalf("got steps=%d/%d empty=%v, want 3/3 true", gotSteps, steps, q.Empty())
	}
}

func TestHyperExecAgg(t *testing.T) {
	for _, n := range []int{0, 17, 1024, 40_000} {
		keys := make([]int64, n)
		vals := make([]int64, n)
		wantSum := make(map[int64]int64)
		wantCnt := make(map[int64]uint64)
		for i := range n {
			k := int64(i % 257)
			v := int64(i%13) - 6
			keys[i], vals[i] = k, v
			wantSum[k] += v
			wantCnt[k]++
		}
		var arena HyperAggArena
		for _, workers := range []int{1, 2} {
			groups, err := HyperExecAgg(&arena, keys, vals, HyperConfig{Workers: workers})
			if err != nil {
				t.Fatalf("n=%d w=%d err=%v", n, workers, err)
			}
			if len(groups) != len(wantCnt) {
				t.Fatalf("n=%d w=%d groups=%d want=%d", n, workers, len(groups), len(wantCnt))
			}
			for _, g := range groups {
				if g.Sum != wantSum[g.Key] || g.Count != wantCnt[g.Key] {
					t.Fatalf("n=%d w=%d key=%d got (%d,%d) want (%d,%d)",
						n, workers, g.Key, g.Sum, g.Count, wantSum[g.Key], wantCnt[g.Key])
				}
			}
		}
	}
	var arena HyperAggArena
	if _, err := HyperExecAgg(&arena, []int64{1}, []int64{1, 2}, HyperConfig{}); !errors.Is(err, ErrHyperInputMismatch) {
		t.Fatalf("expected ErrHyperInputMismatch, got %v", err)
	}
}

func TestHyperExecJoin(t *testing.T) {
	const nb, np = 500, 1200
	build := make([]int64, nb)
	probe := make([]int64, np)
	want := make(map[int64]int)
	for i := range nb {
		build[i] = int64(i % 100)
		want[build[i]]++
	}
	wantTotal := 0
	for i := range np {
		probe[i] = int64(i % 150)
		wantTotal += want[probe[i]]
	}
	var arena HyperJoinArena
	res, err := HyperExecJoin(&arena, build, nil, probe, nil, HyperConfig{Workers: 2})
	if err != nil {
		t.Fatalf("HyperExecJoin failed: %v", err)
	}
	if len(res.Left) != wantTotal || len(res.Right) != wantTotal {
		t.Fatalf("got (%d,%d) matches, want %d", len(res.Left), len(res.Right), wantTotal)
	}
	for i := range res.Left {
		if build[res.Left[i]] != probe[res.Right[i]] {
			t.Fatalf("bad match (%d,%d)", res.Left[i], res.Right[i])
		}
	}
}

func FuzzHyperExecAgg(f *testing.F) {
	f.Add(uint16(128), uint8(7))
	f.Add(uint16(4096), uint8(31))
	f.Fuzz(func(t *testing.T, nRaw uint16, modRaw uint8) {
		n := int(nRaw % 4096)
		mod := int(modRaw%31) + 1
		keys := make([]int64, n)
		vals := make([]int64, n)
		want := make(map[int64]int64, mod)
		for i := range n {
			keys[i] = int64(i % mod)
			vals[i] = int64(i)
			want[keys[i]] += vals[i]
		}
		var arena HyperAggArena
		groups, err := HyperExecAgg(&arena, keys, vals, HyperConfig{Workers: 1})
		if err != nil {
			t.Fatalf("HyperExecAgg failed: %v", err)
		}
		if len(groups) != len(want) {
			t.Fatalf("got %d groups, want %d", len(groups), len(want))
		}
		for _, g := range groups {
			if g.Sum != want[g.Key] {
				t.Fatalf("key %d: got sum %d, want %d", g.Key, g.Sum, want[g.Key])
			}
		}
	})
}

func ExampleHyperExecAgg() {
	var arena HyperAggArena
	groups, _ := HyperExecAgg(&arena, []int64{1, 2, 1}, []int64{10, 5, 20}, HyperConfig{Workers: 1})
	var sum int64
	for _, g := range groups {
		sum += g.Sum
	}
	fmt.Println(len(groups), sum)
	// Output:
	// 2 35
}
