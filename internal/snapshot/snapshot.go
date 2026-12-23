// Package snapshot keeps a copy of a chat's workspace before each turn, so
// /undo can put the folder back the way it was even after a shell command
// changed files the file tools never touched. The copies live under
// %USERPROFILE%\.yy\snapshots\<session>\turn-NNNN\, apart from the project
// itself.
package snapshot

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"yy/internal/sandbox"
	"yy/internal/yyhome"
)

const (
	// MaxFileBytes is the largest file a snapshot keeps. A workspace with a
	// bigger file is left to the file history instead of copied in part.
	MaxFileBytes = 2 << 20
	// MaxFiles bounds how many files one snapshot copies.
	MaxFiles = 2000
	// MaxTotalBytes bounds how much one snapshot copies.
	MaxTotalBytes = 64 << 20
	// KeepTurns is the default number of turn snapshots a chat keeps; older
	// ones are dropped when a new one is taken. The store can keep a
	// different number with WithKeep (the security page setting).
	KeepTurns = 20
)

// ignoredDirs are folder names a snapshot never enters and an undo never
// touches: version control, dependency trees and SSH keys that are not the
// person's work, and yy's own data folder.
var ignoredDirs = map[string]bool{
	".git":         true,
	".yy":          true,
	".ssh":         true,
	"node_modules": true,
	".hg":          true,
	".svn":         true,
}

// generatedDirs are dependency and cache folders a snapshot skips like
// ignoredDirs: tools recreate them and they are not the person's work.
// Unlike ignoredDirs they stay accepted in metadata written before they
// were skipped, so old snapshots keep working; undo and turn diffs leave
// their files alone.
var generatedDirs = map[string]bool{
	".npm":             true,
	".npm-cache":       true,
	".yarn":            true,
	".pnpm-store":      true,
	".cache":           true,
	".parcel-cache":    true,
	".turbo":           true,
	".next":            true,
	".nuxt":            true,
	".svelte-kit":      true,
	".angular":         true,
	".vite":            true,
	".venv":            true,
	"venv":             true,
	"__pycache__":      true,
	".pytest_cache":    true,
	".mypy_cache":      true,
	".ruff_cache":      true,
	".tox":             true,
	".gradle":          true,
	".dart_tool":       true,
	"bower_components": true,
}

// skippedDir reports whether a folder is left out of snapshots and turn
// diffs: an ignored folder, a known dependency or cache folder, or a hidden
// folder named like a cache (".npm-cache", ".yarn-cache", ".pnpm-store").
func skippedDir(name string) bool {
	if ignoredDirs[name] || generatedDirs[name] {
		return true
	}
	return strings.HasPrefix(name, ".") &&
		(strings.Contains(name, "cache") || strings.HasSuffix(name, "-store"))
}

// skippedRel reports whether a snapshot-relative path lies inside a
// skipped folder.
func skippedRel(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if skippedDir(part) {
			return true
		}
	}
	return false
}

// File is one file a snapshot holds: its path relative to the workspace root
// with forward slashes, its size, and the sha256 of its contents so a later
// snapshot can tell what a turn changed without reading every file again.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Hash string `json:"hash,omitempty"`
}

// Meta is what a snapshot recorded before a turn: the chat and turn it
// belongs to, the workspace root, the files, and whether an undo used it.
// Attempt counts retries of the same turn (a failed or stopped turn keeps its
// number): the first try is 0, a retry gets its own folder beside it so it
// never overwrites the picture taken before the failed try.
type Meta struct {
	Session string    `json:"session"`
	Turn    int       `json:"turn"`
	Attempt int       `json:"attempt,omitempty"`
	Root    string    `json:"root"`
	At      time.Time `json:"at"`
	Files   []File    `json:"files"`
	Undone  bool      `json:"undone,omitempty"`
	// Sig is the HMAC yy writes over the meta; a snapshot whose signature
	// does not verify is skipped.
	Sig string `json:"sig,omitempty"`
}

// UndoResult is what one snapshot undo changed: the turn it took back and the
// files put back the way they were before it. Restored keeps every touched
// path for callers that list them together; Removed names the files the
// snapshot did not know, which the undo moved out of the workspace into
// TrashDir instead of deleting, so the undo message can say where they went.
type UndoResult struct {
	Turn     int
	Root     string
	Restored []string
	Removed  []string
	// TrashDir is where unknown files were moved; empty when none were.
	TrashDir string
}

