package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestEditorTabsKeepEditsAndWarnOnClose checks the editor holds several files
// as tabs: switching keeps each one's unsaved text and dirty state, opening a
// file already open switches to its tab, a dirty tab asks before closing, and
// discarding leaves the editor on the neighbour tab.
func TestEditorTabsKeepEditsAndWarnOnClose(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	tt.Frame()

	dir := t.TempDir()
	p1 := filepath.Join(dir, "one.md")
	p2 := filepath.Join(dir, "two.md")
	if err := os.WriteFile(p1, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.loadDoc(p1, "one")
	a.loadDoc(p2, "two")
	tt.Frame()
	if len(a.docTabs.Peek()) != 2 {
		t.Fatalf("tabs = %d, want 2", len(a.docTabs.Peek()))
	}
	if a.docPath.Peek() != p2 || a.docText.Peek() != "two" {
		t.Fatalf("active doc = %q %q, want two.md", a.docPath.Peek(), a.docText.Peek())
	}
	// Opening the same file again switches to its tab instead of adding one.
	a.loadDoc(p1, "one")
	tt.Frame()
	if len(a.docTabs.Peek()) != 2 {
		t.Fatalf("reopening a file made %d tabs, want 2", len(a.docTabs.Peek()))
	}
	if a.docPath.Peek() != p1 {
		t.Fatalf("active = %q, want one.md", a.docPath.Peek())
	}
	// Edit one.md, switch to two.md and back: the edit and the dirty state
	// come back with the tab.
	a.docEd.Buffer.Set("one edited")
	a.syncDocToActive()
	tt.Frame()
	if !a.docDirty.Peek() {
		t.Fatal("the edited tab is not dirty")
	}
	a.activateDoc(a.docTabs.Peek()[1].id)
	tt.Frame()
	if a.docPath.Peek() != p2 || a.docText.Peek() != "two" {
		t.Fatalf("after switching: %q %q, want two.md unchanged", a.docPath.Peek(), a.docText.Peek())
	}
	if a.docDirty.Peek() {
		t.Fatal("the clean tab shows dirty after switching")
	}
	a.activateDoc(a.docTabs.Peek()[0].id)
	tt.Frame()
	if a.docText.Peek() != "one edited" {
		t.Fatalf("the edited tab lost its text: %q", a.docText.Peek())
	}
	if !a.docDirty.Peek() || !a.docEd.Buffer.Modified() {
		t.Fatal("the edited tab lost its dirty state after switching back")
	}

	// Closing the dirty tab asks first.
	tabs := a.docTabs.Peek()
	a.requestCloseDoc(tabs[0])
	tt.Frame()
	if !a.docCloseOpen.Peek() {
		t.Fatal("closing a dirty tab did not ask for confirmation")
	}
	if len(a.docTabs.Peek()) != 2 {
		t.Fatal("the tab was closed before the answer")
	}
	// Cancel keeps it; discarding closes it and shows the other tab.
	a.docCloseOpen.Set(false)
	a.closeDocTab(tabs[0])
	tt.Frame()
	if len(a.docTabs.Peek()) != 1 {
		t.Fatalf("tabs after close = %d, want 1", len(a.docTabs.Peek()))
	}
	if a.docPath.Peek() != p2 || a.docText.Peek() != "two" {
		t.Fatalf("after closing the active tab, editor shows %q %q", a.docPath.Peek(), a.docText.Peek())
	}
	// The clean neighbour closes without asking and empties the editor.
	a.requestCloseDoc(a.docTabs.Peek()[0])
	tt.Frame()
	if a.docCloseOpen.Peek() {
		t.Fatal("closing a clean tab asked for confirmation")
	}
	if len(a.docTabs.Peek()) != 0 || a.docPath.Peek() != "" || a.docText.Peek() != "" {
		t.Fatalf("after closing all tabs: tabs=%d path=%q text=%q", len(a.docTabs.Peek()), a.docPath.Peek(), a.docText.Peek())
	}
}

// TestEditorSaveMarksTabClean checks saving writes the file and clears the
// tab's dirty state.
func TestEditorSaveMarksTabClean(t *testing.T) {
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
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.loadDoc(path, "old")
	a.docEd.Buffer.Set("new text")
	a.syncDocToActive()
	tt.Frame()
	if !a.activeDoc().dirty() {
		t.Fatal("tab not dirty after editing")
	}
	a.saveDoc()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.docTabs.Peek()[0].dirty() && !a.docDirty.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if a.docTabs.Peek()[0].dirty() || a.docDirty.Peek() {
		t.Fatal("saving did not clear the tab's dirty state")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "new text" {
		t.Fatalf("saved file = %q (%v), want new text", raw, err)
	}
	if a.activeDoc().saved != "new text" {
		t.Fatalf("tab saved text = %q", a.activeDoc().saved)
	}
	// Switching away and back after saving keeps it clean.
	a.loadDoc(filepath.Join(t.TempDir(), "other.md"), "x")
	a.activateDoc(a.docTabs.Peek()[0].id)
	tt.Frame()
	if a.docDirty.Peek() || a.docEd.Buffer.Modified() {
		t.Fatal("a saved tab became dirty after switching back")
	}
}
