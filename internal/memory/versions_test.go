package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteArchivesPreviousVersion checks write-before-archive: every
// overwrite copies the old file under _archive/versions, the new note's
// supersedes line points at it, and the chain can be walked back.
func TestWriteArchivesPreviousVersion(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	dir := s.ProjectDir(project)
	v1, err := s.Write(Project, project, Entry{Name: "build", Description: "How to build", Content: "Run go build."})
	if err != nil {
		t.Fatal(err)
	}
	if v1.Supersedes != "" {
		t.Fatalf("a new note has supersedes %q, want none", v1.Supersedes)
	}
	v2, err := s.Write(Project, project, Entry{Name: "build", Description: "How to build", Content: "Run go build ./..."})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(v2.Supersedes, "_archive/versions/build@") {
		t.Fatalf("v2.Supersedes = %q, want _archive/versions/build@...", v2.Supersedes)
	}
	archived, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(v2.Supersedes)))
	if err != nil {
		t.Fatalf("the archived version is missing: %v", err)
	}
	if !strings.Contains(string(archived), "Run go build.") {
		t.Fatalf("the archived version does not hold the old body:\n%s", archived)
	}
	// A third version links to the second archive, and the second archive
	// links back to the first: the chain is walkable through supersedes.
	v3, err := s.Write(Project, project, Entry{Name: "build", Description: "How to build", Content: "Use build.cmd."})
	if err != nil {
		t.Fatal(err)
	}
	if v3.Supersedes == v2.Supersedes {
		t.Fatalf("v3.Supersedes = %q, want a new archive", v3.Supersedes)
	}
	prev, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(v3.Supersedes)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prev), "supersedes: "+v2.Supersedes) || !strings.Contains(string(prev), "Run go build ./...") {
		t.Fatalf("the archived v2 does not link back to v1:\n%s", prev)
	}
	versions, err := s.Versions(Project, project, "build")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0] != v2.Supersedes || versions[1] != v3.Supersedes {
		t.Fatalf("versions = %v, want [%s %s]", versions, v2.Supersedes, v3.Supersedes)
	}
	if e, _ := s.Read(Project, project, "build"); e.Content != "Use build.cmd." || e.Supersedes != v3.Supersedes {
		t.Fatalf("current note = %+v", e)
	}
}

// TestDeleteArchivesNote checks a delete keeps the note under
// _archive/versions instead of removing it for good.
func TestDeleteArchivesNote(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	if _, err := s.Write(Project, project, Entry{Name: "gone", Description: "d", Content: "keep me"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(Project, project, "gone"); err != nil {
		t.Fatal(err)
	}
	versions, err := s.Versions(Project, project, "gone")
	if err != nil || len(versions) != 1 {
		t.Fatalf("versions after delete = %v, %v, want 1", versions, err)
	}
	raw, err := os.ReadFile(filepath.Join(s.ProjectDir(project), filepath.FromSlash(versions[0])))
	if err != nil || !strings.Contains(string(raw), "keep me") {
		t.Fatalf("the deleted note was not archived: %q, %v", raw, err)
	}
}

// TestReplaceArchivesDroppedAndChangedNotes checks tidy archives what it
// drops or rewrites, and leaves notes the person stated alone.
func TestReplaceArchivesDroppedAndChangedNotes(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	for _, e := range []Entry{
		{Name: "one", Description: "first", Content: "old one"},
		{Name: "two", Description: "second", Content: "old two"},
		{Name: "mine", Description: "the person's", Content: "keep", Source: SourceUser},
	} {
		if _, err := s.Write(Project, project, e); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.Replace(Project, project, []Entry{
		{Name: "one", Description: "first", Content: "new one"},
		{Name: "merged", Description: "merged", Content: "new note"},
	})
	if err != nil || n != 3 {
		t.Fatalf("replace = %d, %v, want 3 (two model notes plus the person's)", n, err)
	}
	for _, name := range []string{"one", "two"} {
		if v, _ := s.Versions(Project, project, name); len(v) != 1 {
			t.Errorf("versions of %s = %v, want 1 archived copy", name, v)
		}
	}
	if v, _ := s.Versions(Project, project, "mine"); len(v) != 0 {
		t.Errorf("the person's note was archived by tidy: %v", v)
	}
	if e, _ := s.Read(Project, project, "mine"); e.Content != "keep" || e.Source != SourceUser {
		t.Errorf("the person's note changed: %+v", e)
	}
	if e, _ := s.Read(Project, project, "one"); !strings.HasPrefix(e.Supersedes, "_archive/versions/one@") {
		t.Errorf("rewritten note has supersedes %q", e.Supersedes)
	}
}
