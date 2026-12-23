package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// TestMemoryEditFormSavesAndValidates checks the edit form writes through
// the memory store: an empty description is refused and keeps the form
// open, a valid note is written and closes it, and editing seeds from and
// updates the saved note.
func TestMemoryEditFormSavesAndValidates(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	store := testMemoryStore(t)
	rev := ui.NewSignal(0)
	a.beginMemoryEdit(store, memory.Global, "", memory.Entry{}, true)
	st := a.memoryEditUI()
	if !st.open.Peek() || !st.isNew.Peek() || st.typ.Peek() != "user" {
		t.Fatalf("new form state: open=%v new=%v type=%q", st.open.Peek(), st.isNew.Peek(), st.typ.Peek())
	}
	st.name.Set("build-notes")
	st.content.Set("Run go build.")
	a.saveMemoryEdit(store, memory.Global, "", rev)
	if !st.open.Peek() {
		t.Fatal("a refused save closed the form")
	}
	if entries, _ := store.List(memory.Global, ""); len(entries) != 0 {
		t.Fatalf("a refused save wrote %+v", entries)
	}
	st.desc.Set("How to build")
	a.saveMemoryEdit(store, memory.Global, "", rev)
	if st.open.Peek() {
		t.Fatal("a saved note left the form open")
	}
	if rev.Peek() != 1 {
		t.Fatalf("rev = %d, want 1", rev.Peek())
	}
	entries, _ := store.List(memory.Global, "")
	if len(entries) != 1 || entries[0].Name != "build-notes" || entries[0].Description != "How to build" || entries[0].Content != "Run go build." {
		t.Fatalf("saved notes = %+v", entries)
	}
	a.beginMemoryEdit(store, memory.Global, "", entries[0], false)
	if st.isNew.Peek() || st.name.Peek() != "build-notes" || st.desc.Peek() != "How to build" || st.content.Peek() != "Run go build." {
		t.Fatalf("edit form seeded %q / %q / %q", st.name.Peek(), st.desc.Peek(), st.content.Peek())
	}
	st.content.Set("Run go test ./...")
	a.saveMemoryEdit(store, memory.Global, "", rev)
	cur, err := store.Read(memory.Global, "", "build-notes")
	if err != nil || cur.Content != "Run go test ./..." {
		t.Fatalf("edited note = %+v, %v", cur, err)
	}
	a.cancelMemoryEdit()
	if st.open.Peek() {
		t.Fatal("Cancel left the form open")
	}
}

// TestSettingsMemoryAddsAndEditsNotes checks the memory card on the model
// page adds a note from the inline form, lists it, and edits it in place.
func TestSettingsMemoryAddsAndEditsNotes(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Add")
	tt.Frame()
	if !tt.HasText("New note") || !tt.HasText("Save note") {
		t.Fatalf("the new note form did not open: %q", tt.Texts())
	}
	if err := tt.Focus("Memory name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("new-note")
	if err := tt.Focus("Memory description"); err != nil {
		t.Fatal(err)
	}
	tt.Type("What the note holds")
	if err := tt.Focus("Memory content"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Remember this.")
	clickInSettings(t, tt, "Save note")
	tt.Frame()
	entries, _ := store.List(memory.Global, "")
	if len(entries) != 1 || entries[0].Name != "new-note" || entries[0].Description != "What the note holds" || entries[0].Content != "Remember this." {
		t.Fatalf("saved notes = %+v", entries)
	}
	if !tt.HasText("[user] new-note") || !tt.HasText("1 note") {
		t.Fatalf("the list did not redraw: %q", tt.Texts())
	}
	if tt.HasText("Save note") {
		t.Fatal("the form stayed open after save")
	}
	clickInSettings(t, tt, "Edit memory new-note")
	tt.Frame()
	if !tt.HasText("Edit note") {
		t.Fatalf("the edit form did not open: %q", tt.Texts())
	}
	if got := a.memoryEditUI().content.Peek(); got != "Remember this." {
		t.Fatalf("the edit form seeded content %q", got)
	}
	a.memoryEditUI().content.Set("Remember this. More.")
	clickInSettings(t, tt, "Save note")
	tt.Frame()
	cur, err := store.Read(memory.Global, "", "new-note")
	if err != nil || cur.Content != "Remember this. More." {
		t.Fatalf("edited note = %+v, %v", cur, err)
	}
	clickInSettings(t, tt, "Edit memory new-note")
	tt.Frame()
	clickInSettings(t, tt, "Cancel note")
	tt.Frame()
	if tt.HasText("Cancel note") || tt.HasText("Edit note") {
		t.Fatalf("the form stayed open after cancel: %q", tt.Texts())
	}
}
