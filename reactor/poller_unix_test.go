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
	defer unix.Close(fds[1])
	w, err := AdoptWaiter(fds[0])
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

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

	buf := make([]byte, 8)
	nr, err := w.Read(buf, time.Now().Add(time.Second))
	if err != nil || string(buf[:nr]) != "ping" {
		t.Fatalf("Waiter.Read = (%q, %v)", buf[:nr], err)
	}
	if _, err := w.Read(buf, time.Now().Add(15*time.Millisecond)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected ErrDeadlineExceeded, got %v", err)
	}
}

func TestAdoptWaiterRejectsBlockingSocket(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])
	if err := unix.SetNonblock(fds[1], true); err != nil {
		t.Fatal(err)
	}
	if w, err := AdoptWaiter(fds[0]); w != nil || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("blocking socket: %v, %v", w, err)
	}
	if n, err := unix.Read(fds[1], make([]byte, 1)); n != 0 || err != nil {
		t.Fatalf("failed adoption left socket open: %d, %v", n, err)
	}
}

func TestWaiterHandoffZeroAlloc(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])
	for _, fd := range fds {
		if err := unix.SetNonblock(fd, true); err != nil {
			t.Fatal(err)
		}
	}
	w, err := AdoptWaiter(fds[0])
	if err != nil {
		t.Fatal(err)
	}
	if w.fd != fds[0] || !w.ReadDeadline().IsZero() {
		t.Fatal("adoption changed the descriptor or inherited a deadline")
	}
	buf := []byte{42}
	if _, err := w.Read(buf, time.Now().Add(-time.Second)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Minute)
	if got := testing.AllocsPerRun(100, func() {
		if n, err := unix.Write(fds[1], buf); n != 1 || err != nil {
			t.Fatal(n, err)
		}
		if n, err := w.Read(buf, until); n != 1 || err != nil || buf[0] != 42 || w.buf != nil {
			t.Fatal(n, err)
		}
		if n, err := w.Write(buf, until); n != 1 || err != nil || w.buf != nil {
			t.Fatal(n, err)
		}
		if n, err := unix.Read(fds[1], buf); n != 1 || err != nil || buf[0] != 42 {
			t.Fatal(n, err)
		}
	}); got != 0 {
		t.Fatalf("socket roundtrip allocated %g objects", got)
	}
	if !w.ReadDeadline().Equal(until) {
		t.Fatal("stale read deadline")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := unix.Read(fds[1], buf); n != 0 || err != nil {
		t.Fatalf("Close left socket open: %d, %v", n, err)
	}
}

func BenchmarkWaiterHandoff(b *testing.B) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer unix.Close(fds[1])
	if err := unix.SetNonblock(fds[0], true); err != nil {
		b.Fatal(err)
	}
	w, err := AdoptWaiter(fds[0])
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	buf := []byte{42}
	until := time.Now().Add(time.Minute)
	b.ReportAllocs()
	for b.Loop() {
		if n, err := unix.Write(fds[1], buf); n != 1 || err != nil {
			b.Fatal(n, err)
		}
		if n, err := w.Read(buf, until); n != 1 || err != nil || buf[0] != 42 {
			b.Fatal(n, err)
		}
	}
}
