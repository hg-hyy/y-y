// Workspace listing and file copying for snapshots.
package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"yy/internal/yyignore"
)

// listWorkspace lists the files a snapshot copies, refusing workspaces too
// big to copy whole.
func listWorkspace(root string) ([]File, error) {
	var files []File
	var total int64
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
		if !d.Type().IsRegular() {
			return nil
		}
		if rules.Ignored(slash, false) {
			return nil
		}
		info, err := d.Info()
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
		out = append(out, slash)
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
