// Artifact versions: the turn snapshots that hold a copy of the file, so a
// card can show earlier versions without a store of its own.
package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"yy/internal/snapshot"
)

// maxArtifactVersions bounds the version buttons one card shows; older ones
// are left out so a long-lived file does not grow its card without end.
const maxArtifactVersions = 6

// artifactVersion is one version of an artifact: the snapshot that holds it
// (or the file as it stands now), and where to read it. Index is its place
// in the list, from 1, which the card's v<N> buttons name.
type artifactVersion struct {
	Index   int
	Turn    int
	Path    string
	Current bool // the file as it stands now, not a snapshot
}

// artifactVersions lists the versions of path in the chat, oldest first:
// the turn snapshots that kept the file, one per content, then the file as
// it stands now when it differs from the newest snapshot (a change has no
// snapshot of its own until the next turn starts). Each turn's snapshot is
// the workspace before that turn ran. An unset snapshot folder, a chat
// without a store, an undone snapshot or a file outside the snapshot's root
// is skipped.
func (a *app) artifactVersions(t *turn, path string) []artifactVersion {
	return a.artifactVersionsIn(t, path, a.artifactSnapshotSet(t))
}

// artifactSnapshotSet is what every version lookup of one chat shares: the
// snapshot folder, the chat's session folder under it, the workspace root
// and the chat's snapshots, listed once instead of once per file.
type artifactSnapshotSet struct {
	dir, session, root string
	metas              []snapshot.Meta
}

// artifactSnapshotSet loads the snapshot list of t's chat, or nil when the
// chat keeps no snapshots.
func (a *app) artifactSnapshotSet(t *turn) *artifactSnapshotSet {
	worktree := ""
	if c := a.conversationOf(t); c != nil {
		worktree = c.worktree
	}
	return artifactSnapshotSetFor(t, worktree)
}

// artifactSnapshotSetFor is artifactSnapshotSet with the chat's worktree
// passed in, so a background transcript read can list snapshots without
// looking the chat up on the window's thread.
func artifactSnapshotSetFor(t *turn, worktree string) *artifactSnapshotSet {
	if t == nil || t.store == nil {
		return nil
	}
	dir := snapshot.DefaultDir()
	if dir == "" {
		return nil
	}
	root := t.store.MetaCopy().Cwd
	if worktree != "" {
		root = worktree
	}
	session := filepath.Base(t.store.Dir())
	if root == "" || session == "" || session == "." {
		return nil
	}
	return &artifactSnapshotSet{dir: dir, session: session, root: root, metas: snapshot.New(dir).List(session)}
}

// artifactVersionsIn lists the versions of path against a snapshot list
// already loaded by artifactSnapshotSet.
func (a *app) artifactVersionsIn(t *turn, path string, set *artifactSnapshotSet) []artifactVersion {
	if set == nil || path == "" {
		return nil
	}
	dir, session, root := set.dir, set.session, set.root
	var raw []artifactVersion
	at := map[int]int{}
	for _, m := range set.metas {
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
			raw[i] = artifactVersion{Turn: m.Turn, Path: file}
			continue
		}
		at[m.Turn] = len(raw)
		raw = append(raw, artifactVersion{Turn: m.Turn, Path: file})
	}
	var out []artifactVersion
	last := ""
	for _, v := range raw {
		sum, ok := fileDigest(v.Path)
		if !ok {
			continue
		}
		// A turn that did not change the file is not another version.
		if sum == last {
			continue
		}
		last = sum
		v.Index = len(out) + 1
		out = append(out, v)
	}
	// The file as it stands now: a change the person just made has no
	// snapshot of its own until the next turn starts, so it is the newest
	// version right away.
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		if sum, ok := fileDigest(path); ok && sum != last {
			out = append(out, artifactVersion{Index: len(out) + 1, Path: path, Current: true})
		}
	}
	return out
}

// fileDigest is the content hash of a version file, or false when it cannot
// be read or is larger than a snapshot keeps.
func fileDigest(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > snapshot.MaxFileBytes {
		return "", false
	}
	sum := sha256.Sum256(data)
	return string(sum[:]), true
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

// refreshArtifactVersions updates the version buttons of every card in the
// chat, so a card made in an earlier turn shows the versions later turns
// added and the file as it stands now.
func (a *app) refreshArtifactVersions(convID int) {
	c := a.conversationByID(convID)
	if c == nil || c.store == nil {
		return
	}
	turns := a.turns.Peek()
	if a.cur == nil || a.cur.id != convID {
		turns = c.turns
	}
	base := &turn{conv: convID, store: c.store}
	for _, other := range turns {
		if other == nil || other.artifacts == nil {
			continue
		}
		other.artifacts.Update(func(list []*artifact) []*artifact {
			out := make([]*artifact, len(list))
			for i, art := range list {
				if art == nil {
					continue
				}
				vers := a.artifactVersions(base, art.path)
				// ui.For keeps the row of an item that == the old one: only
				// a new artifact makes the card draw its new versions.
				if slices.Equal(art.versions, vers) {
					out[i] = art
					continue
				}
				cp := *art
				cp.versions = vers
				out[i] = &cp
			}
			return out
		})
	}
}
