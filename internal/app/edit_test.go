package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestEditButtonAfterTime checks that a user's message keeps its time on the
// left of its actions: copy then edit, all on one row after the message.
func TestEditButtonAfterTime(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	hoverOwnMessage(t, tt) // hover the message to reveal actions
	tt.Frame()

	var timeX, copyX, editX float32
	found := 0
	for _, ai := range tt.AccessAll() {
		switch {
		case ai.Name == "Copy message":
			copyX, found = ai.Bounds.X, found|1
		case ai.Name == "Edit message":
			editX, found = ai.Bounds.X, found|2
		case len(ai.Name) == 5 && ai.Name[2] == ':' && ai.Bounds.Y < 200:
			timeX, found = ai.Bounds.X, found|4
		}
	}
	if found != 7 {
		t.Fatalf("missing time/copy/edit on the message (mask %d)", found)
	}
	if !(timeX < copyX && copyX < editX) {
		t.Fatalf("actions are not after the time: time %.0f, copy %.0f, edit %.0f", timeX, copyX, editX)
	}
}

// TestInlineEditResend edits a message where it sits and resends it: the old
// answer is dropped and a fresh one takes its place.
func TestInlineEditResend(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: chatTestServer(t), APIKey: "test", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	hoverOwnMessage(t, tt)
	tt.Frame()
	if err := tt.Click("Edit message"); err != nil {
		t.Fatalf("open edit: %v", err)
	}
	tt.Frame()
	if a.editID.Peek() == 0 {
		t.Fatal("the editor did not open in place")
	}
	if !tt.HasText("Cancel") || !tt.HasText("Send") {
		t.Fatalf("no edit controls: %q", tt.Texts())
	}

	a.editText.Set("A new question")
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("send edit: %v", err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		turns := a.turns.Peek()
		if len(turns) == 2 && turns[1].done.Peek() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	turns := a.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("%d turns after resend, want 2 (old answer dropped)", len(turns))
	}
	if !strings.Contains(turns[0].text.Peek(), "A new question") {
		t.Fatalf("edited text not saved: %q", turns[0].text.Peek())
	}
	if a.editID.Peek() != 0 {
		t.Fatal("the editor stayed open after sending")
	}
	if turns[1].err.Peek() != "" {
		t.Fatalf("the resent answer failed: %s", turns[1].err.Peek())
	}
}

// TestResendKeepsEarlierContext edits a later message and sends it again:
// the turns before it stay in the transcript and are sent to the model, so
// the model still knows the conversation, and the chat keeps its name and
// turn count.
func TestResendKeepsEarlierContext(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "second answer"},
		modelTurn{text: "third answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first question")
	waitIdle(t, tt, a)
	sendPrompt(t, tt, "second question")
	waitIdle(t, tt, a)
	turns := a.turns.Peek()
	if len(turns) != 4 {
		t.Fatalf("%d turns after two sends, want 4", len(turns))
	}

	edited := turns[2]
	a.beginEdit(edited)
	a.editText.Set("edited question")
	a.resend(edited)
	waitIdle(t, tt, a)

	store := a.cur.store
	if store == nil {
		t.Fatal("the chat has no transcript")
	}
	var texts []string
	for _, m := range store.ItemsCopy() {
		texts = append(texts, m.Contents.Text())
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{"first question", "first answer", "edited question", "third answer"} {
		if !strings.Contains(all, want) {
			t.Fatalf("the transcript lost %q: %q", want, all)
		}
	}
	if strings.Contains(all, "second question") || strings.Contains(all, "second answer") {
		t.Fatalf("the transcript kept the dropped turn: %q", all)
	}
	meta := store.MetaCopy()
	if meta.Turn != 2 {
		t.Fatalf("turn = %d after the resend, want 2", meta.Turn)
	}
	if meta.Title != "first question" {
		t.Fatalf("title = %q after the resend, want the chat's name kept", meta.Title)
	}
	// The resent request carries the earlier turn as history.
	body := fm.bodyAt(fm.requests() - 1)
	msgs, _ := body["messages"].([]any)
	var sent []string
	for _, m := range msgs {
		if msg, ok := m.(map[string]any); ok {
			sent = append(sent, contentText(msg["content"]))
		}
	}
	joined := strings.Join(sent, "\n")
	if !strings.Contains(joined, "first question") || !strings.Contains(joined, "first answer") {
		t.Fatalf("the model did not get the earlier turn: %q", joined)
	}
	if !strings.Contains(joined, "edited question") {
		t.Fatalf("the model did not get the edited question: %q", joined)
	}
}

