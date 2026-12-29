package reactor_test

import (
	"fmt"

	"github.com/thesyncim/vibekit/reactor"
)

func ExampleRing() {
	var r reactor.Ring
	r.Write([]byte("hello "))
	r.Write([]byte("world"))
	first, second := r.PeekPair()
	fmt.Printf("len=%d data=%q%q\n", r.Len(), string(first), string(second))
	// Output:
	// len=11 data="hello world"""
}
