//go:build darwin || freebsd || netbsd || openbsd || linux

package reactor

import (
	"errors"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Waiter owns a nonblocking socket registered with Go's netpoller. Only
// one worker may use it at a time. Read and Write borrow their argument
// until return. A poller may rearm the socket between worker turns.
type Waiter struct {
	file *os.File
	raw  syscall.RawConn
	fd   int

	readUntil, writeUntil time.Time

	buf         []byte
	n           int
	err         error
	read, write func(fd uintptr) bool
}

// AdoptWaiter takes exclusive ownership of an open nonblocking socket on
// supported Unix platforms. It consumes fd even on error. The caller must
// disarm its poller before each worker turn and remove fd before Close.
// Never close fd separately or let another owner change its blocking mode.
func AdoptWaiter(fd int) (*Waiter, error) {
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil {
		if err != unix.EBADF {
			_ = unix.Close(fd)
		}
		return nil, err
	}
	if flags&unix.O_NONBLOCK == 0 {
		_ = unix.Close(fd)
		return nil, os.ErrInvalid
	}
	w := &Waiter{file: os.NewFile(uintptr(fd), "reactor"), fd: fd}
	if err := w.file.SetDeadline(time.Time{}); err != nil {
		_ = w.file.Close()
		return nil, err
	}
	if w.raw, err = w.file.SyscallConn(); err != nil {
		_ = w.file.Close()
		return nil, err
	}
	w.read = func(uintptr) bool {
		w.n, w.err = ignoringInterrupts(unix.Read, w.fd, w.buf)
		return w.err != unix.EAGAIN
	}
	w.write = func(uintptr) bool {
		w.n, w.err = ignoringInterrupts(unix.Write, w.fd, w.buf)
		return w.err != unix.EAGAIN
	}
	return w, nil
}

func ignoringInterrupts(call func(int, []byte) (int, error), fd int, b []byte) (int, error) {
	for {
		if n, err := call(fd, b); err != unix.EINTR {
			return max(n, 0), err
		}
	}
}

// ReadDeadline reports the last successfully installed read deadline.
func (w *Waiter) ReadDeadline() time.Time { return w.readUntil }

// Close releases the socket after the last worker and poller use.
func (w *Waiter) Close() error { return w.file.Close() }

// Read reads from the socket, honoring deadline until.
func (w *Waiter) Read(b []byte, until time.Time) (int, error) {
	if !until.Equal(w.readUntil) {
		if err := w.file.SetReadDeadline(until); err != nil {
			return 0, err
		}
		w.readUntil = until
	}
	return w.do(w.raw.Read, w.read, b)
}

// Write writes to the socket, honoring deadline until.
func (w *Waiter) Write(b []byte, until time.Time) (int, error) {
	if !until.Equal(w.writeUntil) {
		if err := w.file.SetWriteDeadline(until); err != nil {
			return 0, err
		}
		w.writeUntil = until
	}
	return w.do(w.raw.Write, w.write, b)
}

func (w *Waiter) do(wait func(func(uintptr) bool) error, try func(uintptr) bool, b []byte) (int, error) {
	w.buf, w.n, w.err = b, 0, nil
	err := wait(try)
	w.buf = nil
	if err != nil {
		if errors.Is(err, os.ErrDeadlineExceeded) {
			err = os.ErrDeadlineExceeded
		}
		return 0, err
	}
	return w.n, w.err
}
