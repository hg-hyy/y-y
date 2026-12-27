package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorklogAppendSearchAndCompact(t *testing.T) {
	s := New(t.TempDir())
	day := time.Date(2026, 12, 18, 20, 45, 0, 0, time.Local)
	e, err := s.AppendWorklog(day, WorklogEntry{
		Task: "review the toolkit spec", Result: "wrote the review",
		Decisions: "cut 40% of scope", DeadEnds: "allOf inject breaks schema", Cost: "12 steps / 38k tokens",
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if e.Task != "review the toolkit spec" {
		t.Fatalf("entry = %+v", e)
	}
	text, err := s.ReadWorklog("2026-12-18")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	for _, want := range []string{"## 2026-12-18 20:45 review the toolkit spec", "- result: wrote the review",
		"- decisions: cut 40% of scope", "- dead ends: allOf inject breaks schema", "- cost: 12 steps / 38k tokens"} {
		if !strings.Contains(text, want) {
			t.Errorf("work log lacks %q:\n%s", want, text)
		}
	}
	// A second entry on the same day is appended, not replaced.
	if _, err := s.AppendWorklog(day.Add(time.Hour), WorklogEntry{Task: "second", Result: "ok"}); err != nil {
		t.Fatalf("append second: %v", err)
	}
	days, err := s.WorklogDays()
	if err != nil || len(days) != 1 || days[0] != "2026-12-18" {
		t.Fatalf("days = %v, %v", days, err)
	}
	hits, err := s.SearchWorklog("allOf", 5)
	if err != nil || len(hits) != 1 || hits[0].Day != "2026-12-18" || !strings.Contains(hits[0].Line, "dead ends") {
		t.Fatalf("hits = %+v, %v", hits, err)
	}
	// Missing fields are refused loudly.
	if _, err := s.AppendWorklog(day, WorklogEntry{Task: "no result"}); err == nil {
		t.Error("entry without a result was accepted")
	}
	if _, err := s.AppendWorklog(day, WorklogEntry{Result: "no task"}); err == nil {
		t.Error("entry without a task was accepted")
	}
	// An over-long entry is refused, not truncated.
	if _, err := s.AppendWorklog(day, WorklogEntry{Task: "big", Result: strings.Repeat("x", WorklogEntryBytes)}); err == nil || !strings.Contains(err.Error(), "over the") {
		t.Errorf("oversize entry error = %v", err)
	}
	// Compaction folds a month-old day into a monthly summary, keeping only
	// headings, decisions and dead ends, and removes the daily file.
	old := day.AddDate(0, 0, -40)
	if _, err := s.AppendWorklog(old, WorklogEntry{Task: "old task", Result: "done", Decisions: "keep me", DeadEnds: "avoid me", Cost: "cheap"}); err != nil {
		t.Fatalf("append old: %v", err)
	}
	n, err := s.CompactWorklog(day)
	if err != nil || n != 1 {
		t.Fatalf("compact = %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(s.WorklogDir(), old.Format("2006-01-02")+".md")); !os.IsNotExist(err) {
		t.Errorf("old daily file still exists: %v", err)
	}
	month, err := os.ReadFile(filepath.Join(s.WorklogDir(), old.Format("2006-01")+".md"))
	if err != nil {
		t.Fatalf("monthly summary: %v", err)
	}
	ms := string(month)
	for _, want := range []string{"## " + old.Format("2006-01-02"), "old task", "- decisions: keep me", "- dead ends: avoid me"} {
		if !strings.Contains(ms, want) {
			t.Errorf("monthly summary lacks %q:\n%s", want, ms)
		}
	}
	if strings.Contains(ms, "cheap") {
		t.Errorf("monthly summary kept a cost line:\n%s", ms)
	}
	// Today's file stays.
	if _, err := s.ReadWorklog("2026-12-18"); err != nil {
		t.Errorf("today's file was removed: %v", err)
	}
}

func TestWorklogDayLimit(t *testing.T) {
	s := New(t.TempDir())
	day := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	for i := 0; i < WorklogDayEntries; i++ {
		if _, err := s.AppendWorklog(day, WorklogEntry{Task: fmt.Sprintf("t%d", i), Result: "ok"}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	if _, err := s.AppendWorklog(day, WorklogEntry{Task: "overflow", Result: "ok"}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("overflow error = %v", err)
	}
}

func TestRetireMovesOldNotesToArchive(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	dir := s.ProjectDir(project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := "---\ntype: project\ndescription: old note\ncreated: 2026-01-01\nupdated: 2026-01-02\n---\nold body\n"
	fresh := "---\ntype: project\ndescription: fresh note\ncreated: 2026-12-01\nupdated: 2026-12-17\n---\nfresh body\n"
	if err := os.WriteFile(filepath.Join(dir, "old-note.md"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fresh-note.md"), []byte(fresh), 0o600); err != nil {
		t.Fatal(err)
	}
	moved, err := s.Retire(Project, project, time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatalf("retire: %v", err)
	}
	if len(moved) != 1 || moved[0] != "old-note" {
		t.Fatalf("moved = %v", moved)
	}
	idx, err := s.Index(Project, project)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Total != 1 || !strings.Contains(idx.Lines[0], "fresh-note") {
		t.Fatalf("index after retire = %+v", idx)
	}
	if _, err := os.Stat(filepath.Join(dir, "_archive", "old-note.md")); err != nil {
		t.Errorf("archived note missing: %v", err)
	}
	names, err := s.Archived(Project, project)
	if err != nil || len(names) != 1 || names[0] != "old-note" {
		t.Fatalf("archived = %v, %v", names, err)
	}
}

func TestBlockStaysWithinBudget(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	// Seed the notes straight into their folders: Block reads the notes, and
	// a Write per note would reindex the whole scope every time.
	for i := 0; i < 40; i++ {
		seedNoteFile(t, s, Project, project, Entry{
			Name: fmt.Sprintf("note-%02d", i), Description: strings.Repeat("d", 180), Content: "body",
		})
	}
	for i := 0; i < 40; i++ {
		seedNoteFile(t, s, Global, "", Entry{
			Name: fmt.Sprintf("g-%02d", i), Description: strings.Repeat("g", 180), Content: "body",
		})
	}
	block := s.Block(project)
	if len(block) > MaxBlockBytes {
		t.Errorf("block is %d bytes, over MaxBlockBytes %d", len(block), MaxBlockBytes)
	}
	if !strings.HasSuffix(block, "</memory>") {
		t.Errorf("block is cut mid-tag: %q", block[len(block)-40:])
	}
}

// TestInjectedNames checks the names Block lists are read back out of the
// index lines, global and project.
func TestInjectedNames(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	project := filepath.Join(root, "proj")
	if _, err := s.Write(Global, "", Entry{Name: "style", Type: "user", Description: "tone", Content: "brief"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(Project, project, Entry{Name: "build-notes", Type: "project", Description: "how to build", Content: "go build"}); err != nil {
		t.Fatal(err)
	}
	names := s.InjectedNames(project)
	want := map[string]bool{"style": true, "build-notes": true}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want style and build-notes", names)
	}
	for _, n := range names {
		if !want[n] {
			t.Errorf("unexpected injected name %q", n)
		}
	}
}
