package histcheck_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/histcheck"
)

func ExampleCheckHistory() {
	h := &histcheck.History{
		Ops: []histcheck.Op{
			{
				ID:       1,
				Session:  "s1",
				Kind:     histcheck.KindWrite,
				Invoke:   10,
				Complete: 20,
				Outcome:  histcheck.OK,
				Writes:   []histcheck.Mutation{{Key: "k", Value: "v1"}},
			},
			{
				ID:       2,
				Session:  "s1",
				Kind:     histcheck.KindLeaderRead,
				Invoke:   25,
				Complete: 30,
				Outcome:  histcheck.OK,
				Reads:    []histcheck.Observation{{Key: "k", Value: "v1"}},
			},
		},
	}
	res, err := histcheck.CheckHistory(h, histcheck.Options{})
	fmt.Println(err, len(res.Violations))
	// Output:
	// <nil> 0
}
