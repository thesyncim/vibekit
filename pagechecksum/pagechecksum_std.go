//go:build !go1.27 || go1.28 || !goexperiment.simd || (!amd64 && !arm64)

package pagechecksum

import "github.com/thesyncim/vibekit/crc32c"

func pageChecksum(data []byte) uint32 {
	return crc32c.Checksum(data)
}