// Store keeps turn snapshots under Dir, one folder per chat and turn. Keep is
// how many snapshots a chat keeps; zero uses KeepTurns.
type Store struct {
	Dir  string
	Keep int
}

// New keeps snapshots under dir.
func New(dir string) *Store { return &Store{Dir: dir} }

// DefaultDir is where yy keeps turn snapshots: %USERPROFILE%\.yy\snapshots.
func DefaultDir() string {
	dir, err := yyhome.ResolveDir("snapshots")
	if err != nil {
		return ""
	}
	return dir
}

// trashRoot is where an undo moves files the snapshot did not know:
// undo-trash beside the snapshots folder, i.e. %USERPROFILE%\.yy\undo-trash.
// A file that was not created by the turn is moved there instead of deleted,
// so the person can still get it back by hand.
func (s *Store) trashRoot() string {
	return filepath.Join(filepath.Dir(s.Dir), "undo-trash")
}

// trashDirFor is the trash folder of one snapshot attempt:
// undo-trash/<session>/turn-NNNN[-aNN].
func (s *Store) trashDirFor(m Meta) string {
	return filepath.Join(s.trashRoot(), m.Session, attemptName(m.Turn, m.Attempt))
}

// Take copies the workspace at root before the turn runs. It fails without
// writing a partial snapshot when the workspace holds a file too large or too
// many files to copy, so an undo never works from a half picture. A failed
// copy records a skip marker for the turn so /undo refuses to walk past it.
func (s *Store) Take(session string, turn int, root string) (Meta, error) {
	if s == nil || s.Dir == "" {
		return Meta{}, errors.New("no snapshot folder")
	}
	if session == "" || turn <= 0 {
		return Meta{}, errors.New("a snapshot needs a chat and a turn")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Meta{}, err
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return Meta{}, err
	}
	if !info.IsDir() {
		return Meta{}, fmt.Errorf("%s is not a folder", absRoot)
	}
	dir, attempt, err := s.newTurnDir(session, turn)
	if err != nil {
		_ = s.recordSkip(session, turn, 0, absRoot, err.Error())
		return Meta{}, err
	}
	fail := func(err error) (Meta, error) {
		_ = s.recordSkip(session, turn, attempt, absRoot, err.Error())
		return Meta{}, err
	}
	files, err := listWorkspace(absRoot)
	if err != nil {
		return fail(err)
	}
	filesDir := filepath.Join(dir, "files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return fail(err)
	}
	meta := Meta{Session: session, Turn: turn, Attempt: attempt, Root: absRoot, At: time.Now(), Files: files}
	cleanup := func() { _ = os.RemoveAll(dir) }
	for i := range files {
		src := filepath.Join(absRoot, filepath.FromSlash(files[i].Path))
		dst := filepath.Join(filesDir, filepath.FromSlash(files[i].Path))
		hash, err := copyFile(src, dst)
		if err != nil {
			cleanup()
			return fail(err)
		}
		files[i].Hash = hash
	}
	// Meta last: a folder with meta.json is a complete snapshot.
	if err := writeMeta(dir, meta); err != nil {
		cleanup()
		return fail(err)
	}
	s.prune(session)
	return meta, nil
}

// maxAttempts bounds retries of one turn kept side by side.
const maxAttempts = 20

// newTurnDir picks a folder for the next snapshot of a turn without replacing
// an earlier attempt: the first try is turn-NNNN, a retry turn-NNNN-aNN. An
// interrupted earlier attempt (a folder with no meta.json or stray files) is
// moved off the plain name first so it is never overwritten either.
func (s *Store) newTurnDir(session string, turn int) (string, int, error) {
	for attempt := 0; attempt < maxAttempts; attempt++ {
		dir := s.attemptDir(session, turn, attempt)
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return dir, attempt, nil
		} else if err != nil {
			return "", 0, err
		}
	}
	return "", 0, fmt.Errorf("turn %d already has %d snapshot attempts", turn, maxAttempts)
}

