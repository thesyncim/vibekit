package serviceerrors

import (
	"errors"
	"fmt"
	"testing"
)

type wrapErr struct {
	msg  string
	next error
}

func (e *wrapErr) Error() string { return e.msg }
func (e *wrapErr) Unwrap() error { return e.next }

type multiErr struct {
	msg      string
	children []error
}

func (e *multiErr) Error() string   { return e.msg }
func (e *multiErr) Unwrap() []error { return e.children }

type uncmpWrapErr struct {
	tags []string
	next error
}

func (e uncmpWrapErr) Error() string { return "uncmp" }
func (e uncmpWrapErr) Unwrap() error { return e.next }

type uncmpMultiErr struct {
	tags     []string
	children []error
}

func (e uncmpMultiErr) Error() string   { return "uncmp-multi" }
func (e uncmpMultiErr) Unwrap() []error { return e.children }

func makeLinearChain(n int) (head, tail *wrapErr) {
	for i := range n {
		node := &wrapErr{msg: fmt.Sprintf("n%d", i)}
		if head == nil {
			head = node
			tail = node
		} else {
			tail.next = node
			tail = node
		}
	}
	return head, tail
}

func TestErrorTreeAcyclicNilAndLinear(t *testing.T) {
	if !ErrorTreeAcyclic(nil) {
		t.Fatal("nil error must be acyclic")
	}
	if !ErrorTreeAcyclic(errors.New("leaf")) {
		t.Fatal("leaf error must be acyclic")
	}
	if !ErrorTreeAcyclic(&wrapErr{msg: "nil-child", next: nil}) {
		t.Fatal("wrapper returning nil must be acyclic")
	}

	for _, n := range []int{1, 2, 8, 15, 16, 17, 64, 1024} {
		head, _ := makeLinearChain(n)
		if !ErrorTreeAcyclic(head) {
			t.Fatalf("linear chain of length %d reported cyclic", n)
		}
	}

	tooDeep, _ := makeLinearChain(maxErrorTreeNodes + 1)
	if ErrorTreeAcyclic(tooDeep) {
		t.Fatalf("linear chain of length %d must fail closed", maxErrorTreeNodes+1)
	}
}

func TestErrorTreeAcyclicCycles(t *testing.T) {
	// Self-cycle (1 node)
	self := &wrapErr{msg: "self"}
	self.next = self
	if ErrorTreeAcyclic(self) {
		t.Fatal("self-cycle must return false")
	}

	// 2-node cycle
	a := &wrapErr{msg: "a"}
	b := &wrapErr{msg: "b", next: a}
	a.next = b
	if ErrorTreeAcyclic(a) {
		t.Fatal("2-node cycle must return false")
	}

	// 16-node cycle (fast path)
	h16, t16 := makeLinearChain(16)
	t16.next = h16
	if ErrorTreeAcyclic(h16) {
		t.Fatal("16-node cycle must return false")
	}

	// 16-node cycle back to mid node
	h16m, t16m := makeLinearChain(16)
	mid := h16m.next.(*wrapErr).next.(*wrapErr).next
	t16m.next = mid
	if ErrorTreeAcyclic(h16m) {
		t.Fatal("16-node mid cycle must return false")
	}

	// 32-node cycle (DFS fallback)
	h32, t32 := makeLinearChain(32)
	t32.next = h32.next.(*wrapErr).next
	if ErrorTreeAcyclic(h32) {
		t.Fatal("32-node cycle must return false")
	}
}

