package telemetry

import "testing"

func FuzzTraceContext(f *testing.F) {
	f.Add("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	f.Add("00-00000000000000000000000000000000-00f067aa0ba902b7-01")
	f.Add("invalid")
	f.Add("")

	f.Fuzz(func(t *testing.T, s string) {
		sc, err := ParseTraceparent(s)
		if err == nil {
			if !sc.IsValid() {
				t.Fatalf("ParseTraceparent(%q) returned invalid SpanContext without error", s)
			}
			buf, encErr := EncodeBinary(sc)
			if encErr != nil {
				t.Fatalf("EncodeBinary failed on parsed context: %v", encErr)
			}
			got, decErr := DecodeBinary(buf[:])
			if decErr != nil {
				t.Fatalf("DecodeBinary failed: %v", decErr)
			}
			if got.TraceID != sc.TraceID || got.SpanID != sc.SpanID || got.Flags != sc.Flags {
				t.Fatalf("binary round-trip mismatch: got %+v, want %+v", got, sc)
			}
		}
		_, _ = ParseTracestate(s)
		_, _ = DecodeBinary([]byte(s))
	})
}
