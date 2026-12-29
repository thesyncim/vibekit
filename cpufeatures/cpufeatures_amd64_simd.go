//go:build amd64 && goexperiment.simd

package cpufeatures

import (
	"simd/archsimd"

	"golang.org/x/sys/cpu"
)

func detectHost() Features {
	return Features{
		Arch:        "amd64",
		Source:      "simd/archsimd",
		HasSSE42:    cpu.X86.HasSSE42,
		HasAVX:      archsimd.X86.AVX(),
		HasAVX2:     archsimd.X86.AVX2(),
		HasAVX512:   archsimd.X86.AVX512(),
		HasAVX512BW: cpu.X86.HasAVX512BW,
		HasAVX512DQ: cpu.X86.HasAVX512DQ,
		HasAVX512VL: cpu.X86.HasAVX512VL,
		HasBMI2:     cpu.X86.HasBMI2,
		HasFMA:      archsimd.X86.FMA(),
		HasAES:      cpu.X86.HasAES,
	}
}
