package flatmap_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/flatmap"
)

func ExampleTable() {
	tbl := flatmap.NewTable[uint64, string](4)
	tbl.Put(10, "ten")
	tbl.Put(20, "twenty")
	v, ok := tbl.Get(10)
	fmt.Println(tbl.Len(), v, ok)
	tbl.Delete(10)
	fmt.Println(tbl.Len(), tbl.Has(10))
	// Output:
	// 2 ten true
	// 1 false
}

func ExampleSet() {
	s := flatmap.NewSet[uint32](4)
	fmt.Println(s.Add(7), s.Add(7), s.Has(7), s.Len())
	s.Delete(7)
	fmt.Println(s.Has(7), s.Len())
	// Output:
	// true false true 1
	// false 0
}

func ExampleSmallSet() {
	var s flatmap.SmallSet[int64]
	s.Add(1)
	s.Add(2)
	fmt.Println(s.Has(1), s.Has(3), s.Len())
	// Output:
	// true false 2
}
