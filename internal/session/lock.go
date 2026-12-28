// A session folder is written by whoever runs the chat in it: the window and
// `yy -c` (or two headless runs) could otherwise overwrite each other's
// transcript.json and meta.json. A small lock file outside the folder holds
// an exclusive OS lock for as long as the chat is open in one process; a
// second process gets a clear error instead of corrupting the chat.
//
// The lock lives under the user's cache folder (%LOCALAPPDATA%\yy\locks),
// not beside the transcript: removing a chat's folder (or restoring it from
// the trash) cannot take the lock with it, and the lock file cannot be
// swapped for another one while it is held. Its name is the hash of the
// chat folder's real path in lower case, so a junction, a short path or a
// different letter case still names the same lock.
//
// Inside one process the lock is reference counted: a test that opens the
// same chat twice (as if restarting the window) shares the OS lock instead of
// blocking itself, and the OS handle closes when the last holder releases.
package session

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"yy/internal/yyhome"

	"yy/internal/filelock"
)

// ErrLocked is returned when another yy process holds the session's lock.
var ErrLocked = errors.New("this chat is open in another yy process")

// Lock is a handle to one session folder's exclusive lock. Releasing (or the
// process exiting) lets another process open the chat.
type Lock struct {
	key  string
	path string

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
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	key := lockKey(dir)
	procMu.Lock()
	defer procMu.Unlock()
	if held := procLocks[key]; held != nil {
		held.refs++
		return &Lock{key: key, path: held.path}, nil
	}
	path := lockFilePath(key)
	f, err := filelock.OpenLocked(path)
	if err != nil {
		if errors.Is(err, filelock.ErrLocked) {
			return nil, fmt.Errorf("%w: session %s (%v). Close it there first, or use another chat", ErrLocked, filepath.Base(dir), err)
		}
		return nil, err
	}
	procLocks[key] = &procLock{refs: 1, f: f, path: path}
	return &Lock{key: key, path: path}, nil
}

// Release drops this handle's hold on the lock; the OS lock closes when no
// handle in this process holds it any more. The lock file itself stays:
// removing it while another process may be about to open it would split the
// lock between two files.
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
	return filelock.Release(held.f)
}

// Path is the lock file's path, empty for a nil handle.
func (l *Lock) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// lockKey is the chat folder's real path in lower case: two spellings of the
// same folder (a junction, a short path, a different letter case) name one
// lock. The answer is kept per folder: resolving symlinks on Windows opens
// the path's components on every switch, while a folder's real path does not
// change under a running process.
func lockKey(dir string) string {
	if k, ok := lockKeys.Load(dir); ok {
		return k.(string)
	}
	key := dir
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	if real, err := filepath.EvalSymlinks(key); err == nil {
		key = real
	}
	key = filepath.Clean(key)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	lockKeys.Store(dir, key)
	return key
}

// lockKeys remembers each folder's lock key for the life of the process.
var lockKeys sync.Map

// locksDir is where the lock files live, outside every session folder.
func locksDir() string {
	if base, err := yyhome.StateDir(); err == nil && base != "" {
		return filepath.Join(base, "locks")
	}
	return filepath.Join(os.TempDir(), "yy-locks")
}

// lockFilePath names the lock file of one key.
func lockFilePath(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(locksDir(), hex.EncodeToString(sum[:16])+".lock")
}
