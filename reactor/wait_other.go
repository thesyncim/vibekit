//go:build !darwin && !freebsd && !netbsd && !openbsd && !linux

package reactor

import (
	"os"
	"time"
)

// Waiter is a stub on platforms without Unix epoll/kqueue support.
type Waiter struct{}

// AdoptWaiter does not take ownership on unsupported platforms.
func AdoptWaiter(int) (*Waiter, error)               { return nil, os.ErrInvalid }
func (*Waiter) ReadDeadline() time.Time              { return time.Time{} }
func (*Waiter) Close() error                         { return nil }
func (*Waiter) Read([]byte, time.Time) (int, error)  { return 0, os.ErrInvalid }
func (*Waiter) Write([]byte, time.Time) (int, error) { return 0, os.ErrInvalid }
