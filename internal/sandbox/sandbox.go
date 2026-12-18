// Package sandbox decides which folders yy's file tools may touch.
//
// It is the write-side pre-check: the real risk is not the model writing to a
// system folder on purpose, but a path that walks out of the workspace through
// ".." or an absolute path. The check runs before any file is created or
// changed, so a refused write leaves nothing behind.
//
// Reads follow the same boundary by default. The mode comes from the config
// (workspace_write by default, off or danger_full_access when chosen); unsafe
// mode always turns it off. This package guards the file tools only: the bash
// tool is guarded by the OS-level sandbox (internal/ossandbox) where the
// platform implements one (Windows), and runs as the current user elsewhere.
package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/yyhome"
)

// Mode is how far the file sandbox reaches.
type Mode int

const (
	// Off turns the sandbox off: what unsafe mode gets.
	Off Mode = iota
	// WorkspaceWrite lets tools write only inside the workspace folder; the default.
	WorkspaceWrite
	// DangerFullAccess lets tools write anywhere on the computer.
	DangerFullAccess
)

// Modes are the three modes, in the order a menu would list them.
var Modes = []Mode{Off, WorkspaceWrite, DangerFullAccess}

// String is the mode's config spelling.
func (m Mode) String() string {
	switch m {
	case Off:
		return "off"
	case DangerFullAccess:
		return "danger_full_access"
	default:
		return "workspace_write"
	}
}

// ParseMode reads a mode name; anything unknown is the default workspace_write.
func ParseMode(s string) Mode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off", "none", "disabled":
		return Off
	case "danger_full_access", "danger-full-access", "danger", "full":
		return DangerFullAccess
	default:
		return WorkspaceWrite
	}
}

// Guard checks paths against one workspace folder.
type Guard struct {
	Mode Mode
	// Root is the workspace folder: relative paths resolve under it, and
	// workspace_write allows nothing outside it. Empty means the process's
	// current folder.
	Root string
}

// Denied is returned when a path falls outside the workspace.
type Denied struct {
	Path string
	Root string
	Mode Mode
}

func (e *Denied) Error() string {
	return fmt.Sprintf("path %s is outside the workspace %s (sandbox %s)", e.Path, e.Root, e.Mode)
}

// Protected is returned when a write targets yy's own data folder (~/.yy)
// outside its workspace folders. Config, hooks, approvals, auth and the
// session store belong to the person, never to a tool, in every mode: a tool
// that could rewrite them would leave a backdoor that runs on the next start.
type Protected struct {
	Path string
}

func (e *Protected) Error() string {
	return fmt.Sprintf("path %s is in yy's own data folder (~/.yy), which tools may not write", e.Path)
}

func (g Guard) root() string {
	if g.Root != "" {
		return filepath.Clean(g.Root)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// Resolve turns a path into the absolute path to use: relative paths resolve
// under the workspace root. In workspace_write mode a path that escapes the
// root, through "..", as an absolute path elsewhere, or through a symlink or
// directory junction pointing outside, is denied.
func (g Guard) Resolve(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("the path is empty")
	}
	root := g.root()
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, abs)
	}
	abs = filepath.Clean(abs)
	if g.Mode == WorkspaceWrite {
		if !within(root, abs) {
			return "", &Denied{Path: abs, Root: root, Mode: g.Mode}
		}
		// A link inside the workspace can still reach outside it: judge the
		// target the filesystem will really touch. The root is resolved too,
		// so a workspace that lives under a linked folder stays usable.
		realRoot, rerr := resolveReal(root)
		realAbs, aerr := resolveReal(abs)
		if rerr != nil || aerr != nil || !within(realRoot, realAbs) {
			return "", &Denied{Path: abs, Root: root, Mode: g.Mode}
		}
	}
	return abs, nil
}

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

// CheckWrite resolves path for writing and reports whether the write is
// allowed. Besides the mode's boundary, yy's own data folder (~/.yy) is
// refused in every mode, including off and danger_full_access; the workspace
// and worktrees folders under it stay writable.
func (g Guard) CheckWrite(path string) (string, error) {
	abs, err := g.Resolve(path)
	if err != nil {
		return "", err
	}
	if yyOwnedWrite(abs) {
		return "", &Protected{Path: abs}
	}
	if d := g.rules().DecideForMode(g.Mode, OpWrite, abs); d.Verdict == Deny {
		return "", &RuleDenied{Decision: d}
	}
	return abs, nil
}

// rules builds the path rules for this guard's workspace.
func (g Guard) rules() *Ruleset { return NewRuleset(g.root()) }

// yyOwnedWrite reports whether path is inside ~/.yy but outside the workspace
// and worktrees folders under it. Both the path as written and the path the
// filesystem would really touch are judged, so a link or junction pointing at
// ~/.yy is caught too.
func yyOwnedWrite(path string) bool {
	dir, err := yyhome.Dir()
	if err != nil || dir == "" {
		return false
	}
	realDir, err := resolveReal(dir)
	if err != nil {
		realDir = dir
	}
	realPath, err := resolveReal(path)
	if err != nil {
		realPath = path
	}
	for _, candidate := range []string{path, realPath} {
		if !within(dir, candidate) && !within(realDir, candidate) {
			continue
		}
		if yyWorkspacePath(dir, realDir, candidate) {
			continue
		}
		return true
	}
	return false
}

// yyWorkspacePath reports whether candidate lies under the workspace or
// worktrees folder of ~/.yy, where tools may write as in any other folder.
func yyWorkspacePath(dir, realDir, candidate string) bool {
	for _, base := range []string{dir, realDir} {
		for _, name := range []string{"workspace", "worktrees"} {
			if within(filepath.Join(base, name), candidate) {
				return true
			}
		}
	}
	return false
}

// CheckRead resolves path for reading under the same boundary, and refuses
// paths the floor rules protect (SSH keys, credential folders, yy's own data
// folder) even when the boundary is off or full access.
func (g Guard) CheckRead(path string) (string, error) {
	abs, err := g.Resolve(path)
	if err != nil {
		return "", err
	}
	if d := g.rules().DecideForMode(g.Mode, OpRead, abs); d.Verdict == Deny {
		return "", &RuleDenied{Decision: d}
	}
	return abs, nil
}

// within reports whether path is root or lies under it. filepath.Rel compares
// case-insensitively on Windows, where paths are.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
