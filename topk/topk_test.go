package topk

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/thesyncim/vibekit/qutil"
)

func TestOrderSpecAndGreatestTS(t *testing.T) {
	spec := DefaultRecencyOrder()
	if !spec.Outranks(10, true, 1, 5, true, 2) {
		t.Fatal("higher key should outrank in DESC")
	}
	if !spec.Outranks(10, true, 1, 10, true, 2) {
		t.Fatal("lower id should break tie")
	}
	if !spec.Outranks(1, true, 9, 99, false, 0) {
		t.Fatal("valid should outrank NULL in NULLS LAST")
	}
	k, ok := GreatestTS(10, true, 20, true)
	if !ok || k != 20 {
		t.Fatalf("got (%d, %v), want (20, true)", k, ok)
	}
	k, ok = GreatestTS(0, false, 7, true)
	if !ok || k != 7 {
		t.Fatalf("got (%d, %v), want (7, true)", k, ok)
	}
	if _, ok = GreatestTS(0, false, 0, false); ok {
		t.Fatal("expected invalid when both NULL")
	}
}

func TestEpochSeen(t *testing.T) {
	var seen EpochSeen
	seen.Reset(64)
	if !seen.Mark(42) || seen.Mark(42) {
		t.Fatal("Mark should return true only on first insert in epoch")
	}
	seen.Reset(64)
	if !seen.Mark(42) {
		t.Fatal("Mark should succeed after Reset")
	}
}

func TestEpochSeenWraparoundClearsAllStamps(t *testing.T) {
	var seen EpochSeen
	seen.Reset(16)
	if !seen.Mark(15) {
		t.Fatal("expected Mark(15) to return true")
	}
	seen.epoch = math.MaxUint32
	seen.Reset(4)
	if seen.Has(15) {
		t.Fatal("stale stamp beyond n survived epoch wraparound")
	}
	if !seen.Mark(15) {
		t.Fatal("expected Mark(15) to return true after wraparound")
	}
}

func TestTopKHeap(t *testing.T) {
	better := func(a, b int) bool { return a < b }
	var h []int
	for _, v := range []int{9, 1, 7, 3, 5, 2, 8, 4, 6} {
		h, _ = TopKPush(h, 4, v, better)
	}
	out := TopKDrainAppend(nil, h, better)
	want := []int{1, 2, 3, 4}
	if !slices.Equal(out, want) {
		t.Fatalf("got %v, want %v", out, want)
	}
}

func TestTopNFuncAndCancel(t *testing.T) {
	src := make([]int, 200)
	for i := range src {
		src[i] = (i*73 + 19) % 200
	}
	want := slices.Clone(src)
	slices.Sort(want)
	want = want[:10]

	got := TopNFunc(slices.Clone(src), 10, cmp.Compare[int])
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	var cancel qutil.CancelFlag
	cancel.Cancel()
	if _, err := TopNFuncCancelable(slices.Clone(src), 10, &cancel, cmp.Compare[int]); !errors.Is(err, qutil.ErrCanceled) {
		t.Fatalf("expected ErrCanceled, got %v", err)
	}
}

func FuzzTopNFunc(f *testing.F) {
	f.Add([]byte{5, 1, 4, 2, 3}, uint8(3))
	f.Add([]byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}, uint8(4))
	f.Fuzz(func(t *testing.T, data []byte, kRaw uint8) {
		k := int(kRaw)
		want := slices.Clone(data)
		slices.Sort(want)
		if k <= 0 {
			want = want[:0]
		} else if k < len(want) {
			want = want[:k]
		}
		got := TopNFunc(slices.Clone(data), k, cmp.Compare[byte])
		if !slices.Equal(got, want) {
			t.Fatalf("k=%d: got %v, want %v", k, got, want)
		}
	})
}

func ExampleTopNFunc() {
	items := []int{42, 7, 19, 3, 100, 12}
	fmt.Println(TopNFunc(items, 3, cmp.Compare[int]))
	// Output:
	// [3 7 12]
}
