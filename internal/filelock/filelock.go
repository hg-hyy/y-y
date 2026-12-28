// Package filelock gives an exclusive lock shared by every process that
// opens the same lock file. The operating system drops the lock when the
// handle closes, including when a process exits or crashes.
package filelock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ErrLocked is returned by Try when another handle holds the lock.
var ErrLocked = errors.New("file is locked by another process")

// Lock waits until it holds the exclusive lock on f.
func Lock(f *os.File) error { return lock(f, false) }

// Try takes the exclusive lock on f without waiting and returns ErrLocked
// when another handle holds it.
func Try(f *os.File) error { return lock(f, true) }

// Unlock releases the lock on f.
func Unlock(f *os.File) error { return unlock(f) }

// With opens (or makes) path, holds its exclusive lock while fn runs and
// releases it afterwards. The lock file is kept: removing it while another
// process waits would let two processes lock different files.
func With(path string, fn func() error) error {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := openLockFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := Lock(f); err != nil {
		return err
	}
	defer Unlock(f)
	return fn()
}

// OpenLocked opens (or makes) path and takes its exclusive lock without
// waiting, returning ErrLocked when another handle holds it. The caller keeps
// the returned file and lets it go with Release. The lock file is opened
// without delete sharing, so another process cannot remove or rename it while
// the lock is held.
func OpenLocked(path string) (*os.File, error) {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	f, err := openLockFile(path)
	if err != nil {
		return nil, err
	}
	if err := Try(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// Release unlocks f and closes it, letting another process take the lock.
func Release(f *os.File) error {
	if f == nil {
		return nil
	}
	_ = Unlock(f)
	return f.Close()
}

// openLockFile opens the lock file, making it the first time. A lock file
// that already exists is opened read-only: LockFileEx and flock take the
// exclusive lock on a read handle just the same, and on Windows opening a
// file for writing costs milliseconds where a read-only open costs
// microseconds (a scanner looks at every file opened for writing). Creating
// the file is the only time a write handle is needed.
func openLockFile(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err == nil {
		return f, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	// Another process may be creating the same lock file at once, which
	// Windows can report as access denied for a moment: retry briefly.
	for attempt := 0; attempt < 5; attempt++ {
		f, err = os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrPermission) {
			return nil, err
		}
		time.Sleep(time.Duration(attempt+1) * 5 * time.Millisecond)
	}
	return nil, err
}

// ensureDir makes dir, tolerating a concurrent creator: on Windows a second
// MkdirAll for the same folder can briefly report access denied while the
// first one is still making it.
func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
			return err
		}
	}
	return nil
}
