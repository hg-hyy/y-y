package app

import (
	"math"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestScrollStartButton shows the pill that returns to the start of the
// message cut off at the top of the thread while the reader is part way
// through a long reply, and hides it once that message starts the view.
func TestScrollStartButton(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]

	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()
	// At the top of the thread the first message starts the view, so no
	// message is cut off above it.
	a.list.ScrollTo(0, s.Start)
	waitFrames(tt)
	if _, ok := tt.Find("Back to the start of this message"); ok {
		t.Fatal("the pill shows at the thread's top, where no message is cut off")
	}
	for range 6 {
		grow(t, a, reply, strings.Repeat("A paragraph of the answer, so the thread is taller than the window.\n\n", 4))
		waitFrames(tt)
	}
	a.scrollToEnd()
	waitFrames(tt)
	if !a.list.AtEnd() {
		t.Fatal("the thread did not follow its end")
	}
	// At the end of a reply taller than the window its start is above the
	// viewport: the pill shows at the top.
	btn, ok := tt.Find("Back to the start of this message")
	if !ok {
		t.Fatal("no back-to-start pill at the end of a long reply")
	}
	t.Logf("pill at %+v", btn)
	if btn.W <= btn.H || btn.H < 26 || btn.H > 40 {
		t.Fatalf("the pill is %vx%v DIPs, want a wide 32 DIP pill", btn.W, btn.H)
	}
	lb := a.list.Bounds()
	if btn.Center().Y > lb.Y+80 {
		t.Fatalf("the pill sits at %+v, not near the top of the thread %+v", btn, lb)
	}
	if math.Abs(float64(btn.Center().X-(lb.X+lb.W/2))) > 2 {
		t.Fatalf("the pill is at x %v, not centred in the thread %+v", btn.Center().X, lb)
	}

	if err := tt.Click("Back to the start of this message"); err != nil {
		t.Fatalf("click the back-to-start pill: %v", err)
	}
	waitFrames(tt)
	if _, ok := tt.Find("Back to the start of this message"); ok {
		t.Fatal("the pill still shows after going back to the start of the message")
	}
	if a.list.AtEnd() {
		t.Fatal("the thread is still at its end after going back to the start of the reply")
	}
	if _, ok := tt.Find("Scroll to the latest message"); !ok {
		t.Fatal("no scroll-to-end button after going back to the start of the reply")
	}
	if first, _ := a.list.Visible(); first != 1 {
		t.Fatalf("the thread shows row %d at its top, want the reply (1)", first)
	}
	// The thread stopped following its end: a reply growing on keeps the
	// start of the message where the reader asked for it.
	grow(t, a, reply, strings.Repeat("More text as the answer streams in.\n\n", 4))
	waitFrames(tt)
	if a.list.AtEnd() {
		t.Fatal("the thread followed its end again after going back to the start of the message")
	}
	if _, ok := tt.Find("Back to the start of this message"); ok {
		t.Fatal("the pill came back after the reply grew below the reader")
	}

	// Scrolling on into the reply brings the pill back; going back to the
	// thread's top hides it, since the first message starts there.
	tt.Wheel(ui.Point{X: 480, Y: 240}, 0, 200, false, 0)
	waitFrames(tt)
	if _, ok := tt.Find("Back to the start of this message"); !ok {
		t.Fatal("the pill does not come back once the reply is scrolled into")
	}
	a.list.ScrollTo(0, s.Start)
	waitFrames(tt)
	if _, ok := tt.Find("Back to the start of this message"); ok {
		t.Fatal("the pill shows at the thread's top, where no message is cut off")
	}
}
