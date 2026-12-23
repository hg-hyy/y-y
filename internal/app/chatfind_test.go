package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestChatFindCtrlF checks that Ctrl+F opens the in-chat find bar instead
// of filling /search into the composer, and that Ctrl+Shift+F still puts
// /search in the composer for global search.
func TestChatFindCtrlF(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	if !a.findUI().open.Peek() {
		t.Fatal("Ctrl+F did not open the in-chat find bar")
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("Ctrl+F put %q in the composer, want the find bar instead", got)
	}
	if !tt.Focused("Find in chat") {
		t.Fatalf("the find field does not have the focus: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.findUI().open.Peek() {
		t.Fatal("Escape did not close the find bar")
	}
	if !tt.Focused("Ask a follow up") {
		t.Fatal("closing the find bar did not give the composer the focus back")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyF)
	tt.Frame()
	if got := a.draft.Peek(); got != "/search " {
		t.Fatalf("Ctrl+Shift+F put %q in the composer, want /search ", got)
	}
}

// TestChatFindMatchesStepsAndCount checks finding in the chat on show: the
// count n/m, Enter and Shift+Enter stepping through matches, the turn
// highlight and jump, and the no-match message.
func TestChatFindMatchesStepsAndCount(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	writeSearchSession(t, "s-find", "Find chat", false, now, 2,
		`{"role":"user","contents":[{"type":"text","text":"first zebra question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"an answer with zebra and zebra again"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"second question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"nothing to see"}]}`)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-find" {
		t.Fatalf("the restored chat is not on show: %v", a.cur)
	}
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	tt.Type("zebra")
	tt.Frame()
	st := a.findUI()
	hits := st.hits.Peek()
	if len(hits) != 3 {
		t.Fatalf("hits = %+v, want 3 occurrences", hits)
	}
	if got := a.findCount(); got != "1/3" {
		t.Fatalf("count = %q, want 1/3", got)
	}
	if !tt.HasText("1/3") {
		t.Fatalf("the bar does not show the count: %v", tt.Texts())
	}
	if a.pinned {
		t.Fatal("the first match did not scroll the thread to its turn")
	}
	firstTurn := st.cur.Peek()
	if firstTurn == 0 {
		t.Fatal("no turn is highlighted for the first match")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.findCount(); got != "2/3" {
		t.Fatalf("after Enter count = %q, want 2/3", got)
	}
	if st.cur.Peek() == firstTurn {
		t.Fatal("Enter on the second occurrence did not move to the reply's turn")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.findCount(); got != "3/3" {
		t.Fatalf("after second Enter count = %q, want 3/3", got)
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if got := a.findCount(); got != "2/3" {
		t.Fatalf("after Shift+Enter count = %q, want 2/3", got)
	}
	if !st.open.Peek() {
		t.Fatal("stepping closed the find bar")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if st.open.Peek() || st.cur.Peek() != 0 {
		t.Fatalf("Escape left the find bar open or highlighted: open=%v cur=%d", st.open.Peek(), st.cur.Peek())
	}

	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	tt.Type("no-such-word-here")
	tt.Frame()
	if len(st.hits.Peek()) != 0 {
		t.Fatalf("hits = %+v, want none", st.hits.Peek())
	}
	if got := a.findCount(); got != "No matches" {
		t.Fatalf("count = %q, want No matches", got)
	}
	if !tt.HasText("No matches") {
		t.Fatalf("the bar does not show the no-match message: %v", tt.Texts())
	}
	if st.cur.Peek() != 0 {
		t.Fatalf("a missing match left turn %d highlighted", st.cur.Peek())
	}
}
