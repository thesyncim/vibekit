// Package cpufeatures reports runtime-detected SIMD and vector CPU ISA
// capabilities with zero unsafe, zero cgo, and zero external dependencies
// beyond golang.org/x/sys/cpu.
//
// When built with GOEXPERIMENT=simd on supported architectures, detection uses
// the standard library simd/archsimd probes where available and supplements
// additional ISA flags from golang.org/x/sys/cpu.
package cpufeatures

import (
	"strings"
	"sync/atomic"
)

// Features describes runtime-detected CPU ISA capabilities and the primary
// detection source ("simd/archsimd", "x/sys/cpu", "override", or "portable").
type Features struct {
	Arch        string
	Source      string
	HasSSE42    bool
	HasAVX      bool
	HasAVX2     bool
	HasAVX512   bool
	HasAVX512BW bool
	HasAVX512DQ bool
	HasAVX512VL bool
	HasBMI2     bool
	HasFMA      bool
	HasASIMD    bool
	HasCRC32    bool
	HasAES      bool
	HasPMULL    bool
	HasSVE      bool
}

// String formats detected ISA capabilities in a compact single-line summary.
func (f Features) String() string {
	var flags [14]string
	n := 0
	add := func(ok bool, name string) {
		if ok {
			flags[n] = name
			n++
		}
	}
	add(f.HasSSE42, "SSE4.2")
	add(f.HasAVX, "AVX")
	add(f.HasAVX2, "AVX2")
	add(f.HasAVX512, "AVX512")
	add(f.HasAVX512BW, "AVX512BW")
	add(f.HasAVX512DQ, "AVX512DQ")
	add(f.HasAVX512VL, "AVX512VL")
	add(f.HasBMI2, "BMI2")
	add(f.HasFMA, "FMA")
	add(f.HasASIMD, "ASIMD")
	add(f.HasCRC32, "CRC32")
	add(f.HasAES, "AES")
	add(f.HasPMULL, "PMULL")
	add(f.HasSVE, "SVE")
	if n == 0 {
		return f.Arch + " [none] (" + f.Source + ")"
	}
	return f.Arch + " [" + strings.Join(flags[:n], ",") + "] (" + f.Source + ")"
}

var (
	detectedHost = detectHost()
	testOverride atomic.Pointer[Features]
)

// Host returns the active CPU feature snapshot, honoring any override installed
// via OverrideForTest.
func Host() Features {
	if ov := testOverride.Load(); ov != nil {
		return *ov
	}
	return detectedHost
}

// OverrideForTest installs a temporary CPU feature snapshot for deterministic
// fallback-tier testing and returns a closure that restores the previous state.
// Passing nil clears the override.
func OverrideForTest(f *Features) func() {
	var cp *Features
	if f != nil {
		v := *f
		if v.Source == "" {
			v.Source = "override"
		}
		cp = &v
	}
	prev := testOverride.Swap(cp)
	return func() { testOverride.Store(prev) }
}

// HasAVX reports whether AVX instructions are available.
func HasAVX() bool {
	if ov := testOverride.Load(); ov != nil {
		return ov.HasAVX
	}
	return detectedHost.HasAVX
}

// HasAVX2 reports whether AVX2 instructions are available.
func HasAVX2() bool {
	if ov := testOverride.Load(); ov != nil {
		return ov.HasAVX2
	}
	return detectedHost.HasAVX2
}

// HasAVX512 reports whether full AVX-512 (F+VL+DQ+BW) instructions are available.
func HasAVX512() bool {
	if ov := testOverride.Load(); ov != nil {
		return ov.HasAVX512
	}
	return detectedHost.HasAVX512
}

// HasASIMD reports whether ARM64 Advanced SIMD (NEON) instructions are available.
func HasASIMD() bool {
	if ov := testOverride.Load(); ov != nil {
		return ov.HasASIMD
	}
	return detectedHost.HasASIMD
}

// HasCRC32 reports whether hardware CRC32 instructions are available.
func HasCRC32() bool {
	if ov := testOverride.Load(); ov != nil {
		return ov.HasCRC32
	}
	return detectedHost.HasCRC32
}
