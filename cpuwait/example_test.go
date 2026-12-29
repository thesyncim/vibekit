package cpuwait_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/cpuwait"
)

func ExampleBackoff() {
	var b cpuwait.Backoff
	for range 3 {
		b.Spin()
	}
	b.Reset()
	fmt.Println("ok")
	// Output:
	// ok
}
