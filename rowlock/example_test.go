package rowlock_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/rowlock"
)

func ExampleStrength_ConflictsWith() {
	fmt.Println(rowlock.Share.ConflictsWith(rowlock.Share))
	fmt.Println(rowlock.Share.ConflictsWith(rowlock.Update))
	fmt.Println(rowlock.KeyShare.ConflictsWith(rowlock.NoKeyUpdate))
	fmt.Println(rowlock.KeyShare.ConflictsWith(rowlock.Update))
	// Output:
	// false
	// true
	// false
	// true
}

func ExampleSetAcquired() {
	const keys = 10
	bm := make([]byte, rowlock.BitmapBytes(keys))
	rowlock.SetAcquired(bm, 0)
	rowlock.SetAcquired(bm, 9)
	fmt.Println(len(bm), rowlock.Acquired(bm, keys, 0), rowlock.Acquired(bm, keys, 5), rowlock.Acquired(bm, keys, 9))
	// Output:
	// 2 true false true
}
