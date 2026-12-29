//go:build (linux || darwin) && (amd64 || arm64)

package txnmarker

import "golang.org/x/sys/unix"

// StatAt wraps unix.Fstatat without unsafe pointer conversions.
func StatAt(dir int, path string, st *unix.Stat_t, flags int) error {
	return unix.Fstatat(dir, path, st, flags)
}
