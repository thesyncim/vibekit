// Package iouring provides a bounded, single-owner pure-Go Linux io_uring
// submission/completion ring. It is intentionally constrained to fixed-buffer
// writes, vectored durable writes, stable-arena reads, fsync barriers, poll,
// timeout, and cross-ring msg_ring wakeups so kernel pointer lifetimes, queue
// ownership, durability ordering, and completion accounting remain reviewable.
// On non-Linux or unsupported architectures, Open returns ErrUnavailable.
package iouring

import "errors"

var (
	// ErrUnavailable reports that io_uring is absent, disabled, blocked by the
	// process sandbox, or unavailable on this platform. Callers should select
	// a portable positional-I/O backend.
	ErrUnavailable = errors.New("iouring: unavailable")
	// ErrUnsupported reports a ring that cannot execute the fixed-buffer file
	// operations required by the caller.
	ErrUnsupported = errors.New("iouring: lacks required operations")
	// ErrQueueFull reports that every submission slot is owned by the kernel or
	// waiting for its completion to be consumed.
	ErrQueueFull = errors.New("iouring: submission queue full")
	// ErrBufferBusy reports an attempt to submit a registered staging buffer
	// that is already owned by an in-flight request.
	ErrBufferBusy = errors.New("iouring: buffer is in flight")
	// ErrOverflow reports a kernel submission drop, completion overflow, or a
	// completion token that does not name an outstanding request. The caller
	// must treat the ring as failed because request accounting is no longer
	// trustworthy.
	ErrOverflow = errors.New("iouring: queue accounting lost")
	// ErrClosed reports use after Close begins.
	ErrClosed = errors.New("iouring: ring closed")
	// ErrInvalidWrite reports a buffer index, byte length, or file offset
	// outside the Write contract.
	ErrInvalidWrite = errors.New("iouring: invalid write")
)

const (
	// CQEFlagMore matches Linux IORING_CQE_F_MORE. When set on a completion,
	// the owning request remains active and will emit at least one more CQE
	// (for example, multishot poll operations).
	CQEFlagMore = uint32(1 << 1)

	// Linux poll(2) event bits accepted by PreparePollAdd and reported in poll
	// completion results.
	PollIn  = uint32(0x0001)
	PollOut = uint32(0x0004)
	PollErr = uint32(0x0008)
	PollHup = uint32(0x0010)

	// MsgRingWakeUserData is the dedicated sentinel CQE UserData accepted as
	// an unsolicited IORING_OP_MSG_RING wakeup on any Ring without tripping
	// ErrOverflow. Callers waking another ring must pass this value as the msg
	// argument to PrepareMsgRing.
	MsgRingWakeUserData = ^uint64(0) - 16
)

// Config fixes the bounded memory owned by a Ring.
type Config struct {
	// Entries is the maximum number of outstanding requests. Zero selects 256.
	// Open rounds it up to a power of two and caps it at 32,768.
	Entries uint32
	// SingleIssuer enables Linux single-issuer and cooperative-task-run hints
	// when the kernel accepts them. The caller must lock its goroutine to one OS
	// thread before Open and keep it locked until Close.
	SingleIssuer bool
	// SQPoll requests kernel submission-queue polling (IORING_SETUP_SQPOLL).
	// Setup falls back cleanly to a non-SQPOLL ring on EPERM or EINVAL.
	SQPoll bool
	// SQThreadIdleMS configures sq_thread_idle (milliseconds) when SQPoll is
	// enabled.
	SQThreadIdleMS uint32
	// SQThreadCPU pins the SQPOLL kernel thread (IORING_SETUP_SQ_AFF) when
	// SQPoll is enabled and SQThreadCPU >= 0. Pass a negative value to leave
	// affinity unset, as Go's zero value 0 targets CPU 0.
	SQThreadCPU int
	// DeferTaskRun requests IORING_SETUP_DEFER_TASKRUN when SingleIssuer is
	// also true. It falls back cleanly on EINVAL.
	DeferTaskRun bool
	// AllocArena and ReleaseArena optionally override anonymous mmap/munmap
	// allocation for ring-owned registered buffer, write-vector, and timeout
	// arenas so callers can integrate external off-heap accounting. Both must
	// be non-nil to take effect.
	AllocArena   func(size int) ([]byte, error)
	ReleaseArena func(arena []byte) error
}

// Features records the setup features actually accepted by the kernel.
type Features struct {
	SingleIssuer bool
	SingleMmap   bool
	NoDrop       bool
	// AsyncRead reports support for IORING_OP_READ into caller-owned stable
	// memory without registered-buffer pinning or a staging copy.
	AsyncRead    bool
	SQPoll       bool
	DeferTaskRun bool
	MsgRing      bool
	PollAdd      bool
	Timeout      bool
}

// Completion is one consumed completion queue entry. UserData is the opaque
// value supplied at preparation time. Result is a byte count or a negated
// Linux errno.
type Completion struct {
	UserData uint64
	Result   int32
	Flags    uint32
}

// Write describes one contiguous slice inside either the ring's registered
// buffer map (FrameNative == false) or a caller-owned frame arena
// (FrameNative == true) for PrepareWriteVectorDataSync.
type Write struct {
	Offset      int64
	Length      uint32
	Buffer      uint16
	FrameIndex  uint32
	FrameNative bool
}

// ValidateWrite checks write bounds against bufferCount and bufferSize and
// returns the exclusive end offset.
func ValidateWrite(bufferCount, bufferSize int, write Write) (int64, error) {
	if bufferSize <= 0 || write.Length == 0 ||
		write.Offset < 0 || int64(write.Length) > int64(^uint64(0)>>1)-write.Offset {
		return 0, ErrInvalidWrite
	}
	if write.FrameNative {
		if uint64(write.Length) > uint64(bufferSize) {
			return 0, ErrInvalidWrite
		}
	} else if bufferCount <= 0 || int(write.Buffer) >= bufferCount ||
		uint64(write.Length) > uint64(bufferSize) {
		return 0, ErrInvalidWrite
	}
	return write.Offset + int64(write.Length), nil
}

// WriteBytes slices the payload backing write from either frameArena (when
// write.FrameNative is true) or arena without allocating.
func WriteBytes(
	arena []byte,
	bufferSize int,
	frameArena []byte,
	frameSize int,
	write Write,
) ([]byte, error) {
	if write.FrameNative {
		if frameSize <= 0 {
			return nil, ErrInvalidWrite
		}
		start64 := uint64(write.FrameIndex) * uint64(frameSize)
		end64 := start64 + uint64(write.Length)
		if start64 > uint64(len(frameArena)) ||
			end64 < start64 || end64 > uint64(len(frameArena)) {
			return nil, ErrInvalidWrite
		}
		start, end := int(start64), int(end64)
		return frameArena[start:end:end], nil
	}
	if bufferSize <= 0 {
		return nil, ErrInvalidWrite
	}
	start64 := uint64(write.Buffer) * uint64(bufferSize)
	end64 := start64 + uint64(write.Length)
	if start64 > uint64(len(arena)) ||
		end64 < start64 || end64 > uint64(len(arena)) {
		return nil, ErrInvalidWrite
	}
	start, end := int(start64), int(end64)
	return arena[start:end:end], nil
}
