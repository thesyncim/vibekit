package coremesh_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/coremesh"
)

func ExampleSPSC() {
	q := coremesh.NewSPSC[int](4)
	q.TryPush(10)
	q.TryPush(20)
	v, ok := q.TryPop()
	fmt.Println(v, ok, q.Len())
	// Output:
	// 10 true 1
}

func ExampleMPSC() {
	q := coremesh.NewMPSC[string](4)
	q.TryPush("a")
	q.TryPush("b")
	var items []string
	n := q.Drain(0, func(s string) {
		items = append(items, s)
	})
	fmt.Println(n, items, q.Empty())
	// Output:
	// 2 [a b] true
}

func ExampleMesh() {
	m := coremesh.NewMesh[int](2, 4, nil)
	m.Send(0, 1, 42)
	fmt.Println("pending:", m.Pending(1))
	m.Drain(1, func(from int, msg int) {
		fmt.Printf("from=%d msg=%d\n", from, msg)
	})
	fmt.Println("pending:", m.Pending(1))
	// Output:
	// pending: 1
	// from=0 msg=42
	// pending: 0
}
