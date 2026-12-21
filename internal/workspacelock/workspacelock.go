// Package workspacelock gives one chat at a time the right to write a
// workspace folder. Two chats in the same project (or two chats without a
// project, both in the default workspace) would otherwise run their tools at
// the same time and overwrite each other's files, and /undo in one could
// delete files the other created. A turn holds this lock for its whole run,
// so a second chat in the same folder is told another chat is running there;
// a chat with its own git worktree has its own folder and its own lock.
//
// The lock is an exclusive OS lock on a file under the user's state folder
// (%LOCALAPPDATA%\yy\locks), named by the hash of the folder's real path in
// lower case, like the chat folder lock in internal/session. Unlike that
// lock it is not reference counted inside one process: a second chat in the
// same process must be refused too, which is the point.
package workspacelock

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"yy/internal/filelock"
	"yy/internal/yyhome"
)

// ErrBusy is returned when another chat holds the workspace's lock.
var ErrBusy = errors.New("another chat is running in this folder")

// Lock is a handle to one workspace folder's lock. Releasing it (or the
// process exiting) lets another chat take the folder again.
type Lock struct {
	root string
	f    *os.File
	path string
}

// Acquire takes the workspace lock for root without waiting. It fails with
// ErrBusy when another chat, in this process or another one, already holds
// it.
func Acquire(root string) (*Lock, error) {
	key := lockKey(root)
	if key == "" {
		return nil, errors.New("no workspace folder to lock")
	}
	path := lockFilePath(key)
	f, err := filelock.OpenLocked(path)
	if err != nil {
		if errors.Is(err, filelock.ErrLocked) {
			return nil, fmt.Errorf("%w: %s", ErrBusy, root)
		}
		return nil, err
	}
	return &Lock{root: root, f: f, path: path}, nil
}

// Release lets the lock go; another chat can take the workspace again.
func (l *Lock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	return filelock.Release(f)
}

// Root is the folder the lock guards, empty for a nil handle.
func (l *Lock) Root() string {
	if l == nil {
		return ""
	}
	return l.root
}

// lockKey is the folder's real path in lower case: two spellings of the
// same folder (a junction, a short path, a different letter case) name one
// lock.
func lockKey(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	key := root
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
	return key
}

// locksDir is where the lock files live, outside every workspace folder.
func locksDir() string {
	if base, err := yyhome.StateDir(); err == nil && base != "" {
		return filepath.Join(base, "locks")
	}
	return filepath.Join(os.TempDir(), "yy-locks")
}

// lockFilePath names the lock file of one workspace key. The "ws-" prefix
// and the "workspace:" domain keep it apart from the chat folder locks that
// share the same folder.
func lockFilePath(key string) string {
	sum := sha256.Sum256([]byte("workspace:" + key))
	return filepath.Join(locksDir(), "ws-"+hex.EncodeToString(sum[:16])+".lock")
}
