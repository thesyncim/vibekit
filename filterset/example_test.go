package filterset_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/filterset"
)

func ExampleFilterSet() {
	a := filterset.New(16)
	a.Set(1)
	a.Set(3)
	a.Set(5)

	b := filterset.New(16)
	b.Set(3)
	b.Set(4)

	dst := filterset.New(16)
	filterset.AndInto(dst, a, b)
	fmt.Println(dst.Popcount(), dst.Has(3), dst.Has(5))
	// Output:
	// 1 true false
}
