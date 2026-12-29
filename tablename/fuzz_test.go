package tablename

import (
	"strings"
	"testing"
)

func FuzzTablenameRoundTrip(f *testing.F) {
	f.Add("users")
	f.Add("")
	f.Add("c-7573657273.vjc")
	f.Add("c-7573657273.VJC")
	f.Add("a/b\\c:d")
	f.Add("t\x00null")
	f.Add(strings.Repeat("x", MaxNameBytes))
	f.Add(strings.Repeat("x", MaxNameBytes+1))

	f.Fuzz(func(t *testing.T, s string) {
		if encoded, ok := Encode(s); ok {
			if !Valid(s) {
				t.Fatalf("Encode(%q) succeeded for invalid name", s)
			}
			got, decOK := Decode(encoded)
			if !decOK || got != s {
				t.Fatalf("Decode(Encode(%q)) = (%q, %v)", s, got, decOK)
			}
			if PrimaryCaseAlias(encoded) {
				t.Fatalf("canonical filename %q flagged as alias", encoded)
			}
		} else if Valid(s) {
			t.Fatalf("Encode(%q) failed for valid name", s)
		}
		if decoded, ok := Decode(s); ok {
			reencoded, reOK := Encode(decoded)
			if !reOK || reencoded != s {
				t.Fatalf("Encode(Decode(%q)) = (%q, %v)", s, reencoded, reOK)
			}
		}
		_ = PrimaryCaseAlias(s)
		_ = JournalCaseAlias(s)
		_, _ = DecodeJournal(s)
	})
}