// TestResendAfterFailedTurnKeepsContext covers a turn that failed with an API
// error and is edited and sent again: the earlier turns stay in the
// transcript instead of being wiped with the failed one.
func TestResendAfterFailedTurnKeepsContext(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{status: 404, errBody: `{"error":{"message":"model not found"}}`},
		modelTurn{text: "recovered answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first question")
	waitIdle(t, tt, a)
	sendPrompt(t, tt, "continue the plan")
	waitIdle(t, tt, a)
	turns := a.turns.Peek()
	if len(turns) != 4 {
		t.Fatalf("%d turns after the failed send, want 4", len(turns))
	}
	if turns[3].err.Peek() == "" {
		t.Fatal("the second turn did not fail")
	}

	failed := turns[2]
	a.beginEdit(failed)
	a.editText.Set("continue the plan")
	a.resend(failed)
	waitIdle(t, tt, a)

	store := a.cur.store
	if store == nil {
		t.Fatal("the chat has no transcript")
	}
	var texts []string
	for _, m := range store.ItemsCopy() {
		texts = append(texts, m.Contents.Text())
	}
	all := strings.Join(texts, "\n")
	if !strings.Contains(all, "first question") || !strings.Contains(all, "first answer") {
		t.Fatalf("the failed turn's resend wiped the earlier history: %q", all)
	}
	if !strings.Contains(all, "recovered answer") {
		t.Fatalf("the resent turn's answer is missing: %q", all)
	}
	if got := store.MetaCopy().Turn; got != 2 {
		t.Fatalf("turn = %d after the resend, want 2", got)
	}
	// The retried request carries the first turn as history.
	body := fm.bodyAt(fm.requests() - 1)
	joined := strings.Join(userTextsOf(body), "\n")
	if !strings.Contains(joined, "first question") {
		t.Fatalf("the retried request lost the first turn: %q", joined)
	}
}

// TestInlineEditCancel leaves the message untouched when the edit is cancelled.
func TestInlineEditCancel(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	before := a.turns.Peek()[0].text.Peek()
	hoverOwnMessage(t, tt)
	tt.Frame()
	if err := tt.Click("Edit message"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.editText.Set("this should be thrown away")
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.editID.Peek() != 0 {
		t.Fatal("the editor stayed open after cancel")
	}
	if a.turns.Peek()[0].text.Peek() != before {
		t.Fatal("cancelling changed the message")
	}
}

// TestMessagesAlignWithComposer checks that the answer's left margin matches
// the composer's left margin, with or without the question rail showing.
func TestMessagesAlignWithComposer(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	var answerX, fieldX float32
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Completed in 15s · 3 steps" {
			answerX = ai.Bounds.X
		}
		if ai.Name == "Ask a follow up" {
			fieldX = ai.Bounds.X
		}
	}
	if answerX == 0 || fieldX == 0 {
		t.Fatalf("missing answer or composer: answer %.0f field %.0f", answerX, fieldX)
	}
	// The field has an 11px inner padding, so its own box starts to the
	// right of the answer; the two columns must still be within padding.
	if diff := fieldX - answerX; diff < 0 || diff > 20 {
		t.Fatalf("answer at %.0f and composer at %.0f are not aligned (gap %.0f)", answerX, fieldX, diff)
	}
}

// TestChatWidthRespondsToWindow checks that the conversation and composer
// grow to 1008 on a wide screen and stay 848 otherwise, following resizes.
func TestChatWidthRespondsToWindow(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1440, 800)
	defer tt.Close()
	tt.Frame()

	if got := a.chatWidth(); got != 848 {
		t.Fatalf("at 1440 the chat is %.0f, want 848", got)
	}
	// Just under and at the WorkBuddy breakpoint.
	tt.Resize(1680, 800)
	tt.Frame()
	if got := a.chatWidth(); got != 848 {
		t.Fatalf("at 1680 the chat is %.0f, want 848", got)
	}
	tt.Resize(1681, 800)
	tt.Frame()
	if got := a.chatWidth(); got != 1008 {
		t.Fatalf("at 1681 the chat is %.0f, want 1008", got)
	}
	// The message column actually widened with the window: the reply's text
	// wraps at the column width, while the "Worked for" fold line only takes
	// the width of its own label.
	answerW := float32(0)
	if r, ok := tt.Find("Signups fell 18% week over week, from 10,264 sessions to 8,412. The drop is almost entirely one channel and one screen."); ok {
		answerW = r.W
	}
	if answerW < 1000 {
		t.Fatalf("the message column did not widen: %.0f", answerW)
	}
	tt.Resize(1440, 800)
	tt.Frame()
	if got := a.chatWidth(); got != 848 {
		t.Fatalf("after shrinking, the chat is %.0f, want 848", got)
	}
}

// hoverOwnMessage puts the pointer over the seeded user message, wherever
// the thread has scrolled it, so its time and actions show.
func hoverOwnMessage(t *testing.T, tt *ui.Tester) {
	t.Helper()
	// The reply is taller than the window now, so the thread opens at its
	// end with the question partly above the top: scroll back up to it.
	tt.Wheel(ui.Point{X: 600, Y: 300}, 0, -2000, false, 0)
	tt.Frame()
	r, ok := tt.Find("Why did signups drop last week? Check the funnel and the release notes.")
	if !ok {
		t.Fatalf("no user message to hover: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}