// attemptDir is the folder of one attempt: turn-0001 for the first try,
// turn-0001-a02 for the second, and so on.
func (s *Store) attemptDir(session string, turn, attempt int) string {
	return filepath.Join(s.Dir, session, attemptName(turn, attempt))
}

// attemptName is the folder name of one snapshot attempt: turn-0001 for the
// first try, turn-0001-a02 for the second, and so on.
func attemptName(turn, attempt int) string {
	base := fmt.Sprintf("turn-%04d", turn)
	if attempt <= 0 {
		return base
	}
	return fmt.Sprintf("%s-a%02d", base, attempt+1)
}

// parseTurnDir reads a snapshot folder name, returning the turn and whether
// it is a retry.
func parseTurnDir(name string) (turn int, attempt int, ok bool) {
	if !strings.HasPrefix(name, "turn-") {
		return 0, 0, false
	}
	rest := strings.TrimPrefix(name, "turn-")
	if i := strings.Index(rest, "-a"); i >= 0 {
		n, err1 := strconv.Atoi(rest[:i])
		a, err2 := strconv.Atoi(rest[i+2:])
		if err1 != nil || err2 != nil || n <= 0 || a <= 1 {
			return 0, 0, false
		}
		return n, a - 1, true
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		return 0, 0, false
	}
	return n, 0, true
}

// List returns the snapshots of a chat, oldest turn and attempt first.
func (s *Store) List(session string) []Meta {
	if s == nil || s.Dir == "" || session == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(s.Dir, session))
	if err != nil {
		return nil
	}
	var out []Meta
	for _, de := range entries {
		if !de.IsDir() || !strings.HasPrefix(de.Name(), "turn-") {
			continue
		}
		meta, err := readMeta(filepath.Join(s.Dir, session, de.Name()))
		if err != nil {
			continue
		}
		out = append(out, meta)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Turn != out[j].Turn {
			return out[i].Turn < out[j].Turn
		}
		return out[i].Attempt < out[j].Attempt
	})
	return out
}

// UndoLast puts the workspace back the way it was before the chat's newest
// snapshot turn that changed anything, and marks that snapshot undone so a
// second undo goes to the turn before it. Turns whose files are already as the
// snapshot left them are skipped and marked undone too. Root is the chat's
// current workspace: metadata whose root or file paths fall outside it is
// skipped, because meta.json is writable by any shell and not trusted. It
// reports false when the chat has no snapshot left to undo.
func (s *Store) UndoLast(session, root string) (UndoResult, bool, error) {
	return s.UndoLastFor(session, root, 0)
}

// UndoLastFor is UndoLast with the chat's newest turn number. When that turn
// has no snapshot, or a newer turn than the snapshot being restored was
// skipped, the undo is refused with *UndoRefused: restoring the older
// snapshot would delete files the newer turn created and cannot put back.
// currentTurn zero skips the newest-turn check; skip markers still apply.
func (s *Store) UndoLastFor(session, root string, currentTurn int) (UndoResult, bool, error) {
	if s == nil || s.Dir == "" || session == "" {
		return UndoResult{}, false, nil
	}
	metas := s.List(session)
	if len(metas) == 0 {
		return UndoResult{}, false, nil
	}
	if currentTurn > 0 {
		newest := metas[len(metas)-1].Turn
		if newest < currentTurn {
			return UndoResult{}, false, &UndoRefused{
				Turn: newest, Gap: currentTurn, Reason: s.skipReason(session, currentTurn), Stale: true,
			}
		}
	}
	var chk checker
	for i := len(metas) - 1; i >= 0; i-- {
		m := metas[i]
		if m.Undone || chk.validate(m, session, root) != nil {
			continue
		}
		if k, blocked := s.skipAfter(session, m.Turn, m.Attempt); blocked {
			return UndoResult{}, false, &UndoRefused{Turn: m.Turn, Gap: k.Turn, Reason: k.Reason}
		}
		if other, blocked := s.otherChatAfter(session, m); blocked {
			return UndoResult{}, false, &UndoRefused{Turn: m.Turn, Other: other.Session, OtherTurn: other.Turn}
		}
		info, err := os.Stat(m.Root)
		if err != nil || !info.IsDir() {
			continue
		}
		restored, removed, trashDir, err := s.restore(m)
		if err != nil {
			return UndoResult{Turn: m.Turn, Root: m.Root, Removed: removed, TrashDir: trashDir}, true, err
		}
		m.Undone = true
		if err := writeMeta(s.attemptDir(session, m.Turn, m.Attempt), m); err != nil {
			return UndoResult{Turn: m.Turn, Root: m.Root, Removed: removed, TrashDir: trashDir}, true, err
		}
		if len(restored) == 0 {
			continue
		}
		return UndoResult{Turn: m.Turn, Root: m.Root, Restored: restored, Removed: removed, TrashDir: trashDir}, true, nil
	}
	return UndoResult{}, false, nil
}

