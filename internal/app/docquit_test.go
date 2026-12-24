package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestEditorQuitDiscardsCRLFEdits checks a Windows (CRLF) file edited in the
// editor: it reads clean until changed, and agreeing to discard on quit
// really leaves it clean, so the quit goes through instead of asking again.
func TestEditorQuitDiscardsCRLFEdits(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	tt.Frame()

	path := filepath.Join(t.TempDir(), "hello.txt")
	a.loadDoc(path, "old\r\nline\r\n")
	tt.Frame()
	if a.activeDoc().dirty() || len(a.dirtyDocs()) != 0 {
		t.Fatalf("an untouched CRLF file reads dirty: %+v", a.activeDoc())
	}
	a.docEd.Buffer.Set("edited\r\nline\r\n")
	a.syncDocToActive()
	tt.Frame()
	if !a.activeDoc().dirty() {
		t.Fatal("the edit was not recorded")
	}
	quit := 0
	a.quitter = func() { quit++ }

	e := &mygo.QuitEvent{}
	a.beforeQuit(e)
	tt.Frame()
	if !e.DefaultPrevented() || !a.docCloseOpen.Peek() {
		t.Fatalf("quit with unsaved edits was not held: prevented=%v open=%v", e.DefaultPrevented(), a.docCloseOpen.Peek())
	}
	if err := tt.Click("Discard and continue"); err != nil {
		t.Fatalf("no discard button: %v", err)
	}
	tt.Frame()
	if quit != 1 || !a.quitting || a.docCloseOpen.Peek() {
		t.Fatalf("after discarding: quit=%d quitting=%v open=%v", quit, a.quitting, a.docCloseOpen.Peek())
	}
	if dirty := a.dirtyDocs(); len(dirty) != 0 {
		t.Fatalf("the tab is still dirty after discarding: %d dirty", len(dirty))
	}
	if got := a.docEd.Buffer.String(); got != "old\nline\n" {
		t.Fatalf("editor buffer after discarding = %q, want the saved text", got)
	}
	// The quit that follows the answer goes through without asking again.
	e2 := &mygo.QuitEvent{}
	a.beforeQuit(e2)
	if e2.DefaultPrevented() || a.docCloseOpen.Peek() {
		t.Fatalf("the confirmed quit asked again: prevented=%v open=%v", e2.DefaultPrevented(), a.docCloseOpen.Peek())
	}
}

// TestEditorQuitAsksOnce checks a quit already agreed to is not held back
// by unsaved edits again, even if something left a tab dirty.
func TestEditorQuitAsksOnce(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	tt.Frame()
	path := filepath.Join(t.TempDir(), "note.md")
	a.loadDoc(path, "old")
	a.docEd.Buffer.Set("edited")
	a.syncDocToActive()
	tt.Frame()
	if len(a.dirtyDocs()) == 0 {
		t.Fatal("the edit was not recorded")
	}
	a.quitting = true
	e := &mygo.QuitEvent{}
	a.beforeQuit(e)
	if e.DefaultPrevented() || a.docCloseOpen.Peek() {
		t.Fatalf("a confirmed quit was held again: prevented=%v open=%v", e.DefaultPrevented(), a.docCloseOpen.Peek())
	}
}
