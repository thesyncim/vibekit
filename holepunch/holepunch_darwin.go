//go:build darwin

package holepunch

import (
	"errors"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// punchHoleRequest mirrors Darwin's fpunchhole_t from <sys/fcntl.h>. The two
// 32-bit fields keep the following off_t values naturally aligned on both
// supported Darwin architectures.
type punchHoleRequest struct {
	flags    uint32
	reserved uint32
	offset   int64
	length   int64
}

// PunchHole asks the filesystem to deallocate [offset, offset+length) while
// keeping the file's apparent size unchanged (F_PUNCHHOLE on Darwin).
// supported is false when the filesystem or platform does not support hole
// punching; callers should disable further attempts for that file.
func PunchHole(file *os.File, offset, length uint64) (supported bool, err error) {
	if file == nil {
		return false, nil
	}
	request := punchHoleRequest{
		offset: int64(offset),
		length: int64(length),
	}
	for attempt := 0; attempt < MaxAttempts; attempt++ {
		_, _, errno := unix.Syscall(
			unix.SYS_FCNTL, file.Fd(), uintptr(unix.F_PUNCHHOLE),
			uintptr(unsafe.Pointer(&request)),
		)
		runtime.KeepAlive(&request)
		if errno == 0 {
			return true, nil
		}
		if errors.Is(errno, unix.EINTR) && attempt+1 < MaxAttempts {
			continue
		}
		if errors.Is(errno, unix.EOPNOTSUPP) ||
			errors.Is(errno, unix.ENOTSUP) ||
			errors.Is(errno, unix.ENOSYS) ||
			errors.Is(errno, unix.EINVAL) {
			return false, nil
		}
		return true, errno
	}
	return true, unix.EINTR
}
