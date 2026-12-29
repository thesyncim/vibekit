package joinbloom

import (
	"fmt"
	"testing"
)

func TestFilterRoundTrip(t *testing.T) {
	var f Filter
	f.Reset(256)
	if !f.Active() {
		t.Fatal("expected active filter")
	}
	hashes := make([]uint64, 256)
	for i := range hashes {
		hashes[i] = HashKey(fmt.Sprintf("inner-%d", i))
	}
	f.InsertBatch(hashes)
	if f.Inserted() != uint64(len(hashes)) {
		t.Fatalf("got inserted=%d, want %d", f.Inserted(), len(hashes))
	}
	var tallies ProbeTallies
	for _, h := range hashes {
		if !f.Admits(h, &tallies) {
			t.Fatalf("false negative for hash %x", h)
		}
	}
	admitted := make([]bool, len(hashes))
	if hits := f.AdmitsBatch(hashes, admitted, &tallies); hits != len(hashes) {
		t.Fatalf("AdmitsBatch hits=%d, want %d", hits, len(hashes))
	}
	dst := make([]uint32, len(hashes))
	sel := f.SelectAdmitted(hashes, dst, &tallies)
	if len(sel) != len(hashes) {
		t.Fatalf("SelectAdmitted len=%d, want %d", len(sel), len(hashes))
	}
	f.Disable()
	if f.Active() || f.Inserted() != 0 {
		t.Fatal("Disable should clear active and inserted")
	}
}

func FuzzJoinBloomNoFalseNegatives(f *testing.F) {
	f.Add("alpha", "beta", "gamma")
	f.Fuzz(func(t *testing.T, a, b, c string) {
		var bf Filter
		bf.Reset(3)
		hs := []uint64{HashKey(a), HashKey(b), HashKey(c)}
		bf.InsertBatch(hs)
		var tallies ProbeTallies
		for _, h := range hs {
			if !bf.Admits(h, &tallies) {
				t.Fatalf("false negative for %x", h)
			}
		}
	})
}

func ExampleFilter() {
	var f Filter
	f.Reset(16)
	h := HashKey("order-42")
	f.Insert(h)
	var tallies ProbeTallies
	fmt.Println(f.Admits(h, &tallies), tallies.Tested, tallies.Admitted)
	// Output:
	// true 1 1
}
