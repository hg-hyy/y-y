// A session folder is written by whoever runs the chat in it: the window and
// `yy -c` (or two headless runs) could otherwise overwrite each other's
// transcript.json and meta.json. A small lock file beside the transcript holds
// an exclusive OS lock for as long as the chat is open in one process; a
// second process gets a clear error instead of corrupting the chat.
//
// Inside one process the lock is reference counted: a test that opens the
// same chat twice (as if restarting the window) shares the OS lock instead of
// blocking itself, and the OS handle closes when the last holder releases.
package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ErrLocked is returned when another yy process holds the session's lock.
var ErrLocked = errors.New("this chat is open in another yy process")

// Lock is a handle to one session folder's exclusive lock. Releasing (or the
// process exiting) lets another process open the chat.
type Lock struct {
	key string

	mu       sync.Mutex
	released bool
}

type procLock struct {
	refs int
	f    *os.File
	path string
}

var (
	procMu    sync.Mutex
	procLocks = map[string]*procLock{}
)

// Acquire opens an exclusive, non-blocking lock on the session folder dir.
// It fails with ErrLocked when another process already holds it.
func Acquire(dir string) (*Lock, error) {
	if dir == "" {
		return nil, errors.New("no session folder to lock")
	}
	key := dir
	if abs, err := filepath.Abs(dir); err == nil {
		key = abs
	}
	procMu.Lock()
	defer procMu.Unlock()
	if held := procLocks[key]; held != nil {
		held.refs++
		return &Lock{key: key}, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: session %s (%v). Close it there first, or use another chat", ErrLocked, filepath.Base(dir), err)
	}
	procLocks[key] = &procLock{refs: 1, f: f, path: path}
	return &Lock{key: key}, nil
}

// Release drops this handle's hold on the lock; the OS lock closes when no
// handle in this process holds it any more. The lock file itself stays:
// removing it while another process may be about to open it would split the
// lock between two inodes.
func (l *Lock) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	if l.released {
		l.mu.Unlock()
		return nil
	}
	l.released = true
	l.mu.Unlock()
	procMu.Lock()
	held := procLocks[l.key]
	if held == nil {
		procMu.Unlock()
		return nil
	}
	held.refs--
	if held.refs > 0 {
		procMu.Unlock()
		return nil
	}
	delete(procLocks, l.key)
	procMu.Unlock()
	_ = unlockFile(held.f)
	return held.f.Close()
}

// Path is the lock file's path.
func (l *Lock) Path() string {
	if l == nil || l.key == "" {
		return filepath.Join(l.key, ".lock")
	}
	return filepath.Join(l.key, ".lock")
}
