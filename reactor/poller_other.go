//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd

package reactor

import "errors"

// ErrUnsupported is returned on platforms without epoll or kqueue support.
var ErrUnsupported = errors.New("reactor: unsupported platform")

// Poller is a stub on platforms without epoll or kqueue.
type Poller struct{}

// NewPoller returns ErrUnsupported on unsupported platforms.
func NewPoller() (*Poller, error) { return nil, ErrUnsupported }

func (*Poller) QueueRead(int)                   {}
func (*Poller) QueueWrite(int)                  {}
func (*Poller) TransitionToWrite(int, ArmState) {}
func (*Poller) TransitionToRead(int, ArmState)  {}
func (*Poller) DeleteSync(int, ArmState)        {}
func (*Poller) Wake()                           {}
func (*Poller) Wait(int) (int, error)           { return 0, ErrUnsupported }
func (*Poller) EventAt(int) (int, EventKind)    { return 0, EventClose }
func (*Poller) Close() error                    { return nil }
