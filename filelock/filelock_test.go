package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLockWriterAcceptsRecycledDescriptorOfADifferentFile(t *testing.T) {
	directory := t.TempDir()
	abandoned, err := os.Create(filepath.Join(directory, "abandoned"))
	if err != nil {
		t.Fatal(err)
	}
	if err := LockWriter(abandoned); err != nil {
		t.Fatal(err)
	}
	number := abandoned.Fd()
	if err := abandoned.Close(); err != nil {
		t.Fatal(err)
	}

	replacement, err := os.Create(filepath.Join(directory, "replacement"))
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if replacement.Fd() != number {
		t.Skipf("the runtime did not reuse descriptor %d, opened %d instead", number, replacement.Fd())
	}
	if err := LockWriter(replacement); err != nil {
		t.Fatalf("locking recycled descriptor %d failed: %v", number, err)
	}
	if err := UnlockWriter(replacement); err != nil {
		t.Fatal(err)
	}
}

func TestUnlockWriterDropsAnOwnerThatWasAlreadyClosed(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "collection"))
	if err != nil {
		t.Fatal(err)
	}
	if err := LockWriter(file); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := UnlockWriter(file); err != nil {
		t.Fatalf("unlock after caller closed the owner: %v", err)
	}
}

func TestLockWriterNilAndUnknownUnlock(t *testing.T) {
	if err := LockWriter(nil); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("LockWriter(nil) = %v, want %v", err, ErrInvalidFile)
	}
	if err := UnlockWriter(nil); err != nil {
		t.Fatalf("UnlockWriter(nil) = %v", err)
	}
	file, err := os.Create(filepath.Join(t.TempDir(), "unknown"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := UnlockWriter(file); err != nil {
		t.Fatalf("UnlockWriter(unknown) = %v", err)
	}
}

func TestLockWriterRefusesTheSameFileThroughAnyDescriptor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection")
	owner, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if err := LockWriter(owner); err != nil {
		t.Fatal(err)
	}
	defer UnlockWriter(owner)

	reopened, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := LockWriter(reopened); !errors.Is(err, ErrWriterLocked) {
		_ = UnlockWriter(reopened)
		t.Fatalf("a second open of the locked file returned %v, want %v",
			err, ErrWriterLocked)
	}
	if err := LockWriter(owner); !errors.Is(err, ErrWriterLocked) {
		t.Fatalf("relocking through the owning descriptor returned %v, want %v",
			err, ErrWriterLocked)
	}
}

func TestLockWriterReacquiresAfterUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collection")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for round := range 3 {
		if err := LockWriter(file); err != nil {
			t.Fatalf("round %d lock: %v", round, err)
		}
		if err := UnlockWriter(file); err != nil {
			t.Fatalf("round %d unlock: %v", round, err)
		}
	}
	other, err := os.Create(filepath.Join(t.TempDir(), "other"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := LockWriter(file); err != nil {
		t.Fatal(err)
	}
	defer UnlockWriter(file)
	if err := LockWriter(other); err != nil {
		t.Fatalf("locking an unrelated second file failed: %v", err)
	}
	if err := UnlockWriter(other); err != nil {
		t.Fatal(err)
	}
	if err := LockWriter(other); err != nil {
		t.Fatalf("relocking the second file after unlock failed: %v", err)
	}
	if err := UnlockWriter(other); err != nil {
		t.Fatal(err)
	}
}
