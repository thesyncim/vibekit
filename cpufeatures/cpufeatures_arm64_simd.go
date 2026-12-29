//go:build arm64 && goexperiment.simd

package cpufeatures

import (
	"runtime"
	"simd/archsimd"

	"golang.org/x/sys/cpu"
)

func detectHost() Features {
	return Features{
		Arch:     "arm64",
		Source:   "simd/archsimd",
		HasASIMD: runtime.GOOS == "darwin" || cpu.ARM64.HasASIMD,
		HasCRC32: cpu.ARM64.HasCRC32,
		HasAES:   cpu.ARM64.HasAES,
		HasPMULL: archsimd.ARM64.PMULL(),
		HasSVE:   cpu.ARM64.HasSVE,
	}
}
