package cpufeatures

import (
	"runtime"
	"strings"
	"testing"
)

func TestHostAndString(t *testing.T) {
	h := Host()
	if h.Arch != runtime.GOARCH {
		t.Fatalf("Host().Arch = %q, want %q", h.Arch, runtime.GOARCH)
	}
	if h.Source == "" {
		t.Fatal("Host().Source must not be empty")
	}
	s := h.String()
	if !strings.HasPrefix(s, h.Arch+" [") {
		t.Fatalf("unexpected String() = %q", s)
	}
	empty := (Features{Arch: "riscv64", Source: "portable"}).String()
	if empty != "riscv64 [none] (portable)" {
		t.Fatalf("unexpected empty String() = %q", empty)
	}
}

func TestOverrideForTest(t *testing.T) {
	orig := Host()
	restore := OverrideForTest(&Features{
		Arch:      "amd64",
		HasAVX:    true,
		HasAVX2:   false,
		HasAVX512: false,
		HasASIMD:  false,
		HasCRC32:  true,
	})
	if !HasAVX() || HasAVX2() || HasAVX512() || HasASIMD() || !HasCRC32() {
		restore()
		t.Fatalf("override flags mismatch: %+v", Host())
	}
	if got := Host().Source; got != "override" {
		restore()
		t.Fatalf("default override Source = %q, want %q", got, "override")
	}
	restore()
	if got := Host(); got != orig {
		t.Fatalf("restored Host() = %+v, want %+v", got, orig)
	}
}

func TestZeroAllocs(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = HasAVX()
		_ = HasAVX2()
		_ = HasAVX512()
		_ = HasASIMD()
		_ = HasCRC32()
		_ = Host()
	})
	if allocs != 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}
