// Package reactor provides low-level, zero-unsafe, zero-cgo event-loop
// primitives extracted for cross-platform non-blocking network servers:
//
//   - Ring: power-of-2 circular byte buffer with zero-copy PeekContiguous and
//     PeekPair (for writev) drains.
//   - Poller: thin Linux epoll (with eventfd wake) and Darwin/BSD kqueue (with
//     EVFILT_USER wake and pending filter flip-flop cancellation) poller, plus
//     a portable ErrUnsupported stub on other platforms.
//   - Waiter: runtime-integrated non-blocking socket reader/writer over a
//     duplicated descriptor so parked workers release their Go P.
package reactor

// EventKind classifies an event returned by Poller.EventAt.
type EventKind uint8

const (
	EventWake EventKind = iota
	EventRead
	EventWrite
	EventClose
)

// ArmState tracks which readiness event an fd is currently armed for.
type ArmState uint8

const (
	ArmNone ArmState = iota
	ArmRead
	ArmWrite
)
