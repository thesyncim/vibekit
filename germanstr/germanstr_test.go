package germanstr

import (
	"bytes"
	"fmt"
	"testing"
)

func TestGermanStringAndTextIndex(t *testing.T) {
	var arena []byte
	samples := []string{"", "a", "abcd", "hello world!", "longer than twelve bytes string", "another long string with needle inside!"}
	gs := make([]GermanString, len(samples))
	for i, s := range samples {
		g, ok := Make([]byte(s), &arena, 1)
		if !ok {
			t.Fatalf("Make failed for %q", s)
		}
		gs[i] = g
		if g.Len() != len(s) {
			t.Fatalf("len mismatch for %q: %d", s, g.Len())
		}
		if !g.EqualBytes([]byte(s), arena) {
			t.Fatalf("EqualBytes failed for %q", s)
		}
		if g.CompareBytes([]byte(s), arena) != 0 {
			t.Fatalf("CompareBytes failed for %q", s)
		}
		if !g.EqualSameArena(g, arena) || g.CompareSameArena(g, arena) != 0 {
			t.Fatalf("self equality/compare failed for %q", s)
		}
		if !g.ContainsBytes([]byte(s), arena) {
			t.Fatalf("ContainsBytes self failed for %q", s)
		}
	}
	for i := range samples {
		for j := range samples {
			want := bytes.Compare([]byte(samples[i]), []byte(samples[j]))
			if got := gs[i].Compare(gs[j], arena, arena); got != want {
				t.Fatalf("Compare(%q,%q)=%d want %d", samples[i], samples[j], got, want)
			}
		}
	}

	hay := bytes.Repeat([]byte("abcdefghij"), 20)
	needle := []byte("fghijabcde")
	copy(hay[135:], []byte("ZZZ"))
	if got, want := TextIndex(hay, needle), bytes.Index(hay, needle); got != want {
		t.Fatalf("TextIndex=%d want %d", got, want)
	}
	missing := []byte("xyz12345")
	if got := TextIndex(hay, missing); got != -1 {
		t.Fatalf("expected -1, got %d", got)
	}
	if !BytesEqual4([]byte("abcd"), []byte("abcd")) || !BytesHasPrefix4([]byte("abcdef"), []byte("abcd")) || !BytesHasSuffix4([]byte("abcdef"), []byte("cdef")) {
		t.Fatal("4-byte helpers failed")
	}
}

func FuzzGermanStringCompareAndIndex(f *testing.F) {
	f.Add("hello", "world")
	f.Add(string(bytes.Repeat([]byte("ab"), 64)), "baba")
	f.Fuzz(func(t *testing.T, a, b string) {
		var arena []byte
		ga, okA := Make([]byte(a), &arena, 1)
		gb, okB := Make([]byte(b), &arena, 1)
		if !okA || !okB {
			return
		}
		if got, want := ga.Compare(gb, arena, arena), bytes.Compare([]byte(a), []byte(b)); got != want {
			t.Fatalf("Compare mismatch: got %d want %d", got, want)
		}
		if got, want := TextIndex([]byte(a), []byte(b)), bytes.Index([]byte(a), []byte(b)); got != want {
			t.Fatalf("TextIndex mismatch: got %d want %d", got, want)
		}
	})
}

func ExampleTextIndex() {
	hay := append(bytes.Repeat([]byte("."), 80), []byte("vibekit")...)
	fmt.Println(TextIndex(hay, []byte("vibekit")))
	// Output:
	// 80
}
