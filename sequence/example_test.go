package sequence_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/sequence"
)

func ExampleCreate() {
	state, err := sequence.Create(sequence.Options{
		HasStart: true,
		Start:    10,
		HasCache: true,
		Cache:    4,
	}, "BIGINT")
	if err != nil {
		panic(err)
	}
	q := sequence.New("orders_id_seq", state, nil)
	v1, err := q.Next()
	if err != nil {
		panic(err)
	}
	v2, err := q.Next()
	if err != nil {
		panic(err)
	}
	fmt.Println(v1, v2)
	// Output:
	// 10 11
}
