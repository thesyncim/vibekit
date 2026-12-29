// Package pagechecksum computes Castagnoli CRC-32C page checksums using
// optional Go 1.27 SIMD carry-less multiplication on amd64 (AVX-512
// VPCLMULQDQ / AVX PCLMULQDQ) and arm64 (PMULL), falling back to the shared
// crc32c lookup table elsewhere.
package pagechecksum

// Checksum returns the Castagnoli CRC-32C checksum of data. It is always
// bit-identical to crc32c.Checksum(data) and allocates zero bytes.
func Checksum(data []byte) uint32 {
	return pageChecksum(data)
}
