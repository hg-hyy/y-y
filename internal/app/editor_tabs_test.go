package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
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

// TestEditorSaveKeepsEditsMadeDuringSave checks a write that finishes after
// more typing does not mark the tab clean or roll the newer text back: the
// tab's saved copy is what reached the disk and the newer edits stay dirty.
func TestEditorSaveKeepsEditsMadeDuringSave(t *testing.T) {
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
	a.docEd.Buffer.Set("first")
	a.syncDocToActive()
	a.docEd.Buffer.Set("second")
	a.syncDocToActive()
	tt.Frame()
	tab := a.activeDoc()
	// The write of "first" finishes after the editor moved on to "second".
	a.applyDocSave(tab, path, "first")
	tt.Frame()
	if tab.saved != "first" || tab.text != "second" || !tab.dirty() {
		t.Fatalf("tab after a save that raced an edit = %+v, want saved first, text second, dirty", tab)
	}
	if !a.docDirty.Peek() || !a.docEd.Buffer.Modified() {
		t.Fatal("the newer edit was marked clean by the earlier save")
	}
	if a.docPath.Peek() != path || a.docText.Peek() != "second" {
		t.Fatalf("editor shows %q %q, want the newer text", a.docPath.Peek(), a.docText.Peek())
	}
	// Saving again writes the newer text and only then clears the dirty state.
	a.saveDoc()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.activeDoc().dirty() && !a.docDirty.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if a.activeDoc().dirty() || a.docDirty.Peek() {
		t.Fatal("the second save did not clear the dirty state")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "second" {
		t.Fatalf("saved file = %q (%v), want second", raw, err)
	}
}

// TestEditorSaveFinishesOnAnotherTab checks a save that finishes after the
// person switched tabs updates only the tab it was started from, leaving the
// tab now on show alone.
func TestEditorSaveFinishesOnAnotherTab(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	dir := t.TempDir()
	p1 := filepath.Join(dir, "one.md")
	p2 := filepath.Join(dir, "two.md")
	a.loadDoc(p1, "one")
	a.docEd.Buffer.Set("one saved")
	a.syncDocToActive()
	tabOne := a.activeDoc()
	a.loadDoc(p2, "two")
	tt.Frame()
	if a.activeDoc() == tabOne {
		t.Fatal("the second file did not become the active tab")
	}
	a.applyDocSave(tabOne, p1, "one saved")
	tt.Frame()
	if tabOne.dirty() || tabOne.saved != "one saved" || tabOne.text != "one saved" {
		t.Fatalf("the saved tab = %+v, want clean with the saved text", tabOne)
	}
	if a.docPath.Peek() != p2 || a.docText.Peek() != "two" || a.docDirty.Peek() {
		t.Fatalf("the tab on show changed: path=%q text=%q dirty=%v", a.docPath.Peek(), a.docText.Peek(), a.docDirty.Peek())
	}
	if a.docEd.Buffer.String() != "two" {
		t.Fatalf("the editor buffer = %q, want two", a.docEd.Buffer.String())
	}
}

// TestEditorAsksBeforeQuit checks quitting with unsaved edits asks first:
// cancel keeps yy running, discarding drops the edits and quits, and a quit
// the system started cannot wait for an answer.
func TestEditorAsksBeforeQuit(t *testing.T) {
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
	quit := 0
	a.quitter = func() { quit++ }

	e := &mygo.QuitEvent{}
	a.beforeQuit(e)
	tt.Frame()
	if !e.DefaultPrevented() {
		t.Fatal("the quit went ahead with unsaved edits")
	}
	if !a.docCloseOpen.Peek() || a.docCloseFor != nil || a.docCloseName.Peek() != "note.md" {
		t.Fatalf("quit dialog open=%v for=%v name=%q", a.docCloseOpen.Peek(), a.docCloseFor, a.docCloseName.Peek())
	}
	if a.quitting {
		t.Fatal("the app is marked quitting while the question is open")
	}
	// Cancel leaves the edits and yy as they were.
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("no cancel button: %v", err)
	}
	tt.Frame()
	if a.docCloseOpen.Peek() || !a.activeDoc().dirty() || quit != 0 {
		t.Fatalf("after cancel: open=%v dirty=%v quit=%d", a.docCloseOpen.Peek(), a.activeDoc().dirty(), quit)
	}
	// Agreeing to discard drops the edits and asks to quit again.
	e = &mygo.QuitEvent{}
	a.beforeQuit(e)
	tt.Frame()
	if err := tt.Click("Discard and continue"); err != nil {
		t.Fatalf("no discard button: %v", err)
	}
	tt.Frame()
	if quit != 1 || !a.quitting || a.docCloseOpen.Peek() {
		t.Fatalf("after discarding: quit=%d quitting=%v open=%v", quit, a.quitting, a.docCloseOpen.Peek())
	}
	if a.activeDoc().dirty() || a.docDirty.Peek() || a.docEd.Buffer.String() != "old" {
		t.Fatalf("edits survived the discard: dirty=%v text=%q", a.docDirty.Peek(), a.docEd.Buffer.String())
	}

	// A quit the system started cannot be canceled: no question is asked.
	a.docEd.Buffer.Set("again")
	a.syncDocToActive()
	tt.Frame()
	a.quitting = false
	end := &mygo.QuitEvent{SessionEnding: true}
	a.beforeQuit(end)
	tt.Frame()
	if end.DefaultPrevented() || !a.quitting || a.docCloseOpen.Peek() {
		t.Fatalf("session ending: prevented=%v quitting=%v open=%v", end.DefaultPrevented(), a.quitting, a.docCloseOpen.Peek())
	}
}

