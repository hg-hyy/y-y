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
// tool runs commands as the current user with no filesystem sandbox.
package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
// root, through ".." or as an absolute path elsewhere, is denied.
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
	if g.Mode == WorkspaceWrite && !within(root, abs) {
		return "", &Denied{Path: abs, Root: root, Mode: g.Mode}
	}
	return abs, nil
}

// CheckWrite resolves path for writing and reports whether the write is allowed.
func (g Guard) CheckWrite(path string) (string, error) { return g.Resolve(path) }

// CheckRead resolves path for reading under the same boundary.
func (g Guard) CheckRead(path string) (string, error) { return g.Resolve(path) }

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
