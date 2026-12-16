package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestCodeBlockScrolls wheels over a code block: it must scroll the thread,
// not be swallowed by the block's own sideways scrolling.
func TestCodeBlockScrolls(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	reply.text.Set(sampleCode)

	tt := ui.NewTester(a.view, 960, 520)
	defer tt.Close()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !a.list.AtEnd() {
		t.Fatal("the thread did not start at its end")
	}

	// The code block sits in the middle of the answer.
	over := ui.Point{X: 480, Y: 300}
	tt.Wheel(over, 0, -300, false, 0)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.list.AtEnd() {
		t.Fatal("the wheel over the code block did not scroll the thread")
	}
}
