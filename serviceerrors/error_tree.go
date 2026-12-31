package serviceerrors

import (
	"runtime"
	"unsafe"
)

const maxErrorTreeNodes = 1024

type errorHeader struct {
	typ  uintptr
	data uintptr
}

func errorNodeID(e error) errorHeader {
	return *(*errorHeader)(unsafe.Pointer(&e))
}

func mix64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x ^= x >> 31
	return x
}

// ErrorTreeAcyclic validates the Unwrap graph of root before callers invoke
// the standard errors.Is/errors.As walkers or retain root inside a wrapper
// error. Those walkers deliberately trust error implementations and do not
// detect cycles.
//
// The fast path walks linear single-unwrap chains up to 16 nodes with zero
// heap allocations. Multi-error fan-out (errors.Join / Unwrap() []error) and
// deeper chains fall back to an iterative three-color DFS that distinguishes
// real cycles from shared acyclic subtrees. Comparing the two-word interface
// header identifies nodes without reflect and never panics on uncomparable
// error types. Graphs visiting more than 1024 nodes fail closed and return
// false.
func ErrorTreeAcyclic(root error) bool {
	if root == nil {
		return true
	}
	defer runtime.KeepAlive(root)
	// Fast path: walk linear single-unwrap chains up to 16 nodes with zero
	// heap allocations. Fall back to the full DFS on any errors.Join fan-out
	// or deeper chain. Comparing the 2-word interface header identifies cycles
	// without reflect and never panics on uncomparable error types.
	const inlineCap = 16
	var seen [inlineCap]errorHeader
	seenN := 0
	cur := root
	linear := true
	for cur != nil {
		id := errorNodeID(cur)
		for i := 0; i < seenN; i++ {
			if seen[i] == id {
				return false
			}
		}
		if seenN >= inlineCap {
			linear = false
			break
		}
		seen[seenN] = id
		seenN++
		if u, ok := cur.(interface{ Unwrap() error }); ok {
			next := u.Unwrap()
			if next == nil {
				return true
			}
			cur = next
			continue
		}
		if _, isMulti := cur.(interface{ Unwrap() []error }); isMulti {
			linear = false
			break
		}
		return true
	}
	if linear {
		return true
	}

	type frame struct {
		err  error
		exit bool
	}
	type errorStateEntry struct {
		id errorHeader
		st uint8
	}
	const hashInitCap = inlineCap * 4
	var stackBuf [inlineCap]frame
	stack := append(stackBuf[:0], frame{err: root})
	// State 1 is on the active DFS path; state 2 is fully visited. Keeping the
	// two states distinguishes a real cycle from a shared errors.Join subtree.
	var inlineState [inlineCap]errorStateEntry
	inlineN := 0
	var state []errorStateEntry
	stateUsed := 0
	probe := func(table []errorStateEntry, id errorHeader) int {
		mask := len(table) - 1
		idx := int(mix64(uint64(id.typ)^mix64(uint64(id.data)))) & mask
		for table[idx].st != 0 && table[idx].id != id {
			idx = (idx + 1) & mask
		}
		return idx
	}
	putSlot := func(table []errorStateEntry, id errorHeader, st uint8) bool {
		idx := probe(table, id)
		isNew := table[idx].st == 0
		table[idx] = errorStateEntry{id: id, st: st}
		return isNew
	}
	getState := func(id errorHeader) uint8 {
		if state != nil {
			return state[probe(state, id)].st
		}
		for i := range inlineN {
			if inlineState[i].id == id {
				return inlineState[i].st
			}
		}
		return 0
	}
	setState := func(id errorHeader, st uint8) {
		if state == nil {
			for i := range inlineN {
				if inlineState[i].id == id {
					inlineState[i].st = st
					return
				}
			}
			if inlineN < inlineCap {
				inlineState[inlineN] = errorStateEntry{id: id, st: st}
				inlineN++
				return
			}
			state = make([]errorStateEntry, hashInitCap)
			for i := range inlineN {
				if putSlot(state, inlineState[i].id, inlineState[i].st) {
					stateUsed++
				}
			}
		} else if (stateUsed+1)*4 >= len(state)*3 {
			grown := make([]errorStateEntry, len(state)*2)
			for _, e := range state {
				if e.st != 0 {
					putSlot(grown, e.id, e.st)
				}
			}
			state = grown
		}
		if putSlot(state, id, st) {
			stateUsed++
		}
	}
	visited := 0
	for len(stack) != 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		if current.err == nil {
			continue
		}

		id := errorNodeID(current.err)
		if current.exit {
			setState(id, 2)
			continue
		}
		switch getState(id) {
		case 1:
			return false
		case 2:
			continue
		}
		setState(id, 1)
		visited++
		if visited > maxErrorTreeNodes {
			return false
		}
		stack = append(stack, frame{err: current.err, exit: true})

		switch unwrapped := current.err.(type) {
		case interface{ Unwrap() error }:
			if next := unwrapped.Unwrap(); next != nil {
				if len(stack) >= maxErrorTreeNodes {
					return false
				}
				stack = append(stack, frame{err: next})
			}
		case interface{ Unwrap() []error }:
			children := unwrapped.Unwrap()
			if len(children) > maxErrorTreeNodes-visited ||
				len(stack) > maxErrorTreeNodes-len(children) {
				return false
			}
			for i := len(children) - 1; i >= 0; i-- {
				stack = append(stack, frame{err: children[i]})
			}
		}
	}
	return true
}
