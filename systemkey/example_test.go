package systemkey_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/systemkey"
)

func ExampleForOwner() {
	block, ok := systemkey.ForOwner(systemkey.OwnerTransaction)
	fmt.Printf("%v 0x%x..0x%x %v\n", ok, block.First, block.Last, block.Contains(0x15))
	// Output:
	// true 0x10..0x1f true
}
