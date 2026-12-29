package vecbatch

import (
	"fmt"
	"testing"
)

func TestVecBatchOps(t *testing.T) {
	var a, b, out VecInt64Col
	const n = 130
	var wantSum int64
	for i := range n {
		if !a.Append(int64(i+1)) || !b.Append(int64(i)) {
			t.Fatal("Append failed")
		}
		wantSum += int64(i + 1)
	}
	out.Add(&a, &b)
	if out.Len != n || out.Vals[10] != 21 {
		t.Fatalf("unexpected Add result: Len=%d Vals[10]=%d", out.Len, out.Vals[10])
	}
	sum, cnt := a.Sum(nil)
	if cnt != n || sum != wantSum {
		t.Fatalf("got sum=(%d,%d), want (%d,%d)", sum, cnt, wantSum, n)
	}

	var sel VecSelection
	a.Filter(VecCmpGT, 100, &sel)
	if sel.PopCount() != 30 {
		t.Fatalf("got %d rows > 100, want 30", sel.PopCount())
	}

	var fa, fb, fo VecFloat64Col
	for i := range 64 {
		fa.Append(float64(i))
		fb.Append(2.0)
	}
	fo.Mul(&fa, &fb)
	if fo.Vals[10] != 20.0 {
		t.Fatalf("got %v, want 20.0", fo.Vals[10])
	}

	col := []int64{1, 5, 10, 5, 20}
	selIn := []uint16{0, 1, 2, 3, 4}
	selOut := make([]uint16, len(selIn))
	hits := FilterCmpI64Sel(VecCmpEQ, col, nil, 0, 5, selIn, selOut)
	if hits != 2 || selOut[0] != 1 || selOut[1] != 3 {
		t.Fatalf("unexpected FilterCmpI64Sel: hits=%d out=%v", hits, selOut[:hits])
	}
	dict := []uint32{2, 1, 2, 3, 2}
	hits = FilterDictEqU32Sel(dict, nil, 0, 2, selIn, selOut)
	if hits != 3 {
		t.Fatalf("unexpected FilterDictEqU32Sel: hits=%d", hits)
	}
}

func FuzzVecBatchFilterSum(f *testing.F) {
	f.Add(uint16(128), int64(50))
	f.Fuzz(func(t *testing.T, nRaw uint16, thresh int64) {
		n := int(nRaw % VecBatchSize)
		var col VecInt64Col
		var wantSum int64
		wantGT := 0
		for i := range n {
			v := int64(i * 3)
			col.Append(v)
			wantSum += v
			if v > thresh {
				wantGT++
			}
		}
		gotSum, cnt := col.Sum(nil)
		if cnt != n || gotSum != wantSum {
			t.Fatalf("sum mismatch: got (%d,%d) want (%d,%d)", gotSum, cnt, wantSum, n)
		}
		var sel VecSelection
		col.Filter(VecCmpGT, thresh, &sel)
		if sel.PopCount() != wantGT {
			t.Fatalf("filter mismatch: got %d want %d", sel.PopCount(), wantGT)
		}
	})
}

func ExampleVecInt64Col_Sum() {
	var col VecInt64Col
	for _, v := range []int64{1, 2, 3, 4} {
		col.Append(v)
	}
	sum, count := col.Sum(nil)
	fmt.Println(sum, count)
	// Output:
	// 10 4
}
