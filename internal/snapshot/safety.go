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

// checker validates snapshot metadata for one operation. The sandbox rules
// for a root are compiled once and reused across the turns and files of the
// operation: building a ruleset resolves every rule pattern on disk, so
// doing it per file made a chat's diff take seconds.
type checker struct {
	rules map[string]*sandbox.Ruleset
}

// ruleset is the sandbox rules for a snapshot root, built on first use.
func (c *checker) ruleset(root string) *sandbox.Ruleset {
	if rs, ok := c.rules[root]; ok {
		return rs
	}
	if c.rules == nil {
		c.rules = map[string]*sandbox.Ruleset{}
	}
	rs := sandbox.NewRuleset(root)
	c.rules[root] = rs
	return rs
}

// validate checks a snapshot's metadata against the chat and workspace the
// caller asked to undo: the snapshot must belong to that chat, its root must
// be the workspace or a folder inside it, and its files must be plain
// relative paths outside ignored folders.
func (c *checker) validate(m Meta, session, root string) error {
	if m.Session != session {
		return fmt.Errorf("snapshot turn %d belongs to another chat", m.Turn)
	}
	if !within(root, m.Root) {
		return fmt.Errorf("snapshot turn %d root %s is outside the workspace %s", m.Turn, m.Root, root)
	}
	if yyDataPath(m.Root) {
		return fmt.Errorf("snapshot turn %d root %s is yy's own data folder", m.Turn, m.Root)
	}
	rs := c.ruleset(m.Root)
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
		if d := rs.DecideForMode(sandbox.WorkspaceWrite, sandbox.OpWrite, target); d.Verdict == sandbox.Deny {
			return fmt.Errorf("snapshot turn %d file %s is blocked by sandbox rule %s: %s", m.Turn, f.Path, d.RuleID, d.Reason)
		}
	}
	return nil
}

// validate checks one snapshot's metadata on its own. Callers checking many
// snapshots share a checker so the ruleset is built once.
func (m Meta) validate(session, root string) error {
	return (&checker{}).validate(m, session, root)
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
// workspace, the per-chat workspaces and the chats' worktrees.
func yyDataPath(p string) bool {
	home, err := yyhome.Dir()
	if err != nil || home == "" || !within(home, p) {
		return false
	}
	for _, ok := range []string{"workspace", "chatspace", "workspaces", "worktrees"} {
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

// writeRestored writes want to target under root through the sandbox's
// handle-checked open, so a link or junction swapped into the workspace
// cannot redirect the write outside it. The parent folders are checked
// before they are made.
func writeRestored(root, target string, want []byte) error {
	g := sandbox.Guard{Mode: sandbox.WorkspaceWrite, Root: root}
	if _, err := g.CheckWrite(target); err != nil {
		return err
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := g.OpenWrite(target, 0o600, true)
	if err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.WriteAt(want, 0); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
