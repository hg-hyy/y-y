package main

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
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.MoveTo(ui.Point{X: 900, Y: 60}) // hover the message to reveal actions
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
	a := newApp(config{BaseURL: chatTestServer(t), APIKey: "test", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	tt.MoveTo(ui.Point{X: 900, Y: 60})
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

// TestInlineEditCancel leaves the message untouched when the edit is cancelled.
func TestInlineEditCancel(t *testing.T) {
	isolateProfile(t)
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	before := a.turns.Peek()[0].text.Peek()
	tt.MoveTo(ui.Point{X: 900, Y: 60})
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
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	var answerX, fieldX float32
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Worked for 15s · 3 steps" {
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
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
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
	// The message column actually widened with the window.
	var answerW float32
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Worked for 15s · 3 steps" {
			answerW = ai.Bounds.W
		}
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
