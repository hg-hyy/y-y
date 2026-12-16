package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// waitRequests frames the window until the fake model has been called n times.
func waitRequests(t *testing.T, tt *ui.Tester, fm *fakeModel, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if fm.requests() >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the model was called %d times, want %d", fm.requests(), n)
}

// queuedTexts is the chat's waiting messages as plain strings.
func queuedTexts(a *app) []string {
	var out []string
	for _, q := range a.queued.Peek() {
		out = append(out, q.text)
	}
	return out
}

// pendingTexts is the session's injection queue as plain strings.
func pendingTexts(t *testing.T, a *app) []string {
	t.Helper()
	sess := a.model.getSession(a.cur.id)
	if sess == nil {
		t.Fatal("the chat has no session")
	}
	pending, err := sess.PendingMessages()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range pending {
		if m != nil {
			out = append(out, m.Contents.Text())
		}
	}
	return out
}

// waitIdle frames the window until no run is in flight, so the test ends
// after the chat has written its session files.
func waitIdle(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for a.busy.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.busy.Peek() {
		t.Fatal("the run did not finish")
	}
	tt.Frame()
}

// TestSteerQueueShowsAndClears types a message while the run is in flight:
// the composer lists it above the field, and the list empties as soon as the
// agent picks the message up for its next model call.
func TestSteerQueueShowsAndClears(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 600 * time.Millisecond},
		modelTurn{text: "second answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "steer me")
	if got := queuedTexts(a); len(got) != 1 || got[0] != "steer me" {
		t.Fatalf("queued = %v, want the steer waiting", got)
	}
	tt.Frame()
	if !tt.HasText("Queued · sent with the next model call") || !tt.HasText("steer me") {
		t.Fatalf("the composer does not list the queued message: %q", tt.Texts())
	}

	waitRequests(t, tt, fm, 2)
	deadline := time.Now().Add(10 * time.Second)
	for len(queuedTexts(a)) > 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v after the agent picked the message up, want none", got)
	}
	tt.Frame()
	if tt.HasText("Queued · sent with the next model call") {
		t.Fatalf("the queue list stayed after the pickup: %q", tt.Texts())
	}
	waitIdle(t, tt, a)
}

// TestQueuedMessageCanBeRemoved drops one of two waiting messages with its ×:
// it leaves the list and the session's injection queue, and the next model
// call sees only the one that stayed.
func TestQueuedMessageCanBeRemoved(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 900 * time.Millisecond},
		modelTurn{text: "second answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "keep me")
	typeEnter(t, tt, "drop me")
	tt.Frame()
	if err := tt.Click("Remove queued message: drop me"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := queuedTexts(a); len(got) != 1 || got[0] != "keep me" {
		t.Fatalf("queued = %v after the removal, want only keep me", got)
	}
	if got := pendingTexts(t, a); len(got) != 1 || got[0] != "keep me" {
		t.Fatalf("session pending = %v after the removal, want only keep me", got)
	}

	waitRequests(t, tt, fm, 2)
	users := userTextsOf(fm.bodyAt(1))
	if len(users) == 0 || users[len(users)-1] != "keep me" {
		t.Fatalf("second request user texts = %v, want keep me last", users)
	}
	for _, u := range users {
		if u == "drop me" {
			t.Fatalf("second request user texts = %v, want the removed message gone", users)
		}
	}
	waitIdle(t, tt, a)
}

// TestQueuedMessagesAreDroppedWhenRunEnds stops a run while a steer waits:
// the unsent message is dropped from the session's queue, the list empties,
// and a toast says so.
func TestQueuedMessagesAreDroppedWhenRunEnds(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow answer", delay: 5 * time.Second},
		modelTurn{text: "should not be reached"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "late message")
	if got := queuedTexts(a); len(got) != 1 || got[0] != "late message" {
		t.Fatalf("queued = %v, want the late message waiting", got)
	}
	typeEnter(t, tt, "/stop")
	waitTurnDone(t, tt, a, 2)
	if a.busy.Peek() {
		t.Fatal("still busy after /stop")
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(queuedTexts(a)) > 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v after the run ended, want none", got)
	}
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v after the run ended, want none", got)
	}
	tt.Frame()
	if !tt.HasText("Dropped 1 unsent queued message") {
		t.Fatalf("the drop toast is missing: %q", tt.Texts())
	}
}
