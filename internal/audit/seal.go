// The parts of the audit trail that live outside ~/.yy: the HMAC key (sealed
// with DPAPI), the outside anchor and the cross-process lock. Keeping them
// in %LOCALAPPDATA%\yy means replacing or trimming audit.jsonl alone
// disagrees with what yy last wrote here.
package audit

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"yy/internal/dpapi"
	"yy/internal/filelock"
	"yy/internal/yyhome"
)

const (
	keyFileName    = "audit.key"
	anchorFileName = "audit.anchor"
	lockFileName   = "audit.lock"
)

// appendMu serializes appends inside one process; the lock file does the
// same across processes.
var appendMu sync.Mutex

// stateDir is %LOCALAPPDATA%\yy on Windows (os.UserCacheDir), outside the
// person's ~/.yy folder; at low integrity it is the low profile folder,
// which the process can write.
func stateDir() (string, error) {
	return yyhome.StateDir()
}

// withLock runs fn holding the audit lock shared by every yy process.
func withLock(fn func() error) error {
	dir, err := stateDir()
	if err != nil {
		return err
	}
	return filelock.With(filepath.Join(dir, lockFileName), fn)
}

// ensureDir makes dir, tolerating a concurrent creator (see filelock.With).
func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
			return err
		}
	}
	return nil
}

// loadOrCreateKey returns the 32-byte HMAC key. A missing key is made and
// stored DPAPI-sealed (0600), so copying the key file alone does not let
// another account recompute the chain.
func loadOrCreateKey() ([]byte, error) {
	dir, err := stateDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, keyFileName)
	if raw, err := os.ReadFile(path); err == nil {
		return openKey(raw)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	blob, err := dpapi.Protect(key)
	if err != nil {
		return nil, err
	}
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(path, blob, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// loadKey reads the existing HMAC key without making one.
func loadKey() ([]byte, error) {
	dir, err := stateDir()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, keyFileName))
	if err != nil {
		return nil, err
	}
	return openKey(raw)
}

func openKey(raw []byte) ([]byte, error) {
	key, err := dpapi.Unprotect(raw)
	if err != nil {
		return nil, fmt.Errorf("audit key cannot be unlocked: %w", err)
	}
	if len(key) != 32 {
		return nil, errors.New("audit key has the wrong length")
	}
	return key, nil
}

// anchor is the outside copy of the trail's last line.
type anchor struct {
	Seq  int    `json:"seq"`
	Hash string `json:"hash"`
}

func anchorPath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, anchorFileName), nil
}

func readAnchor() (anchor, bool, error) {
	path, err := anchorPath()
	if err != nil {
		return anchor{}, false, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return anchor{}, false, nil
	}
	if err != nil {
		return anchor{}, false, err
	}
	var a anchor
	if err := json.Unmarshal(raw, &a); err != nil {
		return anchor{}, false, fmt.Errorf("audit anchor is unreadable: %w", err)
	}
	return a, true, nil
}

func writeAnchor(a anchor) error {
	path, err := anchorPath()
	if err != nil {
		return err
	}
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o600)
}

// writeFileAtomic writes data beside path and renames it over, so a crash
// leaves either the old file or the new one.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, perm)
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
