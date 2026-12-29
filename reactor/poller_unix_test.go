//go:build linux || darwin || freebsd || netbsd || openbsd

package reactor

import (
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestPollerWakeAndSocketPair(t *testing.T) {
	p, err := NewPoller()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()

	// Cross-goroutine wake.
	go func() {
		time.Sleep(10 * time.Millisecond)
		p.Wake()
	}()
	n, err := p.Wait(2000)
	if err != nil || n < 1 {
		t.Fatalf("Wait for Wake: n=%d err=%v", n, err)
	}
	if _, kind := p.EventAt(0); kind != EventWake {
		t.Fatalf("EventAt = %v, want EventWake", kind)
	}

	// Socketpair read readiness + Waiter read/write/timeout.
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = unix.SetNonblock(fds[0], true)
	_ = unix.SetNonblock(fds[1], true)
	defer func() {
		_ = unix.Close(fds[0])
		_ = unix.Close(fds[1])
	}()

	p.QueueRead(fds[0])
	if _, err := unix.Write(fds[1], []byte("ping")); err != nil {
		t.Fatal(err)
	}
	n, err = p.Wait(2000)
	if err != nil || n != 1 {
		t.Fatalf("Wait for read: n=%d err=%v", n, err)
	}
	fd, kind := p.EventAt(0)
	if fd != fds[0] || kind != EventRead {
		t.Fatalf("EventAt = (%d, %v), want (%d, EventRead)", fd, kind, fds[0])
	}
	p.TransitionToWrite(fds[0], ArmRead)
	p.TransitionToRead(fds[0], ArmWrite)
	p.DeleteSync(fds[0], ArmRead)

	w, err := NewWaiter(fds[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	buf := make([]byte, 8)
	nr, err := w.Read(buf, time.Now().Add(time.Second))
	if err != nil || string(buf[:nr]) != "ping" {
		t.Fatalf("Waiter.Read = (%q, %v)", buf[:nr], err)
	}
	if _, err := w.Read(buf, time.Now().Add(15*time.Millisecond)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected ErrDeadlineExceeded, got %v", err)
	}
}
