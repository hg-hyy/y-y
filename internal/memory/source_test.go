package memory

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSourceGateProtectsUserNotes checks the write gate: a note the person
// stated (source: user) is never overwritten by a model or tool write, the
// refusal is counted, and a write of the same or a higher source goes
// through.
func TestSourceGateProtectsUserNotes(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	if _, err := s.Write(Project, project, Entry{
		Name: "style", Description: "How the person likes answers", Content: "Be brief.", Source: SourceUser,
	}); err != nil {
		t.Fatalf("user write: %v", err)
	}
	before := RejectedWrites()
	for _, src := range []string{SourceAssistant, SourceTool} {
		_, err := s.Write(Project, project, Entry{
			Name: "style", Description: "model version", Content: "Be verbose.", Source: src,
		})
		if !errors.Is(err, ErrSourceLocked) {
			t.Fatalf("a %s write over a user note = %v, want ErrSourceLocked", src, err)
		}
	}
	if got := RejectedWrites() - before; got != 2 {
		t.Fatalf("rejected writes counted = %d, want 2", got)
	}
	if e, _ := s.Read(Project, project, "style"); e.Content != "Be brief." || e.Source != SourceUser {
		t.Fatalf("the user note changed after refused writes: %+v", e)
	}
	// The person can still update their own note; the old version is kept.
	if _, err := s.Write(Project, project, Entry{
		Name: "style", Description: "How the person likes answers", Content: "Be brief and concrete.", Source: SourceUser,
	}); err != nil {
		t.Fatalf("user update: %v", err)
	}
	if versions, _ := s.Versions(Project, project, "style"); len(versions) != 1 {
		t.Fatalf("versions after the user update = %v, want 1", versions)
	}
	// U > T > A: a tool note can be replaced by a tool write, not by an
	// assistant write; an assistant note can be replaced by either.
	if _, err := s.Write(Project, project, Entry{
		Name: "port", Description: "Service port", Content: "8080", Source: SourceTool,
	}); err != nil {
		t.Fatalf("tool write: %v", err)
	}
	if _, err := s.Write(Project, project, Entry{Name: "port", Description: "x", Content: "y", Source: SourceAssistant}); !errors.Is(err, ErrSourceLocked) {
		t.Fatalf("an assistant write over a tool note = %v, want ErrSourceLocked", err)
	}
	if _, err := s.Write(Project, project, Entry{Name: "port", Description: "Service port", Content: "9090", Source: SourceTool}); err != nil {
		t.Fatalf("tool update over a tool note: %v", err)
	}
}

// TestNormalizeWriteSource checks the source argument a model write may
// name: empty means assistant, tool is accepted, user is refused.
func TestNormalizeWriteSource(t *testing.T) {
	for in, want := range map[string]string{"": SourceAssistant, "assistant": SourceAssistant, "tool": SourceTool, " Tool ": SourceTool} {
		got, err := NormalizeWriteSource(in)
		if err != nil || got != want {
			t.Errorf("NormalizeWriteSource(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeWriteSource("user"); err == nil || !strings.Contains(err.Error(), "/remember") {
		t.Errorf("NormalizeWriteSource(user) = %v, want a refusal naming /remember", err)
	}
	if _, err := NormalizeWriteSource("system"); err == nil {
		t.Error("NormalizeWriteSource(system) succeeded, want an error")
	}
}

// TestSourceWrittenAndParsed checks the source line round-trips through the
// note file, a note with no source line reads as assistant, and a
// hand-written file with no frontmatter reads as the person's own.
func TestSourceWrittenAndParsed(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	if _, err := s.Write(Project, project, Entry{Name: "tool-note", Description: "d", Content: "c", Source: SourceTool}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(s.ProjectDir(project), "tool-note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "source: tool\n") {
		t.Fatalf("note file lacks the source line:\n%s", raw)
	}
	if e, _ := s.Read(Project, project, "tool-note"); e.Source != SourceTool {
		t.Fatalf("source after read = %q, want tool", e.Source)
	}
	dir := s.ProjectDir(project)
	if err := os.WriteFile(filepath.Join(dir, "old.md"), []byte("---\ntype: project\ndescription: old\n---\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Read(Project, project, "old"); e.Source != SourceAssistant {
		t.Errorf("a note without a source line read as %q, want assistant", e.Source)
	}
	if err := os.WriteFile(filepath.Join(dir, "hand.md"), []byte("just text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Read(Project, project, "hand"); e.Source != SourceUser {
		t.Errorf("a hand-written note read as %q, want user", e.Source)
	}
}