// restore makes the workspace match the snapshot: files the snapshot does not
// know are moved to the undo trash, files it changed or deleted are put back.
// It returns the paths it touched, relative to the root with forward slashes,
// the subset it moved out because the snapshot did not know them, and the
// trash folder that holds them (empty when nothing was moved).
func (s *Store) restore(m Meta) ([]string, []string, string, error) {
	dir := s.attemptDir(m.Session, m.Turn, m.Attempt)
	filesDir := filepath.Join(dir, "files")
	known := make(map[string]bool, len(m.Files))
	for _, f := range m.Files {
		if skippedRel(f.Path) {
			continue
		}
		known[f.Path] = true
	}
	current, err := listCurrent(m.Root)
	if err != nil {
		return nil, nil, "", err
	}
	var touched []string
	var removed []string
	trashDir := s.trashDirFor(m)
	// Files the snapshot does not know may have been created by the turn or
	// by the person while it ran: move them out instead of deleting them.
	rs := sandbox.NewRuleset(m.Root)
	for _, rel := range current {
		if known[rel] {
			continue
		}
		p := filepath.Join(m.Root, filepath.FromSlash(rel))
		if d := rs.DecideForMode(sandbox.WorkspaceWrite, sandbox.OpDelete, p); d.Verdict == sandbox.Deny {
			return touched, removed, trashDir, fmt.Errorf("snapshot turn %d cannot remove %s: sandbox rule %s: %s", m.Turn, rel, d.RuleID, d.Reason)
		}
		if err := moveToTrash(p, filepath.Join(trashDir, filepath.FromSlash(rel))); err != nil {
			return touched, removed, trashDir, err
		}
		removeEmptyParents(filepath.Dir(p), m.Root)
		touched = append(touched, rel)
		removed = append(removed, rel)
	}
	// Files the snapshot knows are put back when missing or different.
	for _, f := range m.Files {
		if skippedRel(f.Path) {
			continue
		}
		saved := filepath.Join(filesDir, filepath.FromSlash(f.Path))
		want, err := os.ReadFile(saved)
		if err != nil {
			return touched, removed, trashDir, fmt.Errorf("snapshot turn %d is missing %s: %w", m.Turn, f.Path, err)
		}
		target := filepath.Join(m.Root, filepath.FromSlash(f.Path))
		if isSymlink(target) {
			return touched, removed, trashDir, fmt.Errorf("snapshot turn %d: %s is a symbolic link", m.Turn, f.Path)
		}
		have, err := os.ReadFile(target)
		if err == nil && bytes.Equal(have, want) {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return touched, removed, trashDir, err
		}
		if err := writeRestored(m.Root, target, want); err != nil {
			return touched, removed, trashDir, err
		}
		touched = append(touched, f.Path)
	}
	sort.Strings(touched)
	sort.Strings(removed)
	if len(removed) == 0 {
		trashDir = ""
	}
	return touched, removed, trashDir, nil
}

// moveToTrash moves a file out of the workspace into the undo trash, keeping
// its relative path. A rename is tried first; across drives it falls back to
// copying then removing. An existing destination gets a numeric suffix so an
// earlier trashed file is never overwritten.
func moveToTrash(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	target := dst
	for i := 2; ; i++ {
		_, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
		if i > 1000 {
			return fmt.Errorf("undo trash has too many copies of %s", filepath.Base(dst))
		}
		target = fmt.Sprintf("%s-%d", dst, i)
	}
	if err := os.Rename(src, target); err == nil {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return err
	}
	return os.Remove(src)
}
