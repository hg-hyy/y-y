package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestWriteReadListAndIndex(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "My Project")
	if _, err := s.Write(Project, project, Entry{
		Name: "Build Notes", Type: "project", Description: "How the project builds", Content: "Run build.cmd.\n",
	}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := s.Write(Global, "", Entry{
		Name: "user-style", Type: "user", Description: "Prefers short answers", Content: "Answer briefly.",
	}); err != nil {
		t.Fatalf("write global: %v", err)
	}
	e, err := s.Read(Project, project, "build-notes")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if e.Name != "build-notes" || e.Type != "project" || e.Description != "How the project builds" || e.Content != "Run build.cmd." {
		t.Fatalf("read entry = %+v", e)
	}
	if e.Created == "" || e.Updated == "" {
		t.Fatalf("dates missing: %+v", e)
	}
	list, err := s.List(Project, project)
	if err != nil || len(list) != 1 || list[0].Name != "build-notes" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	// The index file lists one line per note and the block carries both scopes.
	idxData, err := os.ReadFile(filepath.Join(s.ProjectDir(project), "MEMORY.md"))
	if err != nil {
		t.Fatalf("index file: %v", err)
	}
	if !strings.Contains(string(idxData), "- [project] build-notes — How the project builds (updated ") {
		t.Fatalf("index file = %q", idxData)
	}
	block := s.Block(project)
	for _, want := range []string{
		"<memory>\n", "memory_read", "memory_write", "Never store secrets",
		`<global path="` + s.GlobalDir() + `">`,
		"- [user] user-style — Prefers short answers",
		`<project path="` + s.ProjectDir(project) + `">`,
		"- [project] build-notes — How the project builds",
		"</memory>",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("block is missing %q:\n%s", want, block)
		}
	}
	// Without a project the block has only the global scope.
	block = s.Block("")
	if strings.Contains(block, "<project") || !strings.Contains(block, "<global") {
		t.Fatalf("no-project block:\n%s", block)
	}
	// A project with no notes yet still shows the scope as empty.
	fresh := filepath.Join(t.TempDir(), "fresh")
	if b := s.Block(fresh); !strings.Contains(b, "<project path=\""+s.ProjectDir(fresh)+"\">\n(empty)\n</project>") {
		t.Fatalf("empty project block:\n%s", b)
	}
}

