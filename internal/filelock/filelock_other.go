//go:build !windows

package filelock

import (
	"errors"
	"os"
	"syscall"
)

// lock takes an exclusive flock on f, waiting for it to free up unless try
// is set.
func lock(f *os.File, try bool) error {
	how := syscall.LOCK_EX
	if try {
		how |= syscall.LOCK_NB
	}
	err := syscall.Flock(int(f.Fd()), how)
	if err != nil && try && errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLocked
	}
	return err
}

func unlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
