package freeext_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/freeext"
)

func ExampleFreeExtentIndex() {
	extents := []freeext.FreeExtent{
		{Offset: 16384, Length: 4096, RetiredGeneration: 1},
		{Offset: 24576, Length: 16384, RetiredGeneration: 2},
	}
	storage := make([]uint64, freeext.FreeExtentIndexCapacity(len(extents)))
	var idx freeext.FreeExtentIndex
	idx.Rebuild(extents, storage)
	pos, ok := idx.FirstFit(extents, 8192)
	fmt.Printf("ok=%v fitIndex=%d offset=%d\n", ok, pos, extents[pos].Offset)
	// Output:
	// ok=true fitIndex=1 offset=24576
}
