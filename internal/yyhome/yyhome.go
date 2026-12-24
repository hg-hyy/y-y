// Package yyhome locates the person's yy folder: %USERPROFILE%\.yy on
// Windows, ~/.yy elsewhere. It holds everything yy keeps for the person:
// AGENTS.md, skills/, commands/, config.json, models.json, and the runtime
// data (sessions/, exports/, file-history/, memory/, logs/).
//
// When yy itself runs at low integrity on Windows (a sandboxed launcher
// starts its children with a low-integrity token), Windows refuses writes to
// the normal folder. Dir then returns a low-integrity profile under
// %USERPROFILE%\AppData\LocalLow\yy, seeded with the person's settings, and
// StateDir returns the same folder so the audit trail and the other state
// stay writable.
package yyhome

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// lowActive tells whether the low-integrity profile is in use. It is a
// variable so tests can turn the profile on without a low-integrity token.
var lowActive = LowIntegrity

// lowSeedOnce guards the one-time copy of the settings into the low profile.
var lowSeedOnce sync.Once

// Dir returns the person's yy folder.
func Dir() (string, error) {
	if lowActive() {
		return lowDir()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".yy"), nil
}

// StateDir returns the folder for yy's per-machine state: the audit key,
// anchor and lock, the seal key, session locks and the native cache. It is
// <user cache dir>/yy (%LOCALAPPDATA%\yy on Windows), or the low profile
// folder when yy runs at low integrity.
func StateDir() (string, error) {
	if lowActive() {
		return lowDir()
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "yy"), nil
}

// ForceNormalProfile makes Dir and StateDir ignore the low-integrity profile
// until the returned restore function is called. Tools that run with their
// own isolated profile (the eval runner) use it so they behave the same
// whether or not they were started from a low-integrity shell.
func ForceNormalProfile() (restore func()) {
	prev := lowActive
	lowActive = func() bool { return false }
	return func() { lowActive = prev }
}

// lowDir returns the low-integrity profile folder, making it and copying the
// settings from ~/.yy the first time.
func lowDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "AppData", "LocalLow", "yy")
	lowSeedOnce.Do(func() { seedLowProfile(filepath.Join(home, ".yy"), dir) })
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// lowSeedDirs are the folders of ~/.yy copied into the low profile: the
// person's own settings and instructions. Chats, snapshots and the default
// workspace are not copied: their stored paths point at the normal folder,
// which a low-integrity process cannot write.
var lowSeedDirs = map[string]bool{
	"skills":   true,
	"commands": true,
	"memory":   true,
	"memories": true,
}

// seedLowProfile copies the person's settings files (config.json, hooks.json
// with their .sig sidecars, approvals, standing rules, models, auth,
// AGENTS.md and the like) and lowSeedDirs from the normal folder into the low
// profile. The audit trail is not copied: the low profile starts its own.
// The seal key is copied too, so the .sig sidecars seeded with the settings
// still verify under the low profile's own state folder (DPAPI opens the same
// account's key at low integrity); otherwise every seeded signature would
// fail and hooks and config would silently fall back to defaults.
func seedLowProfile(realDir, lowDir string) {
	if err := os.MkdirAll(lowDir, 0o700); err != nil {
		return
	}
	entries, err := os.ReadDir(realDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		src := filepath.Join(realDir, name)
		dst := filepath.Join(lowDir, name)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		if e.IsDir() {
			if lowSeedDirs[name] {
				_ = copyTree(src, dst)
			}
			continue
		}
		if !e.Type().IsRegular() || strings.HasPrefix(name, "audit.jsonl") {
			continue
		}
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(dst, data, 0o600)
		}
	}
	seedSealKey(lowDir)
}

// seedSealKey copies the normal state folder's seal.key into the low profile
// when it has none yet, so signatures made under the normal profile verify
// there too.
func seedSealKey(lowDir string) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return
	}
	src := filepath.Join(cache, "yy", "seal.key")
	dst := filepath.Join(lowDir, "seal.key")
	if _, err := os.Lstat(dst); err == nil {
		return
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return
	}
	_ = os.WriteFile(dst, data, 0o600)
}

// Path returns the file with name in the person's yy folder.
func Path(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// LegacyPath returns where name used to live: <user config dir>/yy/name.
func LegacyPath(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "yy", name), nil
}

// Resolve returns the path of name in the person's yy folder. When the file
// is not there yet but still sits at the old location (<user config
// dir>/yy/name), it is moved over first. A missing file is not an error: the
// new path is returned.
func Resolve(name string) (string, error) {
	path, err := Path(name)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	old, err := LegacyPath(name)
	if err != nil {
		return path, nil
	}
	data, err := os.ReadFile(old)
	if err != nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, nil
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return path, nil
	}
	_ = os.Remove(old)
	// A sidecar signature (.sig) moves with its file, so a signed config
	// still verifies after the move.
	if sig, err := os.ReadFile(old + ".sig"); err == nil {
		if os.WriteFile(path+".sig", sig, 0o600) == nil {
			_ = os.Remove(old + ".sig")
		}
	}
	return path, nil
}

// ResolveDir returns the folder name in the person's yy folder, making it
// when missing. When the folder is not there yet but still sits at the old
// location (<user config dir>/yy/name), the old folder is moved over first.
// A folder that exists at both places is left as it is: nothing is merged
// or deleted behind the person's back.
func ResolveDir(name string) (string, error) {
	path, err := Path(name)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return path, nil
	}
	if old, err := LegacyPath(name); err == nil {
		if info, err := os.Stat(old); err == nil && info.IsDir() {
			moveDir(old, path)
		}
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return "", err
	}
	return path, nil
}

// moveDir moves src to dst, falling back to copying when a rename fails (on
// Windows, across drives). The old folder is removed once the copy is whole.
func moveDir(src, dst string) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return
	}
	if err := os.Rename(src, dst); err == nil {
		return
	}
	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return
	}
	_ = os.RemoveAll(src)
}

// copyTree copies the folder src to dst with each entry's mode kept.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}
