//go:build linux

package holepunch

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// PunchHole asks the filesystem to deallocate [offset, offset+length) while
// keeping the file's apparent size unchanged (fallocate FALLOC_FL_PUNCH_HOLE on
// Linux). supported is false when the filesystem or kernel does not support
// hole punching.
func PunchHole(file *os.File, offset, length uint64) (supported bool, err error) {
	if file == nil {
		return false, nil
	}
	for attempt := 0; attempt < MaxAttempts; attempt++ {
		err := unix.Fallocate(
			int(file.Fd()),
			unix.FALLOC_FL_PUNCH_HOLE|unix.FALLOC_FL_KEEP_SIZE,
			int64(offset), int64(length),
		)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, unix.EINTR) && attempt+1 < MaxAttempts {
			continue
		}
		if errors.Is(err, unix.EOPNOTSUPP) ||
			errors.Is(err, unix.ENOTSUP) ||
			errors.Is(err, unix.ENOSYS) ||
			errors.Is(err, unix.EINVAL) {
			return false, nil
		}
		return true, err
	}
	return true, unix.EINTR
}
