//go:build windows

package sandbox

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// OpenWrite opens path for writing under the guard's rules and verifies the
// object actually opened: the handle is opened with FILE_FLAG_OPEN_REPARSE_POINT
// so a symlink or junction swapped in after CheckWrite is seen (and refused)
// instead of followed, and the handle's final path must still be inside the
// workspace and outside yy's own data folder. The handle stays open, so the
// write that follows goes to the very file that was checked. The file is not
// truncated and is positioned at its start.
func (g Guard) OpenWrite(path string, perm os.FileMode, create bool) (*os.File, error) {
	abs, err := g.CheckWrite(path)
	if err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return nil, err
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	attrs := uint32(windows.FILE_ATTRIBUTE_NORMAL | windows.FILE_FLAG_OPEN_REPARSE_POINT)
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, share, nil,
		windows.OPEN_EXISTING, attrs, 0)
	created := false
	if err != nil && create && errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		h, err = windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE, share, nil,
			windows.CREATE_NEW, attrs, 0)
		created = err == nil
		if errors.Is(err, windows.ERROR_FILE_EXISTS) {
			h, err = windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, share, nil,
				windows.OPEN_EXISTING, attrs, 0)
		}
	}
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: abs, Err: err}
	}
	if verr := g.checkHandle(abs, h); verr != nil {
		if created {
			// Remove the empty file this call just made; the handle-based
			// disposition cannot hit another file if the name is swapped.
			del := byte(1)
			_ = windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &del, 1)
		}
		_ = windows.CloseHandle(h)
		return nil, verr
	}
	return os.NewFile(uintptr(h), abs), nil
}

// checkHandle verifies that the open handle is not a reparse point and that
// its real path is still within the guard's boundary.
func (g Guard) checkHandle(abs string, h windows.Handle) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return &Denied{Path: abs, Root: g.root(), Mode: g.Mode}
	}
	final, err := finalPath(h)
	if err != nil {
		return err
	}
	if yyOwnedWrite(final) {
		return &Protected{Path: final}
	}
	if g.Mode == WorkspaceWrite {
		root := g.root()
		realRoot, err := resolveReal(root)
		if err != nil || !within(realRoot, final) {
			return &Denied{Path: final, Root: root, Mode: g.Mode}
		}
	}
	return nil
}

// finalPath is the real path of an open handle, without the \\?\ prefix.
func finalPath(h windows.Handle) (string, error) {
	buf := make([]uint16, 1024)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return trimLongPrefix(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}

// trimLongPrefix removes the \\?\ prefix GetFinalPathNameByHandle adds.
func trimLongPrefix(p string) string {
	if len(p) >= 8 && p[:8] == `\\?\UNC\` {
		return `\\` + p[8:]
	}
	if len(p) >= 4 && p[:4] == `\\?\` {
		return p[4:]
	}
	return p
}
