package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestQuestionsRail hovers the strip at the thread's edge, finds the panel of
// questions, and jumps to one of them.
func TestQuestionsRail(t *testing.T) {
	isolateProfile(t)
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	rail := ui.Point{X: 1104, Y: 300}
	tt.MoveTo(rail)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if !a.navOpen.Peek() {
		t.Fatal("the rail did not open its panel")
	}
	if !tt.HasText("QUESTIONS") {
		t.Fatalf("no panel: %q", tt.Texts())
	}
	if err := tt.Click("Go to the question"); err != nil {
		t.Fatal(err)
	}
	if a.navOpen.Peek() {
		t.Fatal("the panel stayed open after a jump")
	}
}
