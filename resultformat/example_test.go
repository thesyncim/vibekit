package resultformat_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/resultformat"
)

func Example() {
	fmt.Println(
		resultformat.Mutation,
		resultformat.Transaction,
		resultformat.RouteGate,
		resultformat.RequestLedger,
		resultformat.ExecutionPin,
	)
	// Output:
	// 1 2 3 4 5
}
