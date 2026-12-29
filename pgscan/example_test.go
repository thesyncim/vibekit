package pgscan_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/pgscan"
)

func ExampleRewriteNumberedParameters() {
	sql, order, highest, err := pgscan.RewriteNumberedParameters(
		"SELECT $2, $1, '$99'",
		nil,
	)
	if err != nil {
		panic(err)
	}
	fmt.Printf("sql=%q order=%v highest=%d\n", sql, order, highest)
	// Output:
	// sql="SELECT ? , ? , '$99'" order=[2 1] highest=2
}
