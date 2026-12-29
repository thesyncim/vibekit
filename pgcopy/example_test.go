package pgcopy_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/pgcopy"
)

func ExampleColumnarStage() {
	specs := []pgcopy.ColumnSpec{pgcopy.SpecInt(64), pgcopy.SpecText()}
	stage, err := pgcopy.NewColumnarStage(specs, pgcopy.StageOptions{Format: pgcopy.FormatCSV, Header: true})
	if err != nil {
		panic(err)
	}
	input := []byte("id,name\n1,alice\n2,bob\n")
	var rows int
	cb := func(cols []pgcopy.ColumnSlab, n int) error {
		rows += n
		fmt.Printf("first=%d:%s\n", cols[0].Ints[0], string(cols[1].BytesAt(0)))
		return nil
	}
	if err := stage.Feed(input, cb); err != nil {
		panic(err)
	}
	if err := stage.Finish(cb); err != nil {
		panic(err)
	}
	fmt.Printf("totalRows=%d\n", rows)
	// Output:
	// first=1:alice
	// totalRows=2
}
