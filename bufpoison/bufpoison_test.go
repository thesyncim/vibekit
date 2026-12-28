package bufpoison

import (
	"testing"
)

func TestFillBehavior(t *testing.T) {
	raw := make([]byte, 4, 16)
	for i := range cap(raw) {
		raw[:cap(raw)][i] = byte(i + 1)
	}
	Fill(raw)
	full := raw[:cap(raw)]
	if Enabled {
		for i, b := range full {
			if b != Pattern {
				t.Fatalf("byte[%d] = %#x, want Pattern %#x", i, b, Pattern)
			}
		}
	} else {
		for i, b := range full {
			if b != byte(i+1) {
				t.Fatalf("byte[%d] = %#x, want untouched %#x", i, b, byte(i+1))
			}
		}
	}
}

func TestFillEmptyAndNil(t *testing.T) {
	Fill(nil)
	Fill([]byte{})
	if Pattern != 0xDB {
		t.Fatalf("Pattern = %#x, want 0xDB", Pattern)
	}
}
