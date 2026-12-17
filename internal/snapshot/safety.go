// Safety checks for snapshot metadata: meta.json sits under the person's yy
// folder, which any shell can rewrite, so the root and file paths read from
// it are never trusted as they are. Everything an undo restores must stay
// inside the chat's workspace and outside yy's own data and ignored folders.
package snapshot

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"yy/internal/sandbox"
	"yy/internal/yyhome"
)

// validate checks a snapshot's metadata against the chat and workspace the
// caller asked to undo: the snapshot must belong to that chat, its root must
// be the workspace or a folder inside it, and its files must be plain
// relative paths outside ignored folders.
func (m Meta) validate(session, root string) error {
	if m.Session != session {
		return fmt.Errorf("snapshot turn %d belongs to another chat", m.Turn)
	}
	if !within(root, m.Root) {
		return fmt.Errorf("snapshot turn %d root %s is outside the workspace %s", m.Turn, m.Root, root)
	}
	if yyDataPath(m.Root) {
		return fmt.Errorf("snapshot turn %d root %s is yy's own data folder", m.Turn, m.Root)
	}
	for _, f := range m.Files {
		if !safeRel(f.Path) {
			return fmt.Errorf("snapshot turn %d has an unsafe file path %q", m.Turn, f.Path)
		}
		for _, part := range strings.Split(f.Path, "/") {
			if ignoredDirs[part] {
				return fmt.Errorf("snapshot turn %d touches ignored folder %s", m.Turn, f.Path)
			}
		}
		target := filepath.Join(m.Root, filepath.FromSlash(f.Path))
		if d := sandbox.NewRuleset(m.Root).DecideForMode(sandbox.WorkspaceWrite, sandbox.OpWrite, target); d.Verdict == sandbox.Deny {
			return fmt.Errorf("snapshot turn %d file %s is blocked by sandbox rule %s: %s", m.Turn, f.Path, d.RuleID, d.Reason)
		}
	}
	return nil
}

// within reports whether p is root itself or inside it, comparing absolute
// clean paths. filepath.Rel ignores case on Windows where the file system
// does.
func within(root, p string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(p) == "" {
		return false
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	pAbs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pAbs)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// yyDataPath reports whether p is inside yy's own data folder (~/.yy) and
// not inside one of the folders that are ordinary workspaces: the default
// workspace and the chats' worktrees.
func yyDataPath(p string) bool {
	home, err := yyhome.Dir()
	if err != nil || home == "" || !within(home, p) {
		return false
	}
	for _, ok := range []string{"workspace", "worktrees"} {
		if within(filepath.Join(home, ok), p) {
			return false
		}
	}
	return true
}

// safeRel reports whether p is a clean relative path with forward slashes
// that stays inside the folder it is joined to. Stored snapshot paths are
// always written that way; anything else in meta.json was not written by yy.
func safeRel(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || strings.Contains(p, ":") {
		return false
	}
	if runtime.GOOS == "windows" && strings.Contains(p, "\\") {
		return false
	}
	clean := path.Clean(p)
	if clean != p || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return false
	}
	return true
}

// isSymlink reports whether path itself is a symbolic link, so an undo
// never writes through a link to a file outside the workspace.
func isSymlink(p string) bool {
	info, err := os.Lstat(p)
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeSymlink != 0
}
