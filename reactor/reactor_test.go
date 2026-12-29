package reactor

import (
	"bytes"
	"testing"
)

func TestRingWrapAndDrain(t *testing.T) {
	var r Ring
	a := bytes.Repeat([]byte("a"), 3000)
	b := bytes.Repeat([]byte("b"), 2000)
	r.Write(a)
	head := make([]byte, 2500)
	if n := r.Read(head); n != 2500 || !bytes.Equal(head, a[:2500]) {
		t.Fatalf("read head: n=%d", n)
	}
	// Writing b wraps across the 4096-byte ring boundary.
	r.Write(b)
	if r.Len() != 2500 {
		t.Fatalf("Len = %d, want 2500", r.Len())
	}
	first, second := r.PeekPair()
	if !bytes.Equal(append(append([]byte(nil), first...), second...), append(a[2500:], b...)) {
		t.Fatal("PeekPair content mismatch across wrap")
	}
	drained := r.DrainInto(nil)
	if !bytes.Equal(drained, append(a[2500:], b...)) || !r.IsEmpty() {
		t.Fatal("DrainInto mismatch")
	}

	// Oversized ring releases backing slice on reset.
	r.Write(make([]byte, 16<<10))
	r.Reset()
	if r.Cap() != 0 {
		t.Fatalf("expected oversized ring to drop backing buffer, cap=%d", r.Cap())
	}
}
