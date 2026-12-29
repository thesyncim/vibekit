//go:build !amd64 && !arm64

package cpufeatures

import "runtime"

func detectHost() Features {
	return Features{
		Arch:   runtime.GOARCH,
		Source: "portable",
	}
}
