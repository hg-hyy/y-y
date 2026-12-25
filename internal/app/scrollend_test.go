package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestScrollEndButton shows the button that returns to the latest message
// while the thread is scrolled away from its end; clicking it goes back to
// the end and follows it again.
func TestScrollEndButton(t *testing.T) {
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
	if _, ok := tt.Find("Scroll to the latest message"); ok {
		t.Fatal("the button shows while the thread is at its end")
	}

	tt.Wheel(ui.Point{X: 480, Y: 240}, 0, -300, false, 0)
	waitFrames(tt)
	if a.list.AtEnd() {
		t.Fatal("the wheel up did not scroll away from the end")
	}
	btn, ok := tt.Find("Scroll to the latest message")
	if !ok {
		t.Fatal("no scroll-to-end button while scrolled away from the end")
	}
	t.Logf("button at %+v", btn)
	if btn.W < 30 || btn.W > 42 || btn.H < 30 || btn.H > 42 {
		t.Fatalf("the button is %vx%v DIPs, want a 36 DIP circle", btn.W, btn.H)
	}
	if btn.Center().Y < 260 {
		t.Fatalf("the button sits at %+v, not near the bottom of the thread", btn)
	}
	if err := tt.Click("Scroll to the latest message"); err != nil {
		t.Fatalf("click the scroll-to-end button: %v", err)
	}
	waitFrames(tt)
	if !a.list.AtEnd() {
		t.Fatal("clicking the button did not go back to the end")
	}
	if !a.pinned {
		t.Fatal("clicking the button did not start following the end again")
	}
	if _, ok := tt.Find("Scroll to the latest message"); ok {
		t.Fatal("the button still shows after going back to the end")
	}

	// Following again: growth keeps the thread at its end, and scrolling
	// up brings the button back.
	grow(t, a, reply, strings.Repeat("More text as the answer streams in.\n\n", 20))
	waitFrames(tt)
	if !a.list.AtEnd() {
		t.Fatal("the thread stopped following its end after the button")
	}
	tt.Wheel(ui.Point{X: 480, Y: 240}, 0, -200, false, 0)
	waitFrames(tt)
	if _, ok := tt.Find("Scroll to the latest message"); !ok {
		t.Fatal("the button does not come back when scrolled away again")
	}
}
