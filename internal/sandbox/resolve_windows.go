//go:build windows

package sandbox

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// resolveReal follows every link and directory junction to the path the
// filesystem would really touch. On Windows filepath.EvalSymlinks does not
// resolve directory junctions reliably (it can return the junction path
// itself, and fails on a new child under it), so the existing path is opened
// through a handle and the kernel reports the final path after following all
// reparse points. A path that does not exist yet resolves its deepest existing
// ancestor and appends the rest. A dangling link resolves its target.
func resolveReal(path string) (string, error) {
	clean := filepath.Clean(path)
	var tail []string
	cur := clean
	for {
		real, err := realPathOf(cur)
		if err == nil {
			return joinRealTail(real, tail), nil
		}
		// cur exists but could not be opened/resolved: a dangling link
		// resolves its target, anything else fails closed.
		if _, lerr := os.Lstat(cur); lerr == nil {
			if target, rerr := os.Readlink(cur); rerr == nil {
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(cur), target)
				}
				real, rerr := resolveReal(filepath.Clean(target))
				if rerr != nil {
					return "", rerr
				}
				return joinRealTail(real, tail), nil
			}
			return "", err
		}
		// cur does not exist: walk up to the deepest existing ancestor.
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
	}
}

func joinRealTail(real string, tail []string) string {
	if len(tail) == 0 {
		return real
	}
	parts := append([]string{real}, tail...)
	return filepath.Join(parts...)
}

// realPathOf opens path without FILE_FLAG_OPEN_REPARSE_POINT so the kernel
// follows every symlink and junction, then returns the handle's final path.
func realPathOf(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	h, err := windows.CreateFile(p, 0, share, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	final, err := finalPath(h)
	if err != nil {
		return "", err
	}
	return filepath.Clean(final), nil
}
