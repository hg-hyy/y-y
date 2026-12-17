package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSlashCompletion completes a / command with Tab or Enter and moves in
// the / menu with Up and Down.
func TestSlashCompletion(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}

	// Tab completes the one match, ready for arguments.
	tt.Type("/he")
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if got := a.draft.Peek(); got != "/help " {
		t.Fatalf("draft after Tab = %q, want %q", got, "/help ")
	}

	// Down moves the selection; Enter fills it instead of sending a prefix.
	a.draft.Set("/")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.draft.Peek(); got != "/clear " {
		t.Fatalf("draft after Down and Enter = %q, want %q", got, "/clear ")
	}

	// A draft that already names a command exactly is left for Enter to run.
	a.draft.Set("/help")
	tt.Frame()
	if a.completeSlash() {
		t.Fatalf("completeSlash changed an exact command: %q", a.draft.Peek())
	}
}

// TestSlashMenuFollowsTheWordTyped checks that the / menu narrows as the
// word typed changes, that completing leaves the caret at the end so the
// arguments go after the command, and that the list scrolls inside its own
// box rather than drawing over the composer.
func TestSlashMenuFollowsTheWordTyped(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}

	// The menu shows what matches the word typed, not what matched "/".
	tt.Type("/")
	tt.Frame()
	if !tt.HasText("/new") || !tt.HasText("/rewind-files") {
		t.Fatalf("the / menu is missing commands: %q", tt.Texts())
	}
	tt.Type("do")
	tt.Frame()
	if len(a.slashMatches()) != 1 || !tt.HasText("/doctor") {
		t.Fatalf("after /do the menu offers %q, want only /doctor", tt.Texts())
	}
	if tt.HasText("/new") {
		t.Fatalf("the / menu still lists /new after /do: %q", tt.Texts())
	}

	// Tab completes /doctor with the caret at the end, ready for arguments.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if got := a.draft.Peek(); got != "/doctor " {
		t.Fatalf("draft after Tab = %q, want %q", got, "/doctor ")
	}
	if start, end := a.field.TextSelection(); start != 8 || end != 8 {
		t.Fatalf("caret after Tab = %d..%d, want 8..8", start, end)
	}
	tt.Type("x")
	tt.Frame()
	if got := a.draft.Peek(); got != "/doctor x" {
		t.Fatalf("typing after completion gave %q, want %q", got, "/doctor x")
	}

	// The whole list stays inside its box: Down brings the last item into
	// view above the field, and clicking it fills the composer.
	a.draft.Set("/")
	tt.Frame()
	if _, ok := tt.Find("Ask a follow up"); !ok {
		t.Fatal("the composer field is not shown")
	}
	for range len(a.slashMatches()) - 1 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	last := a.slashMatches()[len(a.slashMatches())-1].Name
	if err := tt.Click(last); err != nil {
		t.Fatalf("click %s: %v", last, err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != last+" " {
		t.Fatalf("draft after clicking %s = %q, want %q", last, got, last+" ")
	}
}
