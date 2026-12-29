package nodemem_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/nodemem"
)

func ExamplePlanFor() {
	plan := nodemem.PlanFor(1 << 30) // 1 GiB node bound
	ledger := nodemem.NewLedger(plan)

	var res nodemem.Reservation
	res.Begin(ledger)
	defer res.Release()

	var mark int64
	if err := res.RaiseOwned(&mark, nodemem.Quantum); err != nil {
		panic(err)
	}
	fmt.Println(plan.Finite(), res.Bytes() >= nodemem.Quantum, ledger.Query.Used() == res.Bytes())
	// Output:
	// true true true
}
