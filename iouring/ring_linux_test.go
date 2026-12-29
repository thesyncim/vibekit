//go:build linux && (amd64 || arm64 || riscv64 || loong64)

package iouring

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestUAPILayout(t *testing.T) {
	if got := unsafe.Sizeof(ioUringParams{}); got != 120 {
		t.Fatalf("io_uring_params size = %d, want 120", got)
	}
	if got := unsafe.Offsetof(ioUringParams{}.SQOffsets); got != 40 {
		t.Fatalf("io_uring_params.sq_off = %d, want 40", got)
	}
	if got := unsafe.Offsetof(ioUringParams{}.CQOffsets); got != 80 {
		t.Fatalf("io_uring_params.cq_off = %d, want 80", got)
	}
	if got := unsafe.Sizeof(ioUringSQE{}); got != 64 {
		t.Fatalf("io_uring_sqe size = %d, want 64", got)
	}
	if got := unsafe.Offsetof(ioUringSQE{}.UserData); got != 32 {
		t.Fatalf("io_uring_sqe.user_data = %d, want 32", got)
	}
	if got := unsafe.Sizeof(ioUringCQE{}); got != 16 {
		t.Fatalf("io_uring_cqe size = %d, want 16", got)
	}
}

func TestNormalizeEntries(t *testing.T) {
	for _, tc := range []struct {
		in, want uint32
	}{
		{0, 256},
		{1, 1},
		{2, 2},
		{3, 4},
		{7, 8},
		{256, 256},
		{32768, 32768},
	} {
		got, err := normalizeEntries(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("normalizeEntries(%d) = (%d, %v), want (%d, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := normalizeEntries(32769); err == nil {
		t.Fatal("expected error for entries > max")
	}
}

func TestFixedWriteAndDataSync(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ring, file := newFixedTestRing(t)
	defer func() {
		if err := ring.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	page, err := ring.Buffer(0)
	if err != nil {
		t.Fatal(err)
	}
	root, err := ring.Buffer(1)
	if err != nil {
		t.Fatal(err)
	}
	wantPage := []byte("immutable-data-page")
	wantRoot := []byte("alternate-root")
	copy(page, wantPage)
	copy(root, wantRoot)
	pageOffset := int64(syscall.Getpagesize())
	if err := ring.PrepareWriteFixed(0, 0, len(wantPage), pageOffset, 41, true); err != nil {
		t.Fatal(err)
	}
	if _, err := ring.Buffer(0); !errors.Is(err, ErrBufferBusy) {
		t.Fatalf("in-flight Buffer error = %v, want %v", err, ErrBufferBusy)
	}
	if err := ring.PrepareDataSync(0, 42, true); err != nil {
		t.Fatal(err)
	}
	if err := ring.PrepareWriteFixed(0, 1, len(wantRoot), 0, 43, true); err != nil {
		t.Fatal(err)
	}
	if err := ring.PrepareDataSync(0, 44, false); err != nil {
		t.Fatal(err)
	}
	if err := ring.SubmitAndWait(4); err != nil {
		t.Fatal(err)
	}
	for i, userData := range []uint64{41, 42, 43, 44} {
		completion, ok, err := ring.Pop()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("completion %d missing", i)
		}
		if completion.UserData != userData {
			t.Fatalf("completion %d user data = %d, want %d", i, completion.UserData, userData)
		}
		if err := completion.Err(); err != nil {
			t.Fatalf("completion %d: %v", i, err)
		}
	}
	if ring.Available() != 0 {
		t.Fatalf("available = %d, want 0", ring.Available())
	}
	gotPage := make([]byte, len(wantPage))
	if _, err := file.ReadAt(gotPage, pageOffset); err != nil {
		t.Fatal(err)
	}
	if string(gotPage) != string(wantPage) {
		t.Fatalf("page = %q, want %q", gotPage, wantPage)
	}
	gotRoot := make([]byte, len(wantRoot))
	if _, err := file.ReadAt(gotRoot, 0); err != nil {
		t.Fatal(err)
	}
	if string(gotRoot) != string(wantRoot) {
		t.Fatalf("root = %q, want %q", gotRoot, wantRoot)
	}
}

func TestArenaReadBatch(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ring, err := Open(Config{Entries: 8, SingleIssuer: true})
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := ring.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	if !ring.Features().AsyncRead {
		t.Skip("kernel does not support IORING_OP_READ")
	}
	file, err := os.CreateTemp(t.TempDir(), "ring-arena-read-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pageSize := os.Getpagesize()
	first := []byte("first-arena-page")
	second := []byte("second-arena-page")
	if _, err := file.WriteAt(first, int64(pageSize)); err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteAt(second, int64(2*pageSize)); err != nil {
		t.Fatal(err)
	}
	if err := ring.RegisterFiles([]int{int(file.Fd())}); err != nil {
		if errors.Is(err, syscall.ENOMEM) || errors.Is(err, syscall.EPERM) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	arena, err := defaultAllocateArena(2 * pageSize)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := ring.Close(); err != nil {
			t.Errorf("Close before arena release: %v", err)
		}
		if err := defaultReleaseArena(arena); err != nil {
			t.Errorf("release arena: %v", err)
		}
	}()
	if err := ring.UseReadArena(arena); err != nil {
		t.Fatal(err)
	}
	if err := ring.PrepareReadArena(0, 0, len(first), int64(pageSize), 41); err != nil {
		t.Fatal(err)
	}
	if err := ring.PrepareReadArena(0, pageSize, len(second), int64(2*pageSize), 42); err != nil {
		t.Fatal(err)
	}
	if err := ring.SubmitAndWait(2); err != nil {
		t.Fatal(err)
	}
	var seen [2]bool
	for range 2 {
		completion, ok, err := ring.Pop()
		if err != nil || !ok {
			t.Fatalf("Pop = (%+v,%v,%v)", completion, ok, err)
		}
		if err := completion.Err(); err != nil {
			t.Fatal(err)
		}
		switch completion.UserData {
		case 41:
			seen[0] = true
		case 42:
			seen[1] = true
		default:
			t.Fatalf("unexpected user data %d", completion.UserData)
		}
	}
	if !seen[0] || !seen[1] {
		t.Fatalf("missing completion: %+v", seen)
	}
	if string(arena[:len(first)]) != string(first) {
		t.Fatalf("first read = %q, want %q", arena[:len(first)], first)
	}
	if string(arena[pageSize:pageSize+len(second)]) != string(second) {
		t.Fatalf("second read = %q, want %q", arena[pageSize:pageSize+len(second)], second)
	}
}

func TestReactorMsgRingAndTimeout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	dst, err := OpenReactorRing(Config{Entries: 8, SingleIssuer: true})
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if !dst.Features().Timeout {
		t.Skip("IORING_OP_TIMEOUT unsupported")
	}
	if err := dst.PrepareTimeout(1_000_000, 99); err != nil {
		t.Fatal(err)
	}
	if err := dst.SubmitAndWait(1); err != nil {
		t.Fatal(err)
	}
	c, ok, err := dst.Pop()
	if err != nil || !ok || c.UserData != 99 {
		t.Fatalf("timeout Pop = (%+v,%v,%v)", c, ok, err)
	}
}

func newFixedTestRing(t *testing.T) (*Ring, *os.File) {
	t.Helper()
	ring, err := Open(Config{Entries: 8, SingleIssuer: true})
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "ring")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if err := ring.RegisterFiles([]int{int(file.Fd())}); err != nil {
		if errors.Is(err, syscall.ENOMEM) || errors.Is(err, syscall.EPERM) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if err := ring.RegisterBuffers(2, syscall.Getpagesize()); err != nil {
		if errors.Is(err, syscall.ENOMEM) || errors.Is(err, syscall.EPERM) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	return ring, file
}
