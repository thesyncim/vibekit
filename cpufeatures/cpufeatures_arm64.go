//go:build arm64 && !goexperiment.simd

package cpufeatures

import (
	"runtime"

	"golang.org/x/sys/cpu"
)

func detectHost() Features {
	return Features{
		Arch:     "arm64",
		Source:   "x/sys/cpu",
		HasASIMD: runtime.GOOS == "darwin" || cpu.ARM64.HasASIMD,
		HasCRC32: cpu.ARM64.HasCRC32,
		HasAES:   cpu.ARM64.HasAES,
		HasPMULL: cpu.ARM64.HasPMULL,
		HasSVE:   cpu.ARM64.HasSVE,
	}
}
