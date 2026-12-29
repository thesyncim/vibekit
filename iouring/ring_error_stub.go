//go:build !linux

package iouring

// Err converts a negative completion result into ErrUnavailable on non-Linux
// platforms.
func (c Completion) Err() error {
	if c.Result >= 0 {
		return nil
	}
	return ErrUnavailable
}

// SetupUnavailable reports whether err indicates that io_uring setup or
// registration is unavailable. Always false on non-Linux platforms.
func SetupUnavailable(error) bool { return false }