// TestEditorAsksBeforeSwitchingChat checks switching chats or starting a new
// one with unsaved edits asks first: cancel keeps the chat, discarding drops
// the edits and switches.
func TestEditorAsksBeforeSwitchingChat(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	a.newChatNow()
	first := a.cur
	first.title.Set("first chat")
	second := a.newConversation()
	tt.Frame()
	path := filepath.Join(t.TempDir(), "note.md")
	a.loadDoc(path, "old")
	a.docEd.Buffer.Set("edited")
	a.syncDocToActive()
	tt.Frame()

	a.openConversation(second)
	tt.Frame()
	if a.cur != first {
		t.Fatal("the chat switched before the question was answered")
	}
	if !a.docCloseOpen.Peek() || a.docCloseFor != nil {
		t.Fatalf("switch dialog open=%v for=%v", a.docCloseOpen.Peek(), a.docCloseFor)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("no cancel button: %v", err)
	}
	tt.Frame()
	if a.cur != first || !a.activeDoc().dirty() {
		t.Fatalf("after cancel: cur changed=%v dirty=%v", a.cur != first, a.activeDoc().dirty())
	}
	// Starting a new chat is guarded the same way.
	a.newChat()
	tt.Frame()
	if !a.docCloseOpen.Peek() {
		t.Fatal("New chat did not ask with unsaved edits")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != first {
		t.Fatal("New chat created a chat before the question was answered")
	}
	// Discarding switches the chat and leaves the tab clean.
	a.openConversation(second)
	tt.Frame()
	if err := tt.Click("Discard and continue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != second {
		t.Fatal("the chat did not switch after discarding")
	}
	if a.docDirty.Peek() || a.activeDoc().dirty() || a.docEd.Buffer.String() != "old" {
		t.Fatalf("edits survived the discard: dirty=%v text=%q", a.docDirty.Peek(), a.docEd.Buffer.String())
	}
}

// TestEditorOpensSeveralFiles checks the Open file dialog can pick several
// files at once: each opens in its own tab, and a file that cannot be read is
// reported without stopping the rest.
func TestEditorOpensSeveralFiles(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabFiles)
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
	missing := filepath.Join(dir, "missing.md")
	a.openDocPaths([]string{p1, missing, p2})
	waitDocsIdle(t, tt, a)
	if n := len(a.docTabs.Peek()); n != 2 {
		t.Fatalf("tabs = %d, want 2", n)
	}
	if a.docPath.Peek() != p2 || a.docText.Peek() != "two" {
		t.Fatalf("active doc = %q %q, want two.md", a.docPath.Peek(), a.docText.Peek())
	}
	if a.panelTab.Peek() != tabDoc {
		t.Fatalf("panel tab = %v, want the editor", a.panelTab.Peek())
	}
	// Only unreadable files leave the panel as it was.
	tabs := a.docTabs.Peek()
	a.closeDocTab(tabs[1])
	a.closeDocTab(tabs[0])
	a.panelTab.Set(tabFiles)
	a.openDocPaths([]string{missing})
	waitDocsIdle(t, tt, a)
	if len(a.docTabs.Peek()) != 0 || a.panelTab.Peek() != tabFiles {
		t.Fatalf("after a failed open: tabs=%d tab=%v", len(a.docTabs.Peek()), a.panelTab.Peek())
	}
}
