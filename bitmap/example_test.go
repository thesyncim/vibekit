package bitmap_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/bitmap"
)

func ExampleBuild() {
	bm := bitmap.Build([]uint32{5, 1, 5, 100})
	fmt.Println(bm.Card, bm.Contains(1), bm.Contains(2), bm.Contains(100))
	// Output:
	// 3 true false true
}

func ExampleAndInto() {
	a := bitmap.Build([]uint32{1, 2, 3, 4})
	b := bitmap.Build([]uint32{2, 4, 6})
	var dst bitmap.Bitmap
	var sc bitmap.Scratch
	bitmap.AndInto(&dst, []*bitmap.Bitmap{a, b}, &sc)
	fmt.Println(dst.Card, dst.Contains(2), dst.Contains(3), dst.Contains(4))
	// Output:
	// 2 true false true
}
