package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestQuestionsRail hovers the strip at the thread's edge, finds the panel of
// questions, and jumps to one of them.
func TestQuestionsRail(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	// The right edge away from the marks must stay quiet: only the middle
	// band of the rail opens the panel.
	tt.MoveTo(ui.Point{X: 1104, Y: 60})
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if a.navOpen.Peek() {
		t.Fatal("the top of the right edge opened the panel")
	}
	tt.MoveTo(railHoverPoint(t, tt))
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if !a.navOpen.Peek() {
		t.Fatal("the rail did not open its panel")
	}
	if tt.HasText("QUESTIONS") {
		t.Fatalf("the panel still has its header: %q", tt.Texts())
	}
	if err := tt.Click("Go to the question"); err != nil {
		t.Fatal(err)
	}
	if a.navOpen.Peek() {
		t.Fatal("the panel stayed open after a jump")
	}
}

// TestQuestionsRailHoverSync checks the rail marks are slim dashes, and that
// hovering a row in the panel lights its mark and makes it longer, then puts
// it back when the pointer leaves.
func TestQuestionsRailHoverSync(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	// A second question gives the rail two marks.
	turns := a.turns.Peek()
	second := &turn{
		id:    3,
		conv:  a.cur.id,
		mine:  true,
		text:  ui.NewSignal("And the follow-up?"),
		done:  ui.NewSignal(true),
		err:   ui.NewSignal(""),
		steps: ui.NewSignalFunc[[]*step](nil, nil),
		began: time.Now(),
	}
	a.ids = 4
	a.turns.Set(append(turns, second))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	marks := scanRailMarks(tt.Image())
	if len(marks) != 2 {
		t.Fatalf("rail marks = %+v, want 2", marks)
	}
	for _, m := range marks {
		if m.accent {
			t.Fatalf("a mark is highlighted before any hover: %+v", marks)
		}
		if m.height > 3 {
			t.Fatalf("mark height = %d, want a slim dash: %+v", m.height, marks)
		}
		// The rail sits left of the scroll bar's track (12 DIP at the
		// window's right edge), so the bar never covers the marks.
		if limit := tt.Image().Rect.Dx() - int(12*float32(tt.Image().Rect.Dx())/1120); m.x+m.width > limit {
			t.Fatalf("mark ends at x=%d, under the scroll bar (limit %d): %+v", m.x+m.width, limit, m)
		}
	}
	baseW := marks[0].width

	// Hovering the strip opens the panel; hovering its first row lights the
	// first mark and makes it longer.
	tt.MoveTo(railHoverPoint(t, tt))
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if !a.navOpen.Peek() {
		t.Fatal("the rail did not open its panel")
	}
	if err := tt.Hover("Go to the question"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.navHover.Peek(); got != turns[0].id {
		t.Fatalf("hovered question = %d, want %d", got, turns[0].id)
	}
	marks = scanRailMarks(tt.Image())
	if len(marks) != 2 {
		t.Fatalf("rail marks = %+v, want 2", marks)
	}
	if !marks[0].accent {
		t.Fatalf("the hovered question's mark did not light up: %+v", marks)
	}
	if marks[1].accent {
		t.Fatalf("an unhovered mark lit up: %+v", marks)
	}
	if marks[0].width <= baseW*3/2 {
		t.Fatalf("hovered mark width = %d, want longer than %d", marks[0].width, baseW)
	}
	if marks[1].width != baseW {
		t.Fatalf("unhovered mark width = %d, want %d", marks[1].width, baseW)
	}

	// Leaving closes the panel and puts the mark back.
	tt.MoveTo(ui.Point{X: 300, Y: 300})
	tt.Frame()
	time.Sleep(300 * time.Millisecond)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if a.navOpen.Peek() || a.navHover.Peek() != 0 {
		t.Fatalf("after leaving: open=%v hover=%d", a.navOpen.Peek(), a.navHover.Peek())
	}
	marks = scanRailMarks(tt.Image())
	if len(marks) != 2 || marks[0].accent || marks[0].width != baseW {
		t.Fatalf("the mark stayed highlighted after leaving: %+v", marks)
	}
}

// railHoverPoint is a point inside the rail's middle band, just below the
// last mark: on the rail, off the marks themselves.
func railHoverPoint(t *testing.T, tt *ui.Tester) ui.Point {
	t.Helper()
	marks := scanRailMarks(tt.Image())
	if len(marks) == 0 {
		t.Fatal("no rail marks")
	}
	scale := float32(tt.Image().Rect.Dx()) / 1120
	last := marks[len(marks)-1]
	return ui.Point{X: 1104, Y: float32(last.y+last.height)/scale + 16}
}

// railMark is one mark found at the thread's right edge: its top row, widest
// run, rows it covers, and whether it shows in the accent.
type railMark struct {
	y, x, width, height int
	accent              bool
}

// scanRailMarks finds the marks of the question rail in the image: runs of
// rows at the right edge holding faint or accent pixels.
func scanRailMarks(img *image.RGBA) []railMark {
	b := img.Rect
	scale := float32(b.Dx()) / 1120
	x0 := b.Max.X - int(50*scale)
	var marks []railMark
	var cur railMark
	in := false
	for y := b.Min.Y; y < b.Max.Y; y++ {
		width, accent, faint := 0, 0, 0
		left := -1
		for x := x0; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			hit := false
			switch {
			case c.B > 200 && int(c.B)-int(c.R) > 60:
				accent++
				hit = true
			case c.R > 90 && c.R < 180 && absDiff(int(c.R), int(c.G)) < 12 && int(c.B)-int(c.R) < 30:
				faint++
				hit = true
			}
			if hit {
				width++
				if left < 0 {
					left = x
				}
			}
		}
		if width >= int(3*scale) {
			if !in {
				cur = railMark{y: y, x: left}
				in = true
			}
			if left >= 0 && left < cur.x {
				cur.x = left
			}
			cur.height++
			if width > cur.width {
				cur.width = width
			}
			if accent > faint {
				cur.accent = true
			}
			continue
		}
		if in {
			marks = append(marks, cur)
			in = false
		}
	}
	if in {
		marks = append(marks, cur)
	}
	// Keep the dashes: a run at least as tall as a mark and clearly wider
	// than a glyph stroke.
	out := marks[:0]
	for _, m := range marks {
		if m.height >= int(2*scale) && m.width >= int(8*scale) {
			out = append(out, m)
		}
	}
	return out
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// TestQuestionsRailKeepsClearOfMessages checks the rail does not sit over
// the reader's messages when the chat column is narrow (the panel open):
// the thread keeps room on its right for the rail.
func TestQuestionsRailKeepsClearOfMessages(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	a.panel.Set(true)
	a.panelTab.Set(tabWeb)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	question := "Why did signups drop last week? Check the funnel and the release notes."
	r, ok := tt.Find(question)
	if !ok {
		t.Fatalf("no message bubble for %q: %q", question, tt.Texts())
	}
	// The bubble pads its text 14 on the right; the rail starts navRailInset
	// plus navRailW left of the room's right edge.
	roomRight := float32(1200 - defaultPanelWidth - 1)
	bubbleRight := r.X + r.W + 14
	railLeft := roomRight - navRailInset - navRailW
	if bubbleRight > railLeft {
		t.Fatalf("message bubble ends at %.0f, under the rail from %.0f", bubbleRight, railLeft)
	}
}
