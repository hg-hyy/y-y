// The activity strip above the composer: the deterministic self-description
// rotation and the capsule that names the running step and opens the
// trajectory.
package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestActivityCopyRotatesDeterministically checks the self-description is
// picked from the turn's id, holds for a full window, steps to the next
// entry at the window's end, and never repeats back to back.
func TestActivityCopyRotatesDeterministically(t *testing.T) {
	n := len(activityCopyPool)
	if n < 2 {
		t.Fatalf("the copy pool has %d entries, want at least 2", n)
	}
	began := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	for id := 1; id <= 20; id++ {
		start := activityStart(id)
		if start < 0 || start >= n {
			t.Fatalf("activityStart(%d) = %d, want 0..%d", id, start, n-1)
		}
		if again := activityStart(id); again != start {
			t.Fatalf("activityStart(%d) changed between calls: %d then %d", id, start, again)
		}
		first := activityLine(id, began, began)
		if first != activityLine(id, began, began.Add(3999*time.Millisecond)) {
			t.Fatalf("id %d: the copy changed inside its 4s window", id)
		}
		second := activityLine(id, began, began.Add(4*time.Second))
		if second == first {
			t.Fatalf("id %d: the copy repeated back to back at 4s", id)
		}
		prev := first
		for w := 1; w <= 2*n; w++ {
			cur := activityLine(id, began, began.Add(time.Duration(w)*4*time.Second))
			if cur == prev {
				t.Fatalf("id %d: window %d repeated the previous copy %q", id, w, cur)
			}
			prev = cur
		}
	}
}

// TestActivityStripShowsRunAndOpensTrajectory checks the strip above the
// composer names the running step and the rotating copy, and pressing it
// opens the run's trajectory.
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
	reply := a.turns.Peek()[1]
	want := activityLine(reply.id, reply.began, a.now.Peek())
	if !tt.HasText(want) {
		t.Fatalf("the strip lacks the rotating copy %q: %q", want, tt.Texts())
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
