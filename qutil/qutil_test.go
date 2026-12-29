package qutil

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCancelFlag(t *testing.T) {
	var f CancelFlag
	if f.Canceled() || f.Take() || f.Err() != nil {
		t.Fatal("fresh CancelFlag must not be canceled")
	}
	if err := f.Checkpoint(0); err != nil {
		t.Fatalf("unexpected checkpoint error: %v", err)
	}
	f.Cancel()
	if !f.Canceled() || !errors.Is(f.Err(), ErrCanceled) {
		t.Fatal("expected canceled flag")
	}
	if err := f.Checkpoint(0); !errors.Is(err, ErrCanceled) {
		t.Fatalf("expected ErrCanceled at checkpoint 0, got %v", err)
	}
	if err := f.Checkpoint(1); err != nil {
		t.Fatalf("expected no check at checkpoint 1, got %v", err)
	}
	if !f.Take() || f.Take() {
		t.Fatal("Take must consume exactly once")
	}

	var shed atomic.Bool
	f.BindShed(&shed)
	shed.Store(true)
	if !f.Canceled() {
		t.Fatal("expected shed flag to trigger cancellation")
	}
	shed.Store(false)
	f.Reset()
	if f.Canceled() {
		t.Fatal("expected uncanceled after clearing shed and calling Reset")
	}

	done := make(chan struct{})
	f.BindDone(done)
	if !f.ObservesDone(done) {
		t.Fatal("expected ObservesDone to report bound channel")
	}
	close(done)
	if !f.Canceled() {
		t.Fatal("expected closed done channel to trigger cancellation")
	}
}

func TestErrors(t *testing.T) {
	var cardErr error = &CardinalityViolationError{}
	if !errors.Is(cardErr, ErrCardinalityViolation) || cardErr.Error() == "" {
		t.Fatalf("unexpected cardinality error: %v", cardErr)
	}
	var workErr error = &WorkBudgetError{Resource: "hash", Bytes: 200, Limit: 100}
	if !errors.Is(workErr, ErrWorkBudget) || workErr.Error() == "" {
		t.Fatalf("unexpected work budget error: %v", workErr)
	}
	var spillErr error = &SpillBudgetError{Bytes: 500, Limit: 256}
	if !errors.Is(spillErr, ErrSpillBudget) || spillErr.Error() == "" {
		t.Fatalf("unexpected spill budget error: %v", spillErr)
	}
	if ErrSpillCorrupt == nil {
		t.Fatal("ErrSpillCorrupt must be non-nil")
	}
}

func TestNumberValidate(t *testing.T) {
	valid := []string{"0", "-0", "42", "-123", "0.5", "1.23e4", "1E-5", "-99999999999999999999999999"}
	for _, s := range valid {
		if !ValidJSONNumber(s) || Number(s).Validate() != nil {
			t.Errorf("expected valid JSON number %q", s)
		}
	}
	invalid := []string{"", "-", "01", "-01", "+1", "1.", ".5", "1e", "1e+", " 1", "1 ", "NaN", "Infinity"}
	for _, s := range invalid {
		if ValidJSONNumber(s) || Number(s).Validate() == nil {
			t.Errorf("expected invalid JSON number %q", s)
		}
	}
}

func TestRegexCache(t *testing.T) {
	if RegexFlags(false) != "" || RegexFlags(true) != "i" {
		t.Fatal("unexpected RegexFlags")
	}
	cr, err := CachedCompiledRegexp("^abc", "i")
	if err != nil {
		t.Fatalf("CachedCompiledRegexp failed: %v", err)
	}
	if !cr.HasLeftAnchor || !cr.BeginTextOnly || !cr.Re.MatchString("ABCdef") {
		t.Fatalf("unexpected compiled regexp metadata: %+v", cr)
	}
	re, err := CachedRegexp("foo", "")
	if err != nil || !re.MatchString("barfoobaz") {
		t.Fatalf("CachedRegexp failed: %v", err)
	}
	cr2, err := CachedCompiledRegexp("foo", "")
	if err != nil || cr2.HasLeftAnchor || cr2.BeginTextOnly {
		t.Fatalf("unexpected unanchored metadata: %+v (err=%v)", cr2, err)
	}
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 64 {
				pat := fmt.Sprintf("k%d_%d", id, i%8)
				if _, err := CachedRegexp(pat, RegexFlags(i%2 == 0)); err != nil {
					t.Errorf("concurrent CachedRegexp failed: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()
}

func FuzzValidJSONNumber(f *testing.F) {
	for _, seed := range []string{"0", "-1.25e+3", "01", "1.", "", "NaN"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		ok := ValidJSONNumber(s)
		err := Number(s).Validate()
		if ok != (err == nil) {
			t.Fatalf("mismatch for %q: ok=%v err=%v", s, ok, err)
		}
	})
}

func ExampleNumber_Validate() {
	fmt.Println(Number("1234567890123456789012345").Validate() == nil)
	fmt.Println(Number("01").Validate() == nil)
	// Output:
	// true
	// false
}