func TestErrorTreeAcyclicFanOutAndDAG(t *testing.T) {
	leaf := errors.New("shared-leaf")
	shared := &wrapErr{msg: "shared", next: leaf}
	j1 := errors.Join(shared, errors.New("other-1"))
	j2 := errors.Join(shared, errors.New("other-2"))
	root := errors.Join(j1, j2, nil)
	if !ErrorTreeAcyclic(root) {
		t.Fatal("diamond DAG with shared Join subtree must be acyclic")
	}

	// Fan-out cycle via multi-unwrap
	m := &multiErr{msg: "m"}
	child := &wrapErr{msg: "child", next: m}
	m.children = []error{errors.New("ok"), child}
	if ErrorTreeAcyclic(m) {
		t.Fatal("cycle through multi-error must return false")
	}

	// Linear chain leading into a cyclic Join
	lead := &wrapErr{msg: "lead", next: m}
	if ErrorTreeAcyclic(lead) {
		t.Fatal("linear wrapper around cyclic Join must return false")
	}

	// Wide fan-out exceeding maxErrorTreeNodes
	wide := make([]error, maxErrorTreeNodes+1)
	for i := range wide {
		wide[i] = leaf
	}
	if ErrorTreeAcyclic(&multiErr{msg: "wide", children: wide}) {
		t.Fatal("fan-out exceeding maxErrorTreeNodes must fail closed")
	}

	// Growth path beyond hashInitCap (64) while staying within bound
	var chain []error
	for i := range 120 {
		chain = append(chain, &wrapErr{msg: fmt.Sprintf("w%d", i)})
	}
	if !ErrorTreeAcyclic(&multiErr{msg: "big-valid", children: chain}) {
		t.Fatal("120-child acyclic multi-error must return true")
	}
}

func TestErrorTreeAcyclicUncomparableErrors(t *testing.T) {
	u1 := uncmpWrapErr{tags: []string{"a"}}
	u2 := uncmpWrapErr{tags: []string{"b"}, next: u1}
	if !ErrorTreeAcyclic(u2) {
		t.Fatal("acyclic uncomparable linear chain must return true")
	}

	m := uncmpMultiErr{
		tags:     []string{"root"},
		children: []error{u1, u2, u1},
	}
	if !ErrorTreeAcyclic(m) {
		t.Fatal("acyclic uncomparable Join DAG must return true")
	}

	// Pointer to uncomparable struct in a cycle
	p := &wrapErr{msg: "p"}
	p.next = uncmpMultiErr{tags: []string{"loop"}, children: []error{p}}
	if ErrorTreeAcyclic(p) {
		t.Fatal("cycle mixing comparable and uncomparable errors must return false")
	}
}

func TestErrorTreeAcyclicZeroAllocsLinear16(t *testing.T) {
	for _, n := range []int{1, 8, 16} {
		head, _ := makeLinearChain(n)
		allocs := testing.AllocsPerRun(1000, func() {
			if !ErrorTreeAcyclic(head) {
				t.Fatalf("chain %d reported cyclic", n)
			}
		})
		if allocs != 0 {
			t.Fatalf("ErrorTreeAcyclic(linear %d) allocs = %v, want 0", n, allocs)
		}
	}

	// Cycle within 16 nodes is also zero-alloc.
	h, tail := makeLinearChain(16)
	tail.next = h
	allocs := testing.AllocsPerRun(1000, func() {
		if ErrorTreeAcyclic(h) {
			t.Fatal("expected cycle")
		}
	})
	if allocs != 0 {
		t.Fatalf("ErrorTreeAcyclic(cycle 16) allocs = %v, want 0", allocs)
	}
}

func TestErrorTreeAcyclicSingleAndMultiUnwrapOrder(t *testing.T) {
	// Verify both single-unwrap and multi-unwrap nodes match errors.Is/As
	// handling on both the linear fast path and the DFS fallback.
	leaf := errors.New("leaf")
	single := &wrapErr{msg: "single", next: leaf}
	if !ErrorTreeAcyclic(single) {
		t.Fatal("single unwrap chain must be acyclic")
	}
	multi := &multiErr{msg: "multi", children: []error{single, errors.New("other")}}
	if !ErrorTreeAcyclic(multi) {
		t.Fatal("multi unwrap tree must be acyclic")
	}
	cyc := &wrapErr{msg: "cyc"}
	cyc.next = cyc
	if ErrorTreeAcyclic(errors.Join(cyc, errors.New("other"))) {
		t.Fatal("DFS path must detect cycle through single Unwrap()")
	}
}
