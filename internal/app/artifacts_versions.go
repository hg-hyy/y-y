// Artifact versions: the turn snapshots that hold a copy of the file, so a
// card can show earlier versions without a store of its own.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/snapshot"
)

// maxArtifactVersions bounds the version buttons one card shows; older ones
// are left out so a long-lived file does not grow its card without end.
const maxArtifactVersions = 6

// artifactVersion is one snapshot of an artifact: the turn that took it and
// the file's path inside that snapshot.
type artifactVersion struct {
	Turn int
	Path string
}

// artifactVersions lists the snapshots of the chat that kept path, oldest
// turn first. Each turn's snapshot is the workspace before that turn ran, so
// a version button shows the file as it stood before that turn. An unset
// snapshot folder, a chat without a store, an undone snapshot or a file
// outside the snapshot's root is skipped.
func (a *app) artifactVersions(t *turn, path string) []artifactVersion {
	if t == nil || t.store == nil || path == "" {
		return nil
	}
	dir := snapshot.DefaultDir()
	if dir == "" {
		return nil
	}
	root := t.store.MetaCopy().Cwd
	if c := a.conversationOf(t); c != nil && c.worktree != "" {
		root = c.worktree
	}
	session := filepath.Base(t.store.Dir())
	if root == "" || session == "" || session == "." {
		return nil
	}
	store := snapshot.New(dir)
	var out []artifactVersion
	at := map[int]int{}
	for _, m := range store.List(session) {
		if m.Undone || !sameSnapshotRoot(m.Root, root) {
			continue
		}
		file, ok := snapshotArtifactPath(dir, session, root, path, m.Turn, m.Attempt)
		if !ok {
			continue
		}
		if info, err := os.Stat(file); err != nil || info.IsDir() {
			continue
		}
		// A retried turn has one snapshot per attempt; keep the last try,
		// which is the state the turn actually started from.
		if i, ok := at[m.Turn]; ok {
			out[i] = artifactVersion{Turn: m.Turn, Path: file}
			continue
		}
		at[m.Turn] = len(out)
		out = append(out, artifactVersion{Turn: m.Turn, Path: file})
	}
	return out
}

// snapshotArtifactPath is the path of path inside one turn's snapshot, and
// whether path lies inside root.
func snapshotArtifactPath(dir, session, root, path string, turn, attempt int) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	name := filepath.Join(dir, session, fmt.Sprintf("turn-%04d", turn))
	if attempt > 0 {
		name = fmt.Sprintf("%s-a%02d", name, attempt+1)
	}
	return filepath.Join(name, "files", rel), true
}

// sameSnapshotRoot compares two workspace roots as Windows does.
func sameSnapshotRoot(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	return strings.EqualFold(a, b)
}
