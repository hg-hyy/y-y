package app

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestInputHistoryStepsAndCaps checks the history keeps only the newest
// inputHistoryMax entries, ignores an empty message and a repeated one, and
// steps older and newer back to the draft browsing started from.
func TestInputHistoryStepsAndCaps(t *testing.T) {
	var h inputHistory
	if h.browsing() {
		t.Fatal("the zero value of inputHistory reports browsing")
	}
	h.record("")
	for i := 0; i < 25; i++ {
		h.record("msg " + strconv.Itoa(i))
	}
	if len(h.items) != inputHistoryMax || h.items[0] != "msg 5" || h.items[len(h.items)-1] != "msg 24" {
		t.Fatalf("items = %v, want msg 5..msg 24", h.items)
	}
	h.record("msg 24")
	if len(h.items) != inputHistoryMax {
		t.Fatalf("a repeated message was recorded twice: %d items", len(h.items))
	}
	text, ok := h.step(-1, "draft")
	if !ok || text != "msg 24" {
		t.Fatalf("first Up = %q, %v; want msg 24", text, ok)
	}
	text, ok = h.step(-1, "")
	if !ok || text != "msg 23" {
		t.Fatalf("second Up = %q, %v; want msg 23", text, ok)
	}
	for i := 0; i < 30; i++ {
		text, ok = h.step(-1, "")
	}
	if !ok || text != "msg 5" {
		t.Fatalf("Up at the oldest = %q, %v; want msg 5", text, ok)
	}
	for i := 0; i < inputHistoryMax; i++ {
		text, ok = h.step(1, "")
	}
	if !ok || text != "draft" || h.browsing() {
		t.Fatalf("Down past the newest = %q, %v, browsing %v; want the draft back", text, ok, h.browsing())
	}
	if _, ok := h.step(1, ""); ok {
		t.Fatal("Down with no browsing started a walk")
	}
}

// TestComposerUpRecallsSentMessages checks Up in the composer recalls the
// messages sent in this session, newest first, Down steps back to the draft
// that was there before, and a key typed ends the walk.
func TestComposerUpRecallsSentMessages(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "one"},
		modelTurn{text: "two"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)

	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := a.draft.Peek(); got != "second question" {
		t.Fatalf("first Up = %q, want the last sent message", got)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := a.draft.Peek(); got != "first question" {
		t.Fatalf("second Up = %q, want the message before it", got)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := a.draft.Peek(); got != "second question" {
		t.Fatalf("Down = %q, want the newer message", got)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("Down past the newest = %q, want the empty draft back", got)
	}

	// A draft already typed is kept while stepping and comes back after the
	// newest message; typing while browsing ends the walk.
	tt.Type("typing")
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := a.draft.Peek(); got != "second question" {
		t.Fatalf("Up from a typed draft = %q, want the last sent message", got)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := a.draft.Peek(); got != "typing" {
		t.Fatalf("Down past the newest = %q, want the typed draft back", got)
	}
}
