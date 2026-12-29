//go:build linux

package iouring

import (
	"errors"
	"syscall"
)

// Err converts a negative io_uring completion result into a syscall.Errno.
func (c Completion) Err() error {
	if c.Result >= 0 {
		return nil
	}
	return syscall.Errno(-c.Result)
}

// SetupUnavailable reports whether err indicates that io_uring setup or
// registration is unavailable in the current kernel or sandbox environment.
func SetupUnavailable(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.ENOMEM) || errors.Is(err, syscall.ENOSYS) ||
		errors.Is(err, syscall.EOPNOTSUPP)
}
