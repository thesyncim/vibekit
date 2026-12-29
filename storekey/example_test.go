package storekey_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/storekey"
)

func ExampleInsert() {
	key := []byte("alpha")
	root := storekey.Insert(nil, 0x1234, key, storekey.Location{Chunk: 3, Slot: 7})
	loc, ok := storekey.Lookup(root, 0x1234, key)
	fmt.Println(ok, loc.Chunk, loc.Slot)
	// Output:
	// true 3 7
}
