package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

// TestChangesShowsWhatEachTurnChanged takes snapshots before three turns,
// changes files in between (a shell or remote tool would do the same), and
// checks each turn's diff against the next snapshot or the workspace now.
func TestChangesShowsWhatEachTurnChanged(t *testing.T) {
	store := New(t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "v1\n")
	writeFile(t, filepath.Join(root, "b.txt"), "keep\n")
	if _, err := store.Take("s1", 1, root); err != nil {
		t.Fatal(err)
	}
	// What turn 1 did: a changed, b removed, a file created in a subfolder,
	// and a change inside an ignored folder that must not show.
	writeFile(t, filepath.Join(root, "a.txt"), "v2\n")
	if err := os.Remove(filepath.Join(root, "b.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "sub", "c.txt"), "new\n")
	writeFile(t, filepath.Join(root, ".git", "HEAD"), "ref\n")
	if _, err := store.Take("s1", 2, root); err != nil {
		t.Fatal(err)
	}
	// What turn 2 did: one file changed again.
	writeFile(t, filepath.Join(root, "sub", "c.txt"), "newer\n")
	if _, err := store.Take("s1", 3, root); err != nil {
		t.Fatal(err)
	}
	// Turn 3 changed nothing.

	// Snapshots now keep a hash of every file.
	for _, m := range store.List("s1") {
		for _, f := range m.Files {
			if f.Hash == "" {
				t.Fatalf("snapshot turn %d file %s has no hash", m.Turn, f.Path)
			}
		}
	}

	got := store.Changes("s1", root)
	if len(got) != 4 {
		t.Fatalf("changes = %+v, want four", got)
	}
	// Newest turn first; inside a turn files are ordered by path.
	if got[0].Turn != 2 || got[0].Path != "sub/c.txt" || got[0].Action != "Updated" {
		t.Fatalf("first change = %+v, want turn 2 updating sub/c.txt", got[0])
	}
	if old := readFile(t, got[0].OldPath); old != "new\n" {
		t.Fatalf("turn 2 old = %q, want new", old)
	}
	if nw := readFile(t, got[0].NewPath); nw != "newer\n" {
		t.Fatalf("turn 2 new = %q, want newer", nw)
	}
	want := []struct {
		path, action string
		old, new     string
	}{
		{"a.txt", "Updated", "v1\n", "v2\n"},
		{"b.txt", "Deleted", "keep\n", ""},
		{"sub/c.txt", "Created", "", "new\n"},
	}
	for i, w := range want {
		c := got[1+i]
		if c.Turn != 1 || c.Path != w.path || c.Action != w.action {
			t.Fatalf("change %d = %+v, want turn 1 %s %s", 1+i, c, w.action, w.path)
		}
		old := ""
		if c.OldPath != "" {
			old = readFile(t, c.OldPath)
		}
		nw := ""
		if c.NewPath != "" {
			nw = readFile(t, c.NewPath)
		}
		if old != w.old || nw != w.new {
			t.Fatalf("change %d compares %q with %q, want %q with %q", 1+i, old, nw, w.old, w.new)
		}
	}
	// A turn that changed nothing has no entries.
	for _, c := range got {
		if c.Turn == 3 {
			t.Fatalf("turn 3 changed nothing but has an entry: %+v", c)
		}
	}
	if len(store.Changes("other", root)) != 0 || len(store.Changes("s1", "")) != 0 {
		t.Fatal("changes for another chat or no root should be empty")
	}
}

// TestChangesReadsOldSnapshotsWithoutHashes checks a snapshot taken before
// hashes were kept still compares by reading the files.
func TestChangesReadsOldSnapshotsWithoutHashes(t *testing.T) {
	store := New(t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "same\n")
	writeFile(t, filepath.Join(root, "b.txt"), "before\n")
	m1, err := store.Take("s1", 1, root)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "b.txt"), "after!\n")
	m2, err := store.Take("s1", 2, root)
	if err != nil {
		t.Fatal(err)
	}
	// Strip the hashes as an older yy would have written them.
	for _, m := range []Meta{m1, m2} {
		dir := store.attemptDir("s1", m.Turn, m.Attempt)
		m.Sig = ""
		for i := range m.Files {
			m.Files[i].Hash = ""
		}
		if err := writeMeta(dir, m); err != nil {
			t.Fatal(err)
		}
	}
	got := store.Changes("s1", root)
	if len(got) != 1 || got[0].Path != "b.txt" || got[0].Action != "Updated" {
		t.Fatalf("changes = %+v, want only b.txt updated", got)
	}
	if old, nw := readFile(t, got[0].OldPath), readFile(t, got[0].NewPath); old != "before\n" || nw != "after!\n" {
		t.Fatalf("compares %q with %q", old, nw)
	}
}

// TestChangesSkipsCachesAndDependencies checks cache, dependency and build
// output folders a shell command fills in (npm's cache, node_modules,
// Python's cache, a hidden cache folder, dist, build) are left out of
// snapshots and turn diffs.
func TestChangesSkipsCachesAndDependencies(t *testing.T) {
	store := New(t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("s1", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	writeFile(t, filepath.Join(root, ".npm-cache", "_cacache", "index-v5", "ab"), "cache\n")
	writeFile(t, filepath.Join(root, "web", "node_modules", "pkg", "index.js"), "dep\n")
	writeFile(t, filepath.Join(root, "py", "__pycache__", "m.pyc"), "pyc\n")
	writeFile(t, filepath.Join(root, ".build-cache", "x"), "x\n")
	writeFile(t, filepath.Join(root, "dist", "app.js"), "built\n")
	writeFile(t, filepath.Join(root, "web", "build", "index.html"), "built\n")
	writeFile(t, filepath.Join(root, "out", "page.html"), "built\n")
	writeFile(t, filepath.Join(root, "coverage", "lcov.info"), "cov\n")
	if _, err := store.Take("s1", 2, root); err != nil {
		t.Fatal(err)
	}
	for _, m := range store.List("s1") {
		for _, f := range m.Files {
			if skippedRel(f.Path) {
				t.Fatalf("snapshot turn %d kept %s", m.Turn, f.Path)
			}
		}
	}
	got := store.Changes("s1", root)
	if len(got) != 1 || got[0].Path != "a.txt" || got[0].Action != "Updated" {
		t.Fatalf("changes = %+v, want only a.txt updated", got)
	}
}
