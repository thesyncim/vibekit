package delta_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/delta"
)

func ExampleMVCCBitset() {
	base := []uint64{10, 20, 30, 40}
	m := delta.NewMVCCBitset(len(base))
	_ = m.Update(1, 5, 25, base)
	oldVal, oldVis := m.Read(1, 4, base)
	newVal, newVis := m.Read(1, 5, base)
	sumOld, cntOld := m.ScanSum(4, base)
	sumNew, cntNew := m.ScanSum(5, base)
	fmt.Println(oldVal, oldVis, newVal, newVis)
	fmt.Println(sumOld, cntOld, sumNew, cntNew)
	// Output:
	// 20 true 25 true
	// 100 4 105 4
}
