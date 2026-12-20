package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// raisedNotice is one notification a test's notifier saw.
type raisedNotice struct {
	n       notice
	onClick func()
}

// captureNotices replaces the notifier with one that records what yy raises.
func captureNotices(a *app) *[]raisedNotice {
	got := &[]raisedNotice{}
	a.notifier = func(n notice, onClick func()) {
		*got = append(*got, raisedNotice{n: n, onClick: onClick})
	}
	return got
}

// noticeByID finds a raised notification of a kind.
func noticeByID(got []raisedNotice, id string) (raisedNotice, bool) {
	for _, r := range got {
		if r.n.ID == id {
			return r, true
		}
	}
	return raisedNotice{}, false
}

// TestTurnDoneNotifiesWhenHidden checks that a reply finishing while the
// window is out of sight raises a notification with the chat's title.
func TestTurnDoneNotifiesWhenHidden(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hello back"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	got := captureNotices(a)
	a.isForeground = func() bool { return false }

	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)

	if len(*got) != 1 {
		t.Fatalf("raised %d notifications, want 1: %+v", len(*got), *got)
	}
	r := (*got)[0]
	if r.n.ID != noticeTurnDone || r.n.Title != "Reply ready" {
		t.Fatalf("notification = %+v, want a reply-ready notice", r.n)
	}
	if !strings.Contains(r.n.Body, "first question") {
		t.Fatalf("notification body %q does not name the chat", r.n.Body)
	}
	if r.onClick == nil {
		t.Fatal("the notification has no click handler")
	}
}

// TestTurnDoneQuietInForeground checks that a reply finishing in the chat on
// show, with the window in front, raises no notification.
func TestTurnDoneQuietInForeground(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hello back"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	got := captureNotices(a)
	a.isForeground = func() bool { return true }

	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)

	if len(*got) != 0 {
		t.Fatalf("raised %d notifications in the foreground, want none: %+v", len(*got), *got)
	}
}

// TestNotificationOpensTheChat checks that a reply finishing in another chat
// raises a notification, and clicking it brings the window back on that chat.
func TestNotificationOpensTheChat(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "slow answer", delay: 400 * time.Millisecond})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	got := captureNotices(a)
	a.isForeground = func() bool { return true }

	sendPrompt(t, tt, "chat A question")
	waitRequests(t, tt, fm, 1)
	chatA := a.cur
	if chatA == nil {
		t.Fatal("no chat was open")
	}
	// Move to a fresh chat while the first one is still answering.
	a.newChat()
	tt.Frame()
	if a.cur == chatA {
		t.Fatal("the window did not move to the new chat")
	}

	deadline := time.Now().Add(10 * time.Second)
	for len(*got) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if len(*got) != 1 {
		t.Fatalf("raised %d notifications, want 1: %+v", len(*got), *got)
	}
	if !strings.Contains((*got)[0].n.Body, "chat A question") {
		t.Fatalf("notification body %q does not name the first chat", (*got)[0].n.Body)
	}
	(*got)[0].onClick()
	tt.Frame()
	if a.cur != chatA {
		t.Fatal("clicking the notification did not open the chat that finished")
	}
	if a.active.Peek() != chatA.id {
		t.Fatalf("active chat = %d, want %d", a.active.Peek(), chatA.id)
	}
}

// TestApprovalNoticeOnlyWhenHidden checks that the approval notification is
// raised only when the window is out of sight, and names the call.
func TestApprovalNoticeOnlyWhenHidden(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	got := captureNotices(a)
	call := approval.Call{Name: "fetch_url", Arguments: `{"url":"http://127.0.0.1/x"}`}

	a.isForeground = func() bool { return true }
	a.notifyApproval(call)
	if len(*got) != 0 {
		t.Fatalf("raised %d approval notices in the foreground, want none", len(*got))
	}

	a.isForeground = func() bool { return false }
	a.notifyApproval(call)
	if len(*got) != 1 {
		t.Fatalf("raised %d approval notices in the background, want 1", len(*got))
	}
	r := (*got)[0]
	if r.n.ID != noticeApproval || r.n.Title != "Approval needed" || !strings.Contains(r.n.Body, "fetch_url") {
		t.Fatalf("notification = %+v, want an approval notice naming fetch_url", r.n)
	}
	if r.onClick == nil {
		t.Fatal("the approval notification has no click handler")
	}
}

// TestApprovalDialogNotifiesWhenHidden runs a tool call waiting for approval
// with the window out of sight: a notification is raised, and answering the
// dialog lets the turn finish.
func TestApprovalDialogNotifiesWhenHidden(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	got := captureNotices(a)
	a.isForeground = func() bool { return false }

	sendPrompt(t, tt, "read the page")
	waitDialog(t, tt, a)
	if _, ok := noticeByID(*got, noticeApproval); !ok {
		t.Fatalf("no approval notification was raised: %+v", *got)
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatalf("deny: %v", err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestQuestionDialogNotifiesWhenHidden runs an ask_user call with the window
// out of sight: a notification carries the question, and answering the
// dialog lets the turn finish.
func TestQuestionDialogNotifiesWhenHidden(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: `{"question":"Which color?","options":["red","blue"]}`}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	got := captureNotices(a)
	a.isForeground = func() bool { return false }

	sendPrompt(t, tt, "pick a color")
	waitUserAsk(t, tt, a)
	r, ok := noticeByID(*got, noticeQuestion)
	if !ok {
		t.Fatalf("no question notification was raised: %+v", *got)
	}
	if !strings.Contains(r.n.Body, "Which color?") {
		t.Fatalf("notification body %q does not carry the question", r.n.Body)
	}
	if r.onClick == nil {
		t.Fatal("the question notification has no click handler")
	}
	if err := tt.Click("blue"); err != nil {
		t.Fatalf("pick: %v", err)
	}
	if err := tt.Click("Send answer"); err != nil {
		t.Fatalf("answer: %v", err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestTruncateNotice checks that notification bodies fold to one line and
// are cut short with an ellipsis.
func TestTruncateNotice(t *testing.T) {
	if got := truncateNotice("  one\n two\tthree  "); got != "one two three" {
		t.Fatalf("truncateNotice folded to %q", got)
	}
	long := strings.Repeat("字", noticeBodyMax+30)
	got := truncateNotice(long)
	r := []rune(got)
	if len(r) != noticeBodyMax || !strings.HasSuffix(got, "…") {
		t.Fatalf("truncateNotice cut to %d runes (%q...), want %d ending in …", len(r), got[:min(10, len(got))], noticeBodyMax)
	}
}
