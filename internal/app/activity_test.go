// The activity strip above the composer: the capsule that names the running
// step and opens the trajectory.
package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestActivityStripShowsRunAndOpensTrajectory checks the strip above the
// composer names the running step, carries no self-description of its own,
// and pressing it opens the run's trajectory.
func TestActivityStripShowsRunAndOpensTrajectory(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if _, ok := tt.Find("Run activity"); !ok {
		t.Fatalf("no activity strip while the run is in flight: %q", tt.Texts())
	}
	if !tt.HasText("Working for 15s") || !tt.HasText("Writing a short summary") {
		t.Fatalf("the strip does not name the running step: %q", tt.Texts())
	}
	for _, gone := range []string{"Checking the details", "正在核对细节", "Taking a careful look", "正在仔细看一遍"} {
		if tt.HasText(gone) {
			t.Fatalf("the strip still carries the self-description %q: %q", gone, tt.Texts())
		}
	}
	if err := tt.Click("Run activity"); err != nil {
		t.Fatalf("press the activity strip: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !a.trajOpen.Peek() {
		t.Fatal("pressing the activity strip did not open the trajectory")
	}
	if !tt.HasText("Run trajectory") || !tt.HasText("in progress") {
		t.Fatalf("the trajectory dialog does not show the running turn: %q", tt.Texts())
	}
}

// TestActivityStripHiddenWhenIdle checks no strip shows once the reply is
// finished, so it does not push the composer down.
func TestActivityStripHiddenWhenIdle(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	shortReply(a)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find("Run activity"); ok {
		t.Fatalf("the activity strip shows with no run in flight: %q", tt.Texts())
	}
	if texts := strings.Join(tt.Texts(), "|"); strings.Contains(texts, "Working for") {
		t.Fatalf("a running line shows with no run in flight: %q", texts)
	}
}
