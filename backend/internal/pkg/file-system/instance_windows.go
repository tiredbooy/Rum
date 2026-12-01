//go:build windows

package filesystem

import "os"

// LockInstance is a no-op on Windows in this build. The desktop app is one process.
func LockInstance(dir string) (*os.File, error) {
	return nil, nil
}
