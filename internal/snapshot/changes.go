// Turn diffs: what each turn changed in the workspace, read from the
// snapshots taken before turns. The file history only knows the files the
// file tools saved, while snapshots also see files a shell command, an SSH
// file transfer or an MCP tool changed.
package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"yy/internal/yyignore"
)

// Diff is one file a turn changed, as the turn's snapshots show it: the
// file's path relative to the workspace root, what the turn did to it, and
// where the before and after contents are kept.
type Diff struct {
	Turn    int
	Path    string // relative to the workspace root, forward slashes
	Action  string // "Created", "Updated" or "Deleted"
	OldPath string // absolute path of the contents before the turn; "" when created
	NewPath string // absolute path of the contents after the turn; "" when deleted
	Undone  bool
}

// Changes lists the files each turn of a chat changed, newest turn first.
// Each turn's snapshot (taken before it ran) is compared with the snapshot
// of the next turn, or with the workspace as it stands now for the newest
// turn. A turn that changed nothing has no entries. Files in ignored folders
// are never seen.
func (s *Store) Changes(session, root string) []Diff {
	if s == nil || s.Dir == "" || session == "" || root == "" {
		return nil
	}
	metas := s.List(session)
	if len(metas) == 0 {
		return nil
	}
	type turnSnap struct {
		turn   int
		first  Meta
		undone bool
	}
	var turns []turnSnap
	for _, m := range metas {
		if n := len(turns); n > 0 && turns[n-1].turn == m.Turn {
			// List sorts by attempt, so the first seen is the earliest.
			turns[n-1].undone = turns[n-1].undone || m.Undone
			continue
		}
		turns = append(turns, turnSnap{turn: m.Turn, first: m, undone: m.Undone})
	}
	var out []Diff
	var chk checker
	rules := yyignore.Load(root)
	for i := len(turns) - 1; i >= 0; i-- {
		cur := turns[i]
		old := cur.first
		if chk.validate(old, session, root) != nil {
			continue
		}
		oldDir := filepath.Join(s.attemptDir(session, old.Turn, old.Attempt), "files")
		var diffs []Diff
		if i+1 < len(turns) {
			next := turns[i+1].first
			if chk.validate(next, session, root) != nil || !sameRoot(old.Root, next.Root) {
				continue
			}
			newDir := filepath.Join(s.attemptDir(session, next.Turn, next.Attempt), "files")
			diffs = diffLists(old.Files, oldDir, next.Files, newDir, rules)
		} else {
			if !sameRoot(old.Root, root) {
				continue
			}
			curFiles, err := currentFiles(old.Root)
			if err != nil {
				continue
			}
			diffs = diffLists(old.Files, oldDir, curFiles, old.Root, rules)
		}
		for _, d := range diffs {
			d.Turn = cur.turn
			d.Undone = cur.undone
			out = append(out, d)
		}
	}
	return out
}

// sameRoot reports whether two workspace paths name the same folder,
// ignoring case on Windows.
func sameRoot(a, b string) bool {
	return within(a, b) && within(b, a)
}

// diffLists compares the files of a snapshot with the files after a turn.
// Old contents live under oldDir, new contents under newDir.
func diffLists(oldFiles []File, oldDir string, newFiles []File, newDir string, rules *yyignore.Rules) []Diff {
	oldBy := make(map[string]File, len(oldFiles))
	for _, f := range oldFiles {
		if skippedRel(f.Path) || rules.Ignored(f.Path, false) {
			continue
		}
		oldBy[f.Path] = f
	}
	newBy := make(map[string]File, len(newFiles))
	for _, f := range newFiles {
		if skippedRel(f.Path) || rules.Ignored(f.Path, false) {
			continue
		}
		newBy[f.Path] = f
	}
	var out []Diff
	for p, nf := range newBy {
		np := filepath.Join(newDir, filepath.FromSlash(p))
		of, ok := oldBy[p]
		if !ok {
			out = append(out, Diff{Path: p, Action: "Created", NewPath: np})
			continue
		}
		op := filepath.Join(oldDir, filepath.FromSlash(p))
		same, err := sameContents(of, op, nf, np)
		if err != nil || same {
			continue
		}
		out = append(out, Diff{Path: p, Action: "Updated", OldPath: op, NewPath: np})
	}
	for p := range oldBy {
		if _, ok := newBy[p]; ok {
			continue
		}
		out = append(out, Diff{
			Path: p, Action: "Deleted",
			OldPath: filepath.Join(oldDir, filepath.FromSlash(p)),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// sameContents reports whether two versions of a file hold the same bytes.
// A stored hash answers it without reading; snapshots taken before hashes
// were kept fall back to comparing the contents.
func sameContents(oldF File, oldPath string, newF File, newPath string) (bool, error) {
	if oldF.Size != newF.Size {
		return false, nil
	}
	if oldF.Hash != "" && newF.Hash != "" {
		return oldF.Hash == newF.Hash, nil
	}
	if oldF.Hash != "" {
		h, err := hashFile(newPath)
		if err != nil {
			return false, err
		}
		return oldF.Hash == h, nil
	}
	if newF.Hash != "" {
		h, err := hashFile(oldPath)
		if err != nil {
			return false, err
		}
		return newF.Hash == h, nil
	}
	a, err := os.ReadFile(oldPath)
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(newPath)
	if err != nil {
		return false, err
	}
	return bytes.Equal(a, b), nil
}

// hashFile is the sha256 hex of a file's contents.
func hashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// currentFiles lists the workspace as it stands now with the same folder
// ignores as a snapshot. It has no size limit: a turn may have created a
// file too big to snapshot, and the diff should still show it was created.
func currentFiles(root string) ([]File, error) {
	var files []File
	rules := yyignore.Load(root)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			if p != root && (skippedDir(d.Name()) || rules.Ignored(slash, true)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || rules.Ignored(slash, false) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, File{Path: slash, Size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}
