//go:build darwin || freebsd || netbsd || openbsd

package reactor

import "golang.org/x/sys/unix"

const wakeIdent = uint64(1)

var zeroTimespec unix.Timespec

// Poller wraps a BSD/Darwin kqueue descriptor with an EVFILT_USER wakeup event
// and pending filter flip-flop cancellation. Not safe for concurrent mutation
// except Wake.
type Poller struct {
	kq      int
	changes []unix.Kevent_t
	events  [64]unix.Kevent_t
}

// NewPoller creates a new kqueue-backed Poller.
func NewPoller() (*Poller, error) {
	kq, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(kq)
	p := &Poller{
		kq:      kq,
		changes: make([]unix.Kevent_t, 0, 128),
	}
	initEv := []unix.Kevent_t{{
		Ident:  wakeIdent,
		Filter: unix.EVFILT_USER,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
	}}
	if _, err := unix.Kevent(kq, initEv, nil, nil); err != nil {
		_ = unix.Close(kq)
		return nil, err
	}
	return p, nil
}

func (p *Poller) queueEvent(fd int, filter int16, flags uint16) {
	p.changes = append(p.changes, unix.Kevent_t{
		Ident:  uint64(fd),
		Filter: filter,
		Flags:  flags,
	})
}

// QueueRead queues fd for EVFILT_READ readiness.
func (p *Poller) QueueRead(fd int) { p.queueEvent(fd, unix.EVFILT_READ, unix.EV_ADD|unix.EV_ENABLE) }

// QueueWrite queues fd for EVFILT_WRITE readiness.
func (p *Poller) QueueWrite(fd int) { p.queueEvent(fd, unix.EVFILT_WRITE, unix.EV_ADD|unix.EV_ENABLE) }

func (p *Poller) dropPending(fd int) bool {
	if len(p.changes) == 0 {
		return false
	}
	target := uint64(fd)
	w := 0
	dropped := false
	for _, ev := range p.changes {
		if ev.Ident == target {
			dropped = true
			continue
		}
		p.changes[w] = ev
		w++
	}
	if dropped {
		p.changes = p.changes[:w]
	}
	return dropped
}

func (p *Poller) cancelPendingPair(fd int, delFilter, addFilter int16) bool {
	n := len(p.changes)
	if n < 2 {
		return false
	}
	target := uint64(fd)
	addIdx := -1
	for i := n - 1; i >= 0; i-- {
		ev := &p.changes[i]
		if ev.Ident != target {
			continue
		}
		if addIdx < 0 {
			if ev.Filter != addFilter || ev.Flags&(unix.EV_ADD|unix.EV_ENABLE) != (unix.EV_ADD|unix.EV_ENABLE) {
				return false
			}
			addIdx = i
			continue
		}
		if ev.Filter != delFilter || ev.Flags != unix.EV_DELETE {
			return false
		}
		w := i
		for j := i + 1; j < n; j++ {
			if j == addIdx {
				continue
			}
			p.changes[w] = p.changes[j]
			w++
		}
		p.changes = p.changes[:w]
		return true
	}
	return false
}

func (p *Poller) transition(fd int, prev, want, other ArmState, otherFilter, wantFilter int16) {
	if prev == want {
		return
	}
	if prev == other && p.cancelPendingPair(fd, wantFilter, otherFilter) {
		return
	}
	if prev == other {
		p.queueEvent(fd, otherFilter, unix.EV_DELETE)
	}
	p.queueEvent(fd, wantFilter, unix.EV_ADD|unix.EV_ENABLE)
}

// TransitionToWrite switches fd from prev to write readiness.
func (p *Poller) TransitionToWrite(fd int, prev ArmState) {
	p.transition(fd, prev, ArmWrite, ArmRead, unix.EVFILT_READ, unix.EVFILT_WRITE)
}

// TransitionToRead switches fd from prev to read readiness.
func (p *Poller) TransitionToRead(fd int, prev ArmState) {
	p.transition(fd, prev, ArmRead, ArmWrite, unix.EVFILT_WRITE, unix.EVFILT_READ)
}

// DeleteSync immediately removes fd from kqueue and clears pending changes.
func (p *Poller) DeleteSync(fd int, armed ArmState) {
	if p.dropPending(fd) {
		dels := [2]unix.Kevent_t{
			{Ident: uint64(fd), Filter: unix.EVFILT_READ, Flags: unix.EV_DELETE},
			{Ident: uint64(fd), Filter: unix.EVFILT_WRITE, Flags: unix.EV_DELETE},
		}
		_, _ = unix.Kevent(p.kq, dels[:], nil, nil)
		return
	}
	var filter int16
	switch armed {
	case ArmRead:
		filter = unix.EVFILT_READ
	case ArmWrite:
		filter = unix.EVFILT_WRITE
	default:
		return
	}
	del := [1]unix.Kevent_t{{Ident: uint64(fd), Filter: filter, Flags: unix.EV_DELETE}}
	_, _ = unix.Kevent(p.kq, del[:], nil, nil)
}

// Wake triggers EVFILT_USER to interrupt Wait. Safe from any goroutine.
func (p *Poller) Wake() {
	ev := [1]unix.Kevent_t{{
		Ident:  wakeIdent,
		Filter: unix.EVFILT_USER,
		Fflags: unix.NOTE_TRIGGER,
	}}
	_, _ = unix.Kevent(p.kq, ev[:], nil, nil)
}

// Wait flushes queued changes and blocks up to timeoutMS ms (-1 indefinite).
func (p *Poller) Wait(timeoutMS int) (int, error) {
	var ts *unix.Timespec
	if timeoutMS == 0 {
		ts = &zeroTimespec
	} else if timeoutMS > 0 {
		t := unix.NsecToTimespec(int64(timeoutMS) * 1e6)
		ts = &t
	}
	var changes []unix.Kevent_t
	if len(p.changes) > 0 {
		changes = p.changes
	}
	n, err := unix.Kevent(p.kq, changes, p.events[:], ts)
	if len(p.changes) > 0 {
		p.changes = p.changes[:0]
	}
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
	if ev.Filter == unix.EVFILT_USER {
		return 0, EventWake
	}
	fd = int(ev.Ident)
	if ev.Flags&unix.EV_ERROR != 0 {
		return fd, EventClose
	}
	if ev.Filter == unix.EVFILT_WRITE {
		return fd, EventWrite
	}
	if ev.Filter == unix.EVFILT_READ {
		return fd, EventRead
	}
	return fd, EventClose
}

// Close closes the kqueue descriptor.
func (p *Poller) Close() error { return unix.Close(p.kq) }
