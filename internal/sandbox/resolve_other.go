//go:build !windows

package sandbox

import (
	"errors"
	"os"
	"path/filepath"
)

// resolveReal follows links to the path the filesystem would really touch.
// A path that does not exist yet resolves its deepest existing ancestor and
// appends the rest, so a write through a new name under a linked folder is
// judged by that folder's real target. A dangling symlink resolves its target.
func resolveReal(path string) (string, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real, nil
	}
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		target, lerr := os.Readlink(path)
		if lerr != nil {
			return "", lerr
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		return resolveReal(filepath.Clean(target))
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err == nil {
		// It exists but cannot be resolved: treat it as an escape.
		return "", errors.New("the path could not be resolved")
	}
	dir := filepath.Dir(path)
	if dir == path {
		return "", err
	}
	parent, perr := resolveReal(dir)
	if perr != nil {
		return "", perr
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}
