// Package seal signs yy's own files with an HMAC-SHA256 key that lives
// outside ~/.yy, sealed with Windows DPAPI. A shell can rewrite files under
// ~/.yy, but without the key it cannot produce a signature yy accepts, so
// hooks.json, config.json and the chat metadata are only trusted when they
// carry a signature yy wrote.
package seal

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"yy/internal/dpapi"
	"yy/internal/filelock"
	"yy/internal/yyhome"
)

const (
	keyFileName  = "seal.key"
	lockFileName = "seal.lock"
	// SigSuffix is the sidecar file holding a file's signature: hooks.json
	// keeps its signature in hooks.json.sig.
	SigSuffix = ".sig"
)

// stateDir is %LOCALAPPDATA%\yy on Windows (os.UserCacheDir), outside the
// person's ~/.yy folder; at low integrity it is the low profile folder,
// which the process can write.
func stateDir() (string, error) {
	return yyhome.StateDir()
}

// Key returns the 32-byte HMAC key, creating and DPAPI-sealing it on first
// use. Copying the key file to another account does not yield a usable key.
//
// The unlocked key is kept in memory per state folder: every signed meta or
// config file would otherwise read the blob and unseal it through DPAPI
// again, which is the bulk of the cost of opening a chat's transcript. The
// cache is keyed by the key file's path, so a process that switches profiles
// (tests set LOCALAPPDATA per case) never reuses another folder's key.
func Key() ([]byte, error) {
	dir, err := stateDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, keyFileName)
	keyCacheMu.RLock()
	if k, ok := keyCache[path]; ok {
		keyCacheMu.RUnlock()
		return k, nil
	}
	keyCacheMu.RUnlock()
	if raw, err := os.ReadFile(path); err == nil {
		k, oerr := openKey(raw)
		if oerr != nil {
			return nil, oerr
		}
		return rememberKey(path, k), nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var key []byte
	err = filelock.With(filepath.Join(dir, lockFileName), func() error {
		if raw, err := os.ReadFile(path); err == nil {
			key, err = openKey(raw)
			return err
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return err
		}
		blob, err := dpapi.Protect(k)
		if err != nil {
			return err
		}
		if err := ensureDir(dir); err != nil {
			return err
		}
		if err := writeAtomic(path, blob, 0o600); err != nil {
			return err
		}
		key = k
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rememberKey(path, key), nil
}

var (
	keyCacheMu sync.RWMutex
	keyCache   = map[string][]byte{}
)

// rememberKey keeps the unlocked key for path and returns it.
func rememberKey(path string, k []byte) []byte {
	keyCacheMu.Lock()
	keyCache[path] = k
	keyCacheMu.Unlock()
	return k
}

func openKey(raw []byte) ([]byte, error) {
	key, err := dpapi.Unprotect(raw)
	if err != nil {
		return nil, fmt.Errorf("seal key cannot be unlocked: %w", err)
	}
	if len(key) != 32 {
		return nil, errors.New("seal key has the wrong length")
	}
	return key, nil
}

// Sign returns the hex HMAC-SHA256 of data under yy's seal key.
func Sign(data []byte) (string, error) {
	key, err := Key()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// Verify reports whether sig is the signature of data. A missing or malformed
// signature is false, never an error.
func Verify(data []byte, sig string) bool {
	sig = strings.TrimSpace(sig)
	if sig == "" {
		return false
	}
	want, err := Sign(data)
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(want))
}

// SigPath is the sidecar signature path of path.
func SigPath(path string) string { return path + SigSuffix }

// SignFile writes the signature of data beside path (path + ".sig").
func SignFile(path string, data []byte) error {
	sig, err := Sign(data)
	if err != nil {
		return err
	}
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	return writeAtomic(SigPath(path), []byte(sig+"\n"), 0o600)
}

// VerifyFile reports whether data matches the signature stored beside path.
func VerifyFile(path string, data []byte) bool {
	raw, err := os.ReadFile(SigPath(path))
	if err != nil {
		return false
	}
	return Verify(data, string(raw))
}

// RemoveFile removes path and its sidecar signature. A missing file is not an
// error.
func RemoveFile(path string) error {
	for _, p := range []string{path, SigPath(path)} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
			return err
		}
	}
	return nil
}

// writeAtomic writes data beside path and renames it over, so a crash leaves
// either the old file or the new one.
func writeAtomic(path string, data []byte, perm os.FileMode) error {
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
	if err := tmp.Sync(); err != nil {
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
