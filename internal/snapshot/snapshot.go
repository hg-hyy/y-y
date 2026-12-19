// Package snapshot keeps a copy of a chat's workspace before each turn, so
// /undo can put the folder back the way it was even after a shell command
// changed files the file tools never touched. The copies live under
// %USERPROFILE%\.yy\snapshots\<session>\turn-NNNN\, apart from the project
// itself.
package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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
// files put back the way they were before it, including files removed because
// the turn created them.
type UndoResult struct {
	Turn     int
	Root     string
	Restored []string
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

// Take copies the workspace at root before the turn runs. It fails without
// writing a partial snapshot when the workspace holds a file too large or too
// many files to copy, so an undo never works from a half picture.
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
	files, err := listWorkspace(absRoot)
	if err != nil {
		return Meta{}, err
	}
	dir, attempt, err := s.newTurnDir(session, turn)
	if err != nil {
		return Meta{}, err
	}
	filesDir := filepath.Join(dir, "files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return Meta{}, err
	}
	meta := Meta{Session: session, Turn: turn, Attempt: attempt, Root: absRoot, At: time.Now(), Files: files}
	cleanup := func() { _ = os.RemoveAll(dir) }
	for i := range files {
		src := filepath.Join(absRoot, filepath.FromSlash(files[i].Path))
		dst := filepath.Join(filesDir, filepath.FromSlash(files[i].Path))
		hash, err := copyFile(src, dst)
		if err != nil {
			cleanup()
			return Meta{}, err
		}
		files[i].Hash = hash
	}
	// Meta last: a folder with meta.json is a complete snapshot.
	if err := writeMeta(dir, meta); err != nil {
		cleanup()
		return Meta{}, err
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
	base := filepath.Join(s.Dir, session, fmt.Sprintf("turn-%04d", turn))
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
	if s == nil || s.Dir == "" || session == "" {
		return UndoResult{}, false, nil
	}
	metas := s.List(session)
	var chk checker
	for i := len(metas) - 1; i >= 0; i-- {
		m := metas[i]
		if m.Undone || chk.validate(m, session, root) != nil {
			continue
		}
		info, err := os.Stat(m.Root)
		if err != nil || !info.IsDir() {
			continue
		}
		restored, err := s.restore(m)
		if err != nil {
			return UndoResult{Turn: m.Turn, Root: m.Root}, true, err
		}
		m.Undone = true
		if err := writeMeta(s.attemptDir(session, m.Turn, m.Attempt), m); err != nil {
			return UndoResult{Turn: m.Turn, Root: m.Root}, true, err
		}
		if len(restored) == 0 {
			continue
		}
		return UndoResult{Turn: m.Turn, Root: m.Root, Restored: restored}, true, nil
	}
	return UndoResult{}, false, nil
}

// restore makes the workspace match the snapshot: files the turn created are
// removed, files it changed or deleted are put back. It returns the paths it
// touched, relative to the root with forward slashes.
func (s *Store) restore(m Meta) ([]string, error) {
	dir := s.attemptDir(m.Session, m.Turn, m.Attempt)
	filesDir := filepath.Join(dir, "files")
	known := make(map[string]bool, len(m.Files))
	for _, f := range m.Files {
		known[f.Path] = true
	}
	current, err := listCurrent(m.Root)
	if err != nil {
		return nil, err
	}
	var touched []string
	// Files the snapshot does not know were created after it: remove them.
	rs := sandbox.NewRuleset(m.Root)
	for _, rel := range current {
		if known[rel] {
			continue
		}
		p := filepath.Join(m.Root, filepath.FromSlash(rel))
		if d := rs.DecideForMode(sandbox.WorkspaceWrite, sandbox.OpDelete, p); d.Verdict == sandbox.Deny {
			return touched, fmt.Errorf("snapshot turn %d cannot remove %s: sandbox rule %s: %s", m.Turn, rel, d.RuleID, d.Reason)
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return touched, err
		}
		removeEmptyParents(filepath.Dir(p), m.Root)
		touched = append(touched, rel)
	}
	// Files the snapshot knows are put back when missing or different.
	for _, f := range m.Files {
		saved := filepath.Join(filesDir, filepath.FromSlash(f.Path))
		want, err := os.ReadFile(saved)
		if err != nil {
			return touched, fmt.Errorf("snapshot turn %d is missing %s: %w", m.Turn, f.Path, err)
		}
		target := filepath.Join(m.Root, filepath.FromSlash(f.Path))
		if isSymlink(target) {
			return touched, fmt.Errorf("snapshot turn %d: %s is a symbolic link", m.Turn, f.Path)
		}
		have, err := os.ReadFile(target)
		if err == nil && bytes.Equal(have, want) {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return touched, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return touched, err
		}
		if err := os.WriteFile(target, want, 0o600); err != nil {
			return touched, err
		}
		touched = append(touched, f.Path)
	}
	sort.Strings(touched)
	return touched, nil
}

// listWorkspace lists the files a snapshot copies, refusing workspaces too
// big to copy whole.
func listWorkspace(root string) ([]File, error) {
	var files []File
	var total int64
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && ignoredDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if info.Size() > MaxFileBytes {
			return fmt.Errorf("%s is larger than %d bytes", rel, MaxFileBytes)
		}
		total += info.Size()
		if total > MaxTotalBytes {
			return fmt.Errorf("the workspace is larger than %d bytes", MaxTotalBytes)
		}
		files = append(files, File{Path: filepath.ToSlash(rel), Size: info.Size()})
		if len(files) > MaxFiles {
			return fmt.Errorf("the workspace has more than %d files", MaxFiles)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// listCurrent lists the workspace files as they are now, with the same folder
// ignores as a snapshot. It has no size limit: an undo has to see files the
// turn created however big they are.
func listCurrent(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && ignoredDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// prune drops the oldest turn snapshots of a chat beyond the store's keep
// count (KeepTurns when unset). Attempts of one turn count as separate
// folders: only the newest entries stay, whatever turn they belong to.
func (s *Store) prune(session string) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, session))
	if err != nil {
		return
	}
	type turnEntry struct {
		turn    int
		attempt int
		path    string
	}
	var turns []turnEntry
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		n, a, ok := parseTurnDir(de.Name())
		if !ok {
			continue
		}
		turns = append(turns, turnEntry{turn: n, attempt: a, path: filepath.Join(s.Dir, session, de.Name())})
	}
	sort.Slice(turns, func(i, j int) bool {
		if turns[i].turn != turns[j].turn {
			return turns[i].turn < turns[j].turn
		}
		return turns[i].attempt < turns[j].attempt
	})
	keep := s.keepTurns()
	for len(turns) > keep {
		_ = os.RemoveAll(turns[0].path)
		turns = turns[1:]
	}
}

// copyFile copies src to dst and returns the sha256 of what it copied.
func copyFile(src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return "", err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// removeEmptyParents removes folders left empty by a removed file, stopping
// at root.
func removeEmptyParents(dir, root string) {
	dir = filepath.Clean(dir)
	root = filepath.Clean(root)
	for dir != root && strings.HasPrefix(dir, root) {
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}
