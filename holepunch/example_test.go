package holepunch_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/holepunch"
)

func ExampleAppendOffsetWindow() {
	extents := []holepunch.Extent{
		{Offset: 4096, Length: 4096, RetiredGeneration: 1},
		{Offset: 8192, Length: 4096, RetiredGeneration: 2},
		{Offset: 16384, Length: 4096, RetiredGeneration: 3},
	}
	dst := make([]holepunch.Extent, 0, 4)
	window, next := holepunch.AppendOffsetWindow(dst, extents, 8192, 2)
	fmt.Println(len(window), window[0].Offset, next == holepunch.OffsetSweepDone)
	// Output:
	// 2 8192 true
}
