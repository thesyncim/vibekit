//go:build !linux || (!amd64 && !arm64 && !riscv64 && !loong64)

package iouring

// Ring is unavailable on this platform. It retains the Linux method surface so
// portable callers compile without platform conditionals.
type Ring struct{}

// Open returns ErrUnavailable on unsupported platforms.
func Open(Config) (*Ring, error) { return nil, ErrUnavailable }

// OpenReactorRing returns ErrUnavailable on unsupported platforms.
func OpenReactorRing(Config) (*Ring, error) { return nil, ErrUnavailable }

func (*Ring) Features() Features { return Features{} }

func (*Ring) FD() int { return -1 }

func (*Ring) PendingCompletions() uint32 { return 0 }

func (*Ring) SubmissionCapacity() int { return 0 }

func (*Ring) VectorWriteCapacity() int { return 0 }

func (*Ring) RegisterFiles([]int) error { return ErrUnavailable }

func (*Ring) RegisterBuffers(int, int) error { return ErrUnavailable }

func (*Ring) Buffer(int) ([]byte, error) { return nil, ErrUnavailable }

func (*Ring) UseReadArena([]byte) error { return ErrUnavailable }

func (*Ring) PrepareWriteFixed(int, int, int, int64, uint64, bool) error {
	return ErrUnavailable
}

func (*Ring) PrepareWriteFixedDataSync(int, int, int, int64, uint64, bool, bool) error {
	return ErrUnavailable
}

func (*Ring) PrepareWriteVectorDataSync(
	int, []Write, int, []byte, int, uint64, bool, bool,
) (uint32, error) {
	return 0, ErrUnavailable
}

func (*Ring) PrepareWriteBytes(int, []byte, int64, uint64, bool) error {
	return ErrUnavailable
}

func (*Ring) PrepareReadArena(int, int, int, int64, uint64) error { return ErrUnavailable }

func (*Ring) PrepareSync(int, uint64, bool) error     { return ErrUnavailable }
func (*Ring) PrepareDataSync(int, uint64, bool) error { return ErrUnavailable }

func (*Ring) PreparePollAdd(int, uint32, bool, uint64) error { return ErrUnavailable }
func (*Ring) PreparePollRemove(uint64, uint64) error         { return ErrUnavailable }
func (*Ring) PrepareMsgRing(int, uint64, uint32, uint64) error {
	return ErrUnavailable
}
func (*Ring) PrepareTimeout(int64, uint64) error { return ErrUnavailable }

func (*Ring) SubmitAndWait(uint32) error { return ErrUnavailable }

func (*Ring) Available() uint32 { return 0 }

func (*Ring) Pop() (Completion, bool, error) { return Completion{}, false, ErrUnavailable }

func (*Ring) PopBatch(uint32) ([]Completion, error) { return nil, ErrUnavailable }

func (*Ring) Close() error { return nil }

func (*Ring) CloseFDForIdleMultishot() error { return nil }

func (*Ring) OpenWakeEventFD() (int, error) { return -1, ErrUnavailable }

func (*Ring) SignalWakeEventFD(int) {}

func (*Ring) DrainWakeEventFD(int) {}

func (*Ring) CloseWakeEventFD(int) {}
