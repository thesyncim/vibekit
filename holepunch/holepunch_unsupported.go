//go:build !linux && !darwin

package holepunch

import "os"

// PunchHole always reports unsupported on platforms without a native sparse
// deallocation syscall.
func PunchHole(_ *os.File, _, _ uint64) (supported bool, err error) {
	return false, nil
}
