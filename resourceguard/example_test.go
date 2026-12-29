package resourceguard_test

import (
	"fmt"
	"time"

	"github.com/thesyncim/vibekit/resourceguard"
)

func ExampleNew() {
	g := resourceguard.New(resourceguard.Options{
		MaxMemoryBytes: 1 << 30,
		SampleInterval: time.Second,
	})
	fmt.Println(g.AdmitRead() == nil, g.AdmitWrite() == nil)
	// Output:
	// true true
}