func TestUpdateKeepsCreatedAndValidates(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	first, err := s.Write(Project, project, Entry{Name: "note", Description: "one", Content: "first"})
	if err != nil {
		t.Fatal(err)
	}
	orig := first.Created
	// Rewrite the file with an older created date to check it survives updates.
	path := filepath.Join(s.ProjectDir(project), "note.md")
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), "created: "+orig, "created: 2020-01-01", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := s.Write(Project, project, Entry{Name: "note", Description: "two", Content: "second"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Created != "2020-01-01" {
		t.Errorf("created = %q, want 2020-01-01", second.Created)
	}
	if second.Content != "second" || second.Description != "two" {
		t.Errorf("updated entry = %+v", second)
	}
	for _, bad := range []Entry{
		{Name: "", Description: "x", Content: "y"},
		{Name: "memory", Description: "x", Content: "y"},
		{Name: "ok", Description: "", Content: "y"},
		{Name: "ok", Description: "x", Content: "  "},
		{Name: "ok", Type: "secret", Description: "x", Content: "y"},
	} {
		if _, err := s.Write(Project, project, bad); err == nil {
			t.Errorf("Write(%+v) succeeded, want an error", bad)
		}
	}
	// A note over MaxFileBytes is refused.
	if _, err := s.Write(Project, project, Entry{Name: "big", Description: "big", Content: strings.Repeat("x", MaxFileBytes)}); err == nil {
		t.Error("an oversized note was accepted")
	}
}

func TestScopeRules(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Write(Project, "", Entry{Name: "a", Description: "d", Content: "c"}); err == nil {
		t.Error("project scope without a project folder was accepted")
	}
	if _, err := s.Write("elsewhere", "", Entry{Name: "a", Description: "d", Content: "c"}); err == nil {
		t.Error("unknown scope was accepted")
	}
	if sc, err := ParseScope("", false); err != nil || sc != Global {
		t.Errorf("default scope without project = %q, %v", sc, err)
	}
	if sc, err := ParseScope("", true); err != nil || sc != Project {
		t.Errorf("default scope with project = %q, %v", sc, err)
	}
	if _, err := ParseScope("project", false); err == nil {
		t.Error("explicit project scope without project folder was accepted")
	}
}

func TestProjectKeyIsPerFolderAndStable(t *testing.T) {
	a := filepath.Join(t.TempDir(), "Repo")
	b := filepath.Join(t.TempDir(), "Other")
	ka := ProjectKey(a)
	if ka != ProjectKey(a) {
		t.Error("ProjectKey is not stable")
	}
	if !strings.HasPrefix(ka, "repo-") || len(ka) != len("repo-")+8 {
		t.Errorf("ProjectKey = %q, want repo-<8 hex>", ka)
	}
	if ka == ProjectKey(b) {
		t.Error("different folders share a key")
	}
	// The same folder spelled differently maps to the same key.
	if ka != ProjectKey(filepath.Clean(a)+string(filepath.Separator)) {
		t.Errorf("clean path changed the key: %q vs %q", ka, ProjectKey(a+string(filepath.Separator)))
	}
}

func TestSearchAndDelete(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	for _, e := range []Entry{
		{Name: "db", Description: "Database", Content: "SQLite is used for the cache.\nNo Postgres."},
		{Name: "tests", Description: "Test commands", Content: "go test ./..."},
	} {
		if _, err := s.Write(Project, project, e); err != nil {
			t.Fatal(err)
		}
	}
	hits, err := s.Search(Project, project, "sqlite")
	if err != nil || len(hits) != 1 || hits[0].Name != "db" || !strings.Contains(hits[0].Snippet, "SQLite") {
		t.Fatalf("search = %+v, %v", hits, err)
	}
	if hits, _ := s.Search(Project, project, "nothing-here"); len(hits) != 0 {
		t.Errorf("unexpected hits: %+v", hits)
	}
	if err := s.Delete(Project, project, "db"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.Delete(Project, project, "db"); err == nil {
		t.Error("deleting a missing note succeeded")
	}
	idx, _ := s.Index(Project, project)
	if idx.Total != 1 || idx.Lines[0] != "- [project] tests — Test commands (updated "+idxDate(idx.Lines[0])+")" {
		t.Fatalf("index after delete = %+v", idx)
	}
}

// seedNoteFile writes a note straight into its scope folder, without the full
// reindex every Write does: a test that needs many notes on disk should not
// pay a reindex per note.
func seedNoteFile(t *testing.T, s *Store, scope Scope, project string, e Entry) {
	t.Helper()
	dir, err := s.ensureDir(scope, project)
	if err != nil {
		t.Fatal(err)
	}
	e.Name = NormalizeName(e.Name)
	if e.Type == "" {
		e.Type = "project"
	}
	if e.Source == "" {
		e.Source = SourceAssistant
	}
	if e.Created == "" {
		e.Created = "2026-01-02"
	}
	if e.Updated == "" {
		e.Updated = e.Created
	}
	if err := os.WriteFile(filepath.Join(dir, e.Name+".md"), []byte(render(e)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// idxDate pulls the date out of an index line, so the test does not depend
// on today's date.
func idxDate(line string) string {
	i := strings.LastIndex(line, "(updated ")
	if i < 0 {
		return ""
	}
	return strings.TrimSuffix(line[i+len("(updated "):], ")")
}

func TestEntryLimitFailsLoudly(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	dir := s.ProjectDir(project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Fan the file creation out: on Windows each create goes through the file
	// system filter, and a hundred of them in a row dominate the test.
	var wg sync.WaitGroup
	errs := make(chan error, MaxEntries)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := w; i < MaxEntries; i += 8 {
				name := fmt.Sprintf("n%03d", i)
				if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte("---\ntype: project\ndescription: d\n---\nbody\n"), 0o600); err != nil {
					errs <- err
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	_, err := s.Write(Project, project, Entry{Name: "overflow", Description: "d", Content: "c"})
	if err == nil || !strings.Contains(err.Error(), "limit 100") {
		t.Fatalf("write past the limit = %v, want a limit error", err)
	}
	// Updating an existing note still works at the limit.
	if _, err := s.Write(Project, project, Entry{Name: "n000", Description: "changed", Content: "c"}); err != nil {
		t.Fatalf("update at the limit: %v", err)
	}
}

func TestIndexTruncationIsExplicit(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	desc := strings.Repeat("d", 180)
	// Seed the notes straight into the folder and rebuild the index once:
	// the subject is the index's truncation, not 45 full Write cycles.
	for i := 0; i < 45; i++ {
		seedNoteFile(t, s, Project, project, Entry{Name: fmt.Sprintf("note-%02d", i), Description: desc, Content: "body"})
	}
	if err := s.rebuildIndex(Project, project); err != nil {
		t.Fatal(err)
	}
	idx, err := s.Index(Project, project)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Total != 45 || idx.Shown >= idx.Total {
		t.Fatalf("index = total %d shown %d, want truncation", idx.Total, idx.Shown)
	}
	if usedBytes(idx.Lines) > MaxIndexBytes {
		t.Errorf("index lines are %d bytes, over %d", usedBytes(idx.Lines), MaxIndexBytes)
	}
	block := s.Block(project)
	want := fmt.Sprintf("showing %d of 45 entries; use memory_search to find the rest", idx.Shown)
	if !strings.Contains(block, want) {
		t.Errorf("block lacks the explicit truncation line %q:\n%s", want, block)
	}
	data, _ := os.ReadFile(filepath.Join(s.ProjectDir(project), "MEMORY.md"))
	if !strings.Contains(string(data), want) {
		t.Errorf("MEMORY.md lacks the truncation line:\n%s", data)
	}
}

func TestReplaceAndBlockWithoutFrontmatter(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	// A hand-written note without frontmatter is read as a project note.
	dir := s.ProjectDir(project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hand.md"), []byte("just text"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := s.Read(Project, project, "hand")
	if err != nil || e.Content != "just text" || e.Type != "project" {
		t.Fatalf("hand-written note = %+v, %v", e, err)
	}
	n, err := s.Replace(Project, project, []Entry{
		{Name: "one", Description: "first", Content: "a"},
		{Name: "two", Description: "second", Content: "b"},
	})
	if err != nil || n != 3 {
		t.Fatalf("replace = %d, %v, want 3 (two new notes plus the hand-written one)", n, err)
	}
	list, _ := s.List(Project, project)
	if len(list) != 3 {
		t.Fatalf("after replace: %+v", list)
	}
	// A tidy is a model write: it never drops or rewrites a note the person
	// wrote by hand (read as source: user), and ignores a model entry that
	// reuses its name.
	if e, err := s.Read(Project, project, "hand"); err != nil || e.Content != "just text" || e.Source != SourceUser {
		t.Errorf("replace dropped or changed the hand-written note: %+v, %v", e, err)
	}
	if _, err := s.Replace(Project, project, []Entry{
		{Name: "hand", Description: "model version", Content: "replaced"},
		{Name: "one", Description: "first", Content: "a"},
	}); err != nil {
		t.Fatalf("replace with a colliding model name: %v", err)
	}
	if e, _ := s.Read(Project, project, "hand"); e.Content != "just text" {
		t.Errorf("a model entry overwrote the hand-written note: %+v", e)
	}
	// Replace validates before deleting anything.
	if _, err := s.Replace(Project, project, []Entry{{Name: "ok", Description: "", Content: "x"}}); err == nil {
		t.Error("replace accepted an invalid entry")
	}
	if list, _ := s.List(Project, project); len(list) != 2 {
		t.Errorf("a failed replace changed the notes: %+v", list)
	}
}
