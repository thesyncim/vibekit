package pgscan

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestScannerBasics(t *testing.T) {
	s := New(" /* outer /* nested */ still */ -- line\n SET \"my.opt\" = 'it''s;ok' ;", nil)
	if w := s.Word(); w != "SET" {
		t.Fatalf("Word = %q, want SET", w)
	}
	if p := s.ParameterName(); p != "my.opt" {
		t.Fatalf("ParameterName = %q, want my.opt", p)
	}
	if !s.Symbol('=') {
		t.Fatal("expected '='")
	}
	if v, ok := s.Quoted(); !ok || v != "it's;ok" {
		t.Fatalf("Quoted = (%q, %v), want (\"it's;ok\", true)", v, ok)
	}
	if !s.AtEnd() {
		t.Fatal("expected AtEnd")
	}
}

func TestStatementIterator(t *testing.T) {
	sql := "SELECT 'a;b'; /* c; /* d; */ */ SELECT $$e;f$$; -- g;\n; SELECT 1"
	it := NewStatementIterator(sql, nil)
	var got []string
	for {
		stmt, ok, err := it.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		got = append(got, strings.TrimSpace(stmt))
	}
	want := []string{"SELECT 'a;b'", "/* c; /* d; */ */ SELECT $$e;f$$", "-- g;", "SELECT 1"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Empty input yields one empty statement.
	empty := NewStatementIterator("  ;   ; ", nil)
	stmt, ok, err := empty.Next()
	if err != nil || !ok || stmt != "" {
		t.Fatalf("empty input: (%q, %v, %v)", stmt, ok, err)
	}
	if _, ok, _ := empty.Next(); ok {
		t.Fatal("expected iterator exhaustion after single empty statement")
	}
}

func TestRewriteNumberedParameters(t *testing.T) {
	sql := "SELECT $2, '$1', $tag$$1$tag$, $10, $1"
	rewritten, order, highest, err := RewriteNumberedParameters(sql, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rewritten) != len(sql) {
		t.Fatalf("offset not preserved: got len %d, want %d", len(rewritten), len(sql))
	}
	want := "SELECT ? , '$1', $tag$$1$tag$, ?  , ? "
	if rewritten != want {
		t.Fatalf("got %q, want %q", rewritten, want)
	}
	if !slices.Equal(order, []int{2, 10, 1}) || highest != 10 {
		t.Fatalf("order=%v highest=%d", order, highest)
	}

	if _, _, _, err := RewriteNumberedParameters("SELECT $1, ?", nil); !errors.Is(err, ErrMixedPlaceholders) {
		t.Fatalf("want ErrMixedPlaceholders, got %v", err)
	}
	if _, _, _, err := RewriteNumberedParameters("SELECT $0", nil); !errors.Is(err, ErrInvalidParameter) {
		t.Fatalf("want ErrInvalidParameter, got %v", err)
	}
}

func TestDollarQuotedAndCancel(t *testing.T) {
	src := "$fn$hello;world$fn$ rest"
	end, ok, err := SkipDollarQuotedCancelable(src, 0, nil)
	if err != nil || !ok || src[end:] != " rest" {
		t.Fatalf("SkipDollarQuotedCancelable: end=%d ok=%v err=%v rest=%q", end, ok, err, src[end:])
	}
	if _, isDollar, _ := SkipDollarQuotedCancelable("$1 + $2", 0, nil); isDollar {
		t.Fatal("$1 must not be treated as dollar quote")
	}
	errCanceled := errors.New("canceled")
	big := strings.Repeat("a", 8192) + ";"
	_, _, _, err = RewriteNumberedParameters(big+"$1", func() error { return errCanceled })
	if !errors.Is(err, errCanceled) {
		t.Fatalf("want cancel error, got %v", err)
	}
}

func TestRewriteNumberedParametersIdentifierDollars(t *testing.T) {
	sql := "SELECT foo$1, bar$0, baz$999999, caf\u00e9$1, $2, a$$1"
	got, order, highest, err := RewriteNumberedParameters(sql, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "SELECT foo$1, bar$0, baz$999999, caf\u00e9$1, ? , a$$1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if !slices.Equal(order, []int{2}) || highest != 2 {
		t.Fatalf("order=%v highest=%d, want [2] 2", order, highest)
	}

	noParams := "SELECT foo$1, bar$0, a$$1"
	got, order, highest, err = RewriteNumberedParameters(noParams, nil)
	if err != nil || got != noParams || order != nil || highest != 0 {
		t.Fatalf("got (%q, %v, %d, %v), want unchanged with nil order", got, order, highest, err)
	}
}
