//go:build !windows

package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// LockInstance holds an exclusive lock for this data dir. A second Rum fails
// instead of writing jobs.json at the same time. The file must stay open.
func LockInstance(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "rum.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("Rum is already running")
	}
	return f, nil
}
