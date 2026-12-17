// Package yyhome locates the person's yy folder: %USERPROFILE%\.yy on
// Windows, ~/.yy elsewhere. It holds everything yy keeps for the person:
// AGENTS.md, skills/, commands/, config.json, models.json, and the runtime
// data (sessions/, exports/, file-history/, memory/, logs/).
package yyhome

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Dir returns the person's yy folder.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".yy"), nil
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
