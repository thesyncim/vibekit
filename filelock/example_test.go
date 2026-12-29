package filelock_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thesyncim/vibekit/filelock"
)

func ExampleLockWriter() {
	dir, err := os.MkdirTemp("", "filelock-example-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "store.page")
	f1, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f1.Close()

	if err := filelock.LockWriter(f1); err != nil {
		panic(err)
	}
	f2, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		panic(err)
	}
	defer f2.Close()

	fmt.Println("second locked:", errors.Is(filelock.LockWriter(f2), filelock.ErrWriterLocked))
	_ = filelock.UnlockWriter(f1)
	fmt.Println("after unlock:", filelock.LockWriter(f2) == nil)
	_ = filelock.UnlockWriter(f2)
	// Output:
	// second locked: true
	// after unlock: true
}
