package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// grow adds a paragraph to the answer the way a streaming model would: the
// agent's update path sets the text and pins the thread while it follows it.
func grow(t *testing.T, a *app, reply *turn, paragraph string) {
	t.Helper()
	reply.text.Set(reply.text.Peek() + paragraph)
	a.pinToEnd()
	a.c.Post(func() {}) // let the pin land in the window's own batch
}

func waitFrames(tt *ui.Tester) {
	for range 6 {
		tt.Advance(80 * time.Millisecond)
		tt.Frame()
	}
}

// TestFollowsEnd keeps the thread at its end as a long answer grows.
func TestFollowsEnd(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]

	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !a.list.AtEnd() {
		t.Fatal("the thread does not start at its end")
	}

	for range 6 {
		grow(t, a, reply, strings.Repeat("A paragraph of the answer, so the thread is taller than the window.\n\n", 4))
		waitFrames(tt)
	}
	if h := a.list.ContentHeight(); h <= 400 {
		t.Fatalf("the content is %v DIPs tall, too short to scroll", h)
	}
	if !a.list.AtEnd() {
		t.Fatal("the thread stopped following its end as the answer grew")
	}
}

// TestWheelScrolls scrolls a long answer with the wheel: up leaves the end,
// down comes back to it.
func TestWheelScrolls(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]

	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()
	for range 6 {
		grow(t, a, reply, strings.Repeat("A paragraph of the answer, so the thread is taller than the window.\n\n", 4))
		waitFrames(tt)
	}
	if !a.list.AtEnd() {
		t.Fatal("the thread did not follow its end")
	}

	at := ui.Point{X: 480, Y: 240}
	t.Logf("content=%.0f atEnd=%v", a.list.ContentHeight(), a.list.AtEnd())
	tt.Wheel(at, 0, -300, false, 0)
	waitFrames(tt)
	t.Logf("after wheel: atEnd=%v", a.list.AtEnd())
	if a.list.AtEnd() {
		t.Fatal("the wheel up did not scroll away from the end")
	}

	tt.Wheel(at, 0, 900, false, 0)
	waitFrames(tt)
	if !a.list.AtEnd() {
		t.Fatal("the wheel down did not come back to the end")
	}
}

// TestScrolledUpStaysPut keeps a reader scrolled up: growth of the answer must
// not pull the thread back to its end.
func TestScrolledUpStaysPut(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, true)
	reply := a.turns.Peek()[1]

	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()
	for range 6 {
		grow(t, a, reply, strings.Repeat("A paragraph of the answer, so the thread is taller than the window.\n\n", 4))
		waitFrames(tt)
	}

	at := ui.Point{X: 480, Y: 240}
	tt.Wheel(at, 0, -240, false, 0)
	waitFrames(tt)
	if a.list.AtEnd() {
		t.Fatal("the wheel up did not scroll away from the end")
	}

	grow(t, a, reply, strings.Repeat("More text as the answer streams in.\n\n", 20))
	waitFrames(tt)
	if a.list.AtEnd() {
		t.Fatal("growing the answer pulled the thread back to its end")
	}
}

// TestCommandScrollsToEnd keeps the thread at its end after a slash command:
// the answer is local, with no run streaming to scroll it.
func TestCommandScrollsToEnd(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	reply.done.Set(true)

	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()
	for range 6 {
		grow(t, a, reply, strings.Repeat("A paragraph of the answer, so the thread is taller than the window.\n\n", 4))
		waitFrames(tt)
	}
	if !a.list.AtEnd() {
		t.Fatal("the thread did not follow its end")
	}
	a.draft.Set("/help")
	a.send()
	waitFrames(tt)
	if !a.list.AtEnd() {
		t.Fatal("the command answer is not at the end")
	}
	if _, last := a.list.Visible(); last != len(a.turns.Peek()) {
		t.Fatalf("the command rows are not shown: last %d of %d", last, len(a.turns.Peek()))
	}
}
