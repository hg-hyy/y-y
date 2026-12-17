//go:build !windows

package sandbox

import (
	"os"
)

// OpenWrite opens path for writing under the guard's rules and verifies the
// path still resolves inside the boundary after the open, so a link swapped
// in between the check and the open is refused. The handle stays open, so the
// write goes to the file that was checked. The file is not truncated and is
// positioned at its start.
func (g Guard) OpenWrite(path string, perm os.FileMode, create bool) (*os.File, error) {
	abs, err := g.CheckWrite(path)
	if err != nil {
		return nil, err
	}
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	f, err := os.OpenFile(abs, flags, perm)
	if err != nil {
		return nil, err
	}
	if yyOwnedWrite(abs) {
		_ = f.Close()
		return nil, &Protected{Path: abs}
	}
	if g.Mode == WorkspaceWrite {
		root := g.root()
		realRoot, rerr := resolveReal(root)
		realAbs, aerr := resolveReal(abs)
		if rerr != nil || aerr != nil || !within(realRoot, realAbs) {
			_ = f.Close()
			return nil, &Denied{Path: abs, Root: root, Mode: g.Mode}
		}
	}
	return f, nil
}
