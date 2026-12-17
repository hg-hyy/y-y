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
