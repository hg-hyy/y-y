//go:build windows

package ossandbox

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// writableSpellings returns the cleaned folder and, when it is a link,
// junction or mount point, the real folder it leads to. filepath.EvalSymlinks
// does not follow junctions on Windows, so the final path is asked from a
// handle instead.
func writableSpellings(dir string) []string {
	clean := filepath.Clean(dir)
	out := []string{clean}
	if real := finalPath(clean); real != "" && !strings.EqualFold(real, clean) {
		out = append(out, real)
	}
	return out
}

// finalPath returns the path a folder handle really names, with the \\?\
// prefix removed, or "" when the folder cannot be opened.
func finalPath(dir string) string {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return ""
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 260)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return ""
		}
		if int(n) < len(buf) {
			path := windows.UTF16ToString(buf[:n])
			switch {
			case strings.HasPrefix(path, `\\?\UNC\`):
				path = `\\` + strings.TrimPrefix(path, `\\?\UNC\`)
			case strings.HasPrefix(path, `\\?\`):
				path = strings.TrimPrefix(path, `\\?\`)
			}
			return filepath.Clean(path)
		}
		buf = make([]uint16, n+1)
	}
}
