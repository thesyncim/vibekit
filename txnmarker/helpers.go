package txnmarker

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/thesyncim/vibekit/crc32c"
	"github.com/thesyncim/vibekit/pageio"
)

const maxIntValue = int(^uint(0) >> 1)

var (
	// ErrInvalidWrite reports invalid input supplied to a marker encoder or writer.
	ErrInvalidWrite = errors.New("txnmarker: invalid write")
	// ErrFaultInjected reports a fault-injected crash point triggered by FaultTxnMarker.
	ErrFaultInjected = errors.New("txnmarker: fault-injected commit crash point")
	// ErrStrictAllocationUnsupported reports that the host cannot prove a
	// complete, private physical allocation for a file prefix.
	ErrStrictAllocationUnsupported = errors.New(
		"txnmarker: strict physical allocation proof is unsupported",
	)
	// ErrSealedCapacityMismatch reports that a caller's exact sealed-capacity
	// contract differs from the persisted file geometry.
	ErrSealedCapacityMismatch = errors.New(
		"txnmarker: sealed capacity mismatch",
	)
	strictAllocationDataSync = dataSync
)

func dataSync(file *os.File) error {
	return pageio.DataSync(file)
}

func preallocateRecoveryJournal(file *os.File, size int64) error {
	return pageio.PreallocateExact(file, size)
}

func checkedSizeAdd(total, addition, limit uint64) (uint64, bool) {
	if total > limit || addition > limit-total {
		return 0, false
	}
	return total + addition, true
}

func checkedSizeMul(count, width, limit uint64) (uint64, bool) {
	if count != 0 && width > limit/count {
		return 0, false
	}
	return count * width, true
}

func checkedRecoveryPadRaw(sectorSize uint32, raw uint64) (int, bool) {
	if sectorSize == 0 {
		return 0, false
	}
	if rem := raw % uint64(sectorSize); rem != 0 {
		var ok bool
		if raw, ok = checkedSizeAdd(raw, uint64(sectorSize)-rem, uint64(maxIntValue)); !ok {
			return 0, false
		}
	}
	if raw > uint64(maxIntValue) {
		return 0, false
	}
	return int(raw), true
}

func allZero(b []byte) bool {
	if len(b) == 8 {
		return binary.LittleEndian.Uint64(b) == 0
	}
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func writeFullAtPos(writeAt func([]byte, int64) (int, error), p []byte, off int64) error {
	n, err := writeAt(p, off)
	if err != nil {
		return err
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

func readFullAt(file *os.File, buf []byte, off int64) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := file.ReadAt(buf[total:], off+int64(total))
		total += n
		if err != nil {
			if total == len(buf) {
				return total, nil
			}
			return total, err
		}
	}
	return total, nil
}

func writeFaultPrefix(
	file *os.File,
	p []byte,
	off int64,
	prefix int,
	shortErr error,
	markFault func(int, error) (int, error),
) (int, error) {
	n, err := file.WriteAt(p[:prefix], off)
	if err != nil {
		return markFault(n, err)
	}
	return markFault(prefix, shortErr)
}

func crc32cTrailerValidAt(src []byte, bodyEnd uint64) bool {
	if bodyEnd+8 > uint64(len(src)) {
		return false
	}
	checksum := binary.LittleEndian.Uint32(src[bodyEnd : bodyEnd+4])
	return binary.LittleEndian.Uint32(src[bodyEnd+4:bodyEnd+8]) == ^checksum &&
		crc32c.Checksum(src[:bodyEnd]) == checksum
}

func writeCRC32CTrailer(dst []byte, bodyEnd int) uint32 {
	checksum := crc32c.Checksum(dst[:bodyEnd])
	binary.LittleEndian.PutUint32(dst[bodyEnd:bodyEnd+4], checksum)
	binary.LittleEndian.PutUint32(dst[bodyEnd+4:bodyEnd+8], ^checksum)
	return checksum
}

func sectorHeaderAuthenticated(src []byte, size int) bool {
	return len(src) >= size && crc32cTrailerValidAt(src[:size], uint64(size-8))
}

func selectAlternatingHeader[H comparable](
	file *os.File, size int,
	decode func([]byte) (H, error),
	count func(H) uint64,
	corruptErr, noneErr error,
) (H, int, error) {
	var buf [TxnMarkerHeaderSize]byte
	if size > len(buf) {
		panic("txnmarker: header slot exceeds buffer")
	}
	selected := -1
	var best H
	for slot := 0; slot < 2; slot++ {
		if _, err := readFullAt(file, buf[:size], int64(slot*size)); err != nil {
			return best, -1, err
		}
		h, err := decode(buf[:size])
		if err != nil {
			if sectorHeaderAuthenticated(buf[:size], size) {
				return best, -1, fmt.Errorf("%w: authenticated invalid header slot %d: %v", corruptErr, slot, err)
			}
			continue
		}
		if selected >= 0 && count(h) == count(best) && h != best {
			return best, -1, fmt.Errorf("%w: conflicting equal-count header slots", corruptErr)
		}
		if selected < 0 || count(h) > count(best) {
			selected, best = slot, h
		}
	}
	if selected < 0 {
		return best, -1, noneErr
	}
	return best, selected, nil
}

// StrictlyAllocateFile proves that the complete prefix [0,target) has private
// physical backing. It may repair holes and unshare copy-on-write extents, but
// it does not issue the durability fence: callers must sync after writing the
// bytes that make the proof authoritative.
func StrictlyAllocateFile(file *os.File, target int64) error {
	if file == nil || target <= 0 {
		return fmt.Errorf("%w: invalid file or target", ErrStrictAllocationUnsupported)
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: allocation target is not a regular file", ErrStrictAllocationUnsupported)
	}
	return strictlyAllocateFile(file, target)
}

func growPortableFile(file *os.File, target int64) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() >= target {
		return nil
	}
	return file.Truncate(target)
}

func allocateSealedTargetFile(file *os.File, total int64, portable bool, label string) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != 0 {
		return fmt.Errorf("%w: sealed %s create requires an empty regular file", ErrSealedCapacityMismatch, label)
	}
	if !portable {
		if err := StrictlyAllocateFile(file, total); err != nil {
			return fmt.Errorf("%w: allocate sealed %s: %w", ErrSealedCapacityMismatch, label, err)
		}
		return nil
	}
	if err := growPortableFile(file, total); err != nil {
		return fmt.Errorf("%w: allocate sealed %s: %w", ErrSealedCapacityMismatch, label, err)
	}
	return nil
}

func requireExactRegularFileSize(file *os.File, expected int64) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != expected {
		return fmt.Errorf(
			"file mode=%v size=%d want regular size=%d",
			info.Mode(), info.Size(), expected,
		)
	}
	return nil
}

func verifySealedRegularFile(file *os.File, total int64, reprove bool, label string) error {
	if err := requireExactRegularFileSize(file, total); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrSealedCapacityMismatch, label, err)
	}
	if reprove {
		if err := StrictlyAllocateFile(file, total); err != nil {
			return fmt.Errorf("%w: reprove %s: %w", ErrSealedCapacityMismatch, label, err)
		}
		if err := strictAllocationDataSync(file); err != nil {
			return fmt.Errorf("%w: sync %s allocation: %w", ErrSealedCapacityMismatch, label, err)
		}
		if err := requireExactRegularFileSize(file, total); err != nil {
			return fmt.Errorf("%w: %s after allocation sync: %w", ErrSealedCapacityMismatch, label, err)
		}
	}
	return nil
}
