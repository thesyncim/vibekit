//go:build linux

package reactor

import (
	"encoding/binary"

	"golang.org/x/sys/unix"
)

// Poller wraps a Linux epoll descriptor paired with a non-blocking eventfd for
// cross-goroutine wakeups. Not safe for concurrent mutation except Wake.
type Poller struct {
	epfd   int
	wakeFD int
	events [64]unix.EpollEvent
}

// NewPoller creates a new epoll-backed Poller.
func NewPoller() (*Poller, error) {
	epfd, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
	if err != nil {
		return nil, err
	}
	wakeFD, err := unix.Eventfd(0, unix.EFD_NONBLOCK|unix.EFD_CLOEXEC)
	if err != nil {
		_ = unix.Close(epfd)
		return nil, err
	}
	ev := unix.EpollEvent{Events: unix.EPOLLIN, Fd: int32(wakeFD)}
	if err := unix.EpollCtl(epfd, unix.EPOLL_CTL_ADD, wakeFD, &ev); err != nil {
		_ = unix.Close(wakeFD)
		_ = unix.Close(epfd)
		return nil, err
	}
	return &Poller{epfd: epfd, wakeFD: wakeFD}, nil
}

func (p *Poller) arm(fd int, events uint32) {
	ev := unix.EpollEvent{Events: events, Fd: int32(fd)}
	if err := unix.EpollCtl(p.epfd, unix.EPOLL_CTL_MOD, fd, &ev); err == unix.ENOENT {
		_ = unix.EpollCtl(p.epfd, unix.EPOLL_CTL_ADD, fd, &ev)
	}
}

func (p *Poller) queue(fd int, events uint32) {
	ev := unix.EpollEvent{Events: events, Fd: int32(fd)}
	if err := unix.EpollCtl(p.epfd, unix.EPOLL_CTL_ADD, fd, &ev); err == unix.EEXIST {
		_ = unix.EpollCtl(p.epfd, unix.EPOLL_CTL_MOD, fd, &ev)
	}
}

// QueueRead registers fd for read readiness.
func (p *Poller) QueueRead(fd int) { p.queue(fd, unix.EPOLLIN) }

// QueueWrite registers fd for write readiness.
func (p *Poller) QueueWrite(fd int) { p.queue(fd, unix.EPOLLOUT) }

// TransitionToWrite switches fd from prev to write readiness.
func (p *Poller) TransitionToWrite(fd int, prev ArmState) {
	if prev == ArmWrite {
		return
	}
	p.arm(fd, unix.EPOLLOUT)
}

// TransitionToRead switches fd from prev to read readiness.
func (p *Poller) TransitionToRead(fd int, prev ArmState) {
	if prev == ArmRead {
		return
	}
	p.arm(fd, unix.EPOLLIN)
}

// DeleteSync immediately removes fd from the poller.
func (p *Poller) DeleteSync(fd int, armed ArmState) {
	if armed == ArmNone {
		return
	}
	_ = unix.EpollCtl(p.epfd, unix.EPOLL_CTL_DEL, fd, nil)
}

// Wake interrupts an in-progress Wait call. Safe from any goroutine.
func (p *Poller) Wake() {
	var one [8]byte
	binary.LittleEndian.PutUint64(one[:], 1)
	_, _ = unix.Write(p.wakeFD, one[:])
}

func (p *Poller) drainWake() {
	var buf [8]byte
	for {
		n, err := unix.Read(p.wakeFD, buf[:])
		if n <= 0 || err != nil {
			return
		}
	}
}

// Wait blocks up to timeoutMS milliseconds (-1 for indefinite) and returns
// the number of ready events readable via EventAt.
func (p *Poller) Wait(timeoutMS int) (int, error) {
	n, err := unix.EpollWait(p.epfd, p.events[:], timeoutMS)
	if err != nil {
		if err == unix.EINTR {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

// EventAt returns the fd and EventKind for ready event i from the last Wait.
func (p *Poller) EventAt(i int) (fd int, kind EventKind) {
	ev := &p.events[i]
	fd = int(ev.Fd)
	if fd == p.wakeFD {
		p.drainWake()
		return 0, EventWake
	}
	if ev.Events&(unix.EPOLLERR|unix.EPOLLHUP|unix.EPOLLRDHUP) != 0 {
		return fd, EventClose
	}
	if ev.Events&unix.EPOLLOUT != 0 {
		return fd, EventWrite
	}
	if ev.Events&unix.EPOLLIN != 0 {
		return fd, EventRead
	}
	return fd, EventClose
}

// Close releases the epoll and wake descriptors.
func (p *Poller) Close() error {
	var errEp error
	if p.epfd >= 0 {
		errEp = unix.Close(p.epfd)
		p.epfd = -1
	}
	errWake := unix.Close(p.wakeFD)
	if errWake != nil {
		return errWake
	}
	return errEp
}
