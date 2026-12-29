package keyhash_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/keyhash"
)

func ExampleKeyHashBytes() {
	var storeID [16]byte
	for i := range storeID {
		storeID[i] = byte(i)
	}
	h1 := keyhash.KeyHashBytes(storeID, []byte("user:42"))
	h2 := keyhash.KeyHashBytes(storeID, []byte("user:42"))
	h3 := keyhash.KeyHashBytes(storeID, []byte("user:43"))
	fmt.Println(h1 == h2, h1 != h3)
	// Output:
	// true true
}
