package bytemap_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/bytemap"
)

func ExampleTable() {
	tbl := bytemap.NewTable[int](8)
	defer tbl.Close()
	tbl.Put([]byte("alpha"), 1)
	tbl.PutString("beta", 2)
	v, ok := tbl.Get([]byte("alpha"))
	fmt.Println(tbl.Len(), v, ok)
	// Output:
	// 2 1 true
}

func ExampleBytesTable() {
	bt := bytemap.NewBytesTable(8)
	defer bt.Close()
	bt.Put([]byte("k"), []byte("value"))
	v, ok := bt.GetString("k")
	fmt.Println(string(v), ok)
	// Output:
	// value true
}

func ExampleOrderedSlab() {
	slab := bytemap.NewOrderedSlab(4, 16)
	defer slab.Close()
	slab.Append([]byte("one"))
	slab.Append([]byte("two"))
	fmt.Println(slab.Len(), string(slab.Get(0)), string(slab.Get(1)))
	// Output:
	// 2 one two
}
