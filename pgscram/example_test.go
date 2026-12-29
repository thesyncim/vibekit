package pgscram_test

import (
	"fmt"
	"strings"

	"github.com/thesyncim/vibekit/pgscram"
)

func ExampleNewVerifier() {
	v, err := pgscram.NewVerifier("hunter2")
	if err != nil {
		panic(err)
	}
	encoded, err := v.Encode()
	if err != nil {
		panic(err)
	}
	parsed, err := pgscram.ParseVerifier(encoded)
	if err != nil {
		panic(err)
	}
	fmt.Printf("prefix=%v valid=%v iters=%d\n", strings.HasPrefix(encoded, "SCRAM-SHA-256$4096:"), parsed.Valid(), parsed.Iterations())
	// Output:
	// prefix=true valid=true iters=4096
}
