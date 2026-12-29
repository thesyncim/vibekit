//go:build amd64 && !goexperiment.simd

package cpufeatures

import "golang.org/x/sys/cpu"

func detectHost() Features {
	return Features{
		Arch:        "amd64",
		Source:      "x/sys/cpu",
		HasSSE42:    cpu.X86.HasSSE42,
		HasAVX:      cpu.X86.HasAVX,
		HasAVX2:     cpu.X86.HasAVX2,
		HasAVX512:   cpu.X86.HasAVX512F && cpu.X86.HasAVX512VL && cpu.X86.HasAVX512DQ && cpu.X86.HasAVX512BW,
		HasAVX512BW: cpu.X86.HasAVX512BW,
		HasAVX512DQ: cpu.X86.HasAVX512DQ,
		HasAVX512VL: cpu.X86.HasAVX512VL,
		HasBMI2:     cpu.X86.HasBMI2,
		HasFMA:      cpu.X86.HasFMA,
		HasAES:      cpu.X86.HasAES,
	}
}
