package app

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestReplyActionsOnFinishedReply runs a reply to completion and uses the
// footer under it: copy, rate (kept beside the transcript), read aloud with
// a stand-in speaker, share (export and copy the path), the quote menu, and
// regenerate (the same prompt is answered again).
func TestReplyActionsOnFinishedReply(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "The answer is 42."},
		modelTurn{text: "Regenerated answer."},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	var spoken []string
	var stops int
	release := make(chan struct{})
	var once sync.Once
	end := func() {
		once.Do(func() { close(release) })
		stops++
	}
	a.speak = func(text string) (func(), <-chan struct{}, error) {
		spoken = append(spoken, text)
		return end, release, nil
	}
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "answer me")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	for _, want := range []string{"Copy reply", "Like", "Dislike", "Read aloud", "Fork chat", "Share", "Regenerate", "More reply actions"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("the reply footer has no %q: %q", want, tt.Texts())
		}
	}
	reply := a.turns.Peek()[1]

	// Copy puts the reply's text on the clipboard.
	if err := tt.Click("Copy reply"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "The answer is 42." {
		t.Fatalf("clipboard after Copy reply = %q", got)
	}

	// Like sets the thumb, keeps it beside the transcript, and a second
	// press takes it back.
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if replyFeedback(reply) != "up" {
		t.Fatalf("reply rating = %q, want up", replyFeedback(reply))
	}
	if reply.num <= 0 || reply.store == nil || reply.store.Feedback(reply.num) != "up" {
		t.Fatalf("saved rating = %q (turn %d), want up", reply.store.Feedback(reply.num), reply.num)
	}
	// A chat rebuilt from the transcript shows the rating again.
	rebuilt := a.turnsFromStore(a.cur, reply.store)
	if len(rebuilt) < 2 || replyFeedback(rebuilt[1]) != "up" {
		t.Fatalf("rebuilt reply rating = %q, want up", replyFeedback(rebuilt[len(rebuilt)-1]))
	}
	if err := tt.Click("Like"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if replyFeedback(reply) != "" || reply.store.Feedback(reply.num) != "" {
		t.Fatalf("rating after a second press = %q saved %q, want cleared", replyFeedback(reply), reply.store.Feedback(reply.num))
	}
	if err := tt.Click("Dislike"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if replyFeedback(reply) != "down" {
		t.Fatalf("rating after Dislike = %q, want down", replyFeedback(reply))
	}

	// Read aloud reads the reply's text; the same button stops it.
	if err := tt.Click("Read aloud"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(spoken) != 1 || spoken[0] != "The answer is 42." {
		t.Fatalf("spoken = %q, want the reply text once", spoken)
	}
	if a.speaking.Peek() != reply.id {
		t.Fatalf("speaking turn = %d, want %d", a.speaking.Peek(), reply.id)
	}
	if err := tt.Click("Stop reading"); err != nil {
		t.Fatalf("the reading button did not become Stop reading: %v", err)
	}
	tt.Frame()
	if stops != 1 || a.speaking.Peek() != 0 {
		t.Fatalf("stop called %d times, speaking = %d, want stopped", stops, a.speaking.Peek())
	}

	// The "..." menu copies the reply as a quote.
	if err := tt.Click("More reply actions"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Copy as quote"); err != nil {
		t.Fatalf("the more menu has no Copy as quote: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "> The answer is 42." {
		t.Fatalf("clipboard after Copy as quote = %q", got)
	}

	// Share exports the chat as Markdown and copies the file's path.
	if err := tt.Click("Share"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	exported := tt.Clipboard()
	if !strings.HasSuffix(exported, ".md") {
		t.Fatalf("clipboard after Share = %q, want the exported file's path", exported)
	}
	if data, err := os.ReadFile(exported); err != nil || !strings.Contains(string(data), "The answer is 42.") {
		t.Fatalf("exported chat = %q, %v", data, err)
	}

	// Regenerate asks the prompt again and replaces the reply.
	before := fm.requests()
	if err := tt.Click("Regenerate"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	if fm.requests() <= before {
		t.Fatalf("the model was called %d times, want a new call after Regenerate", fm.requests())
	}
	turns := a.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("turns after Regenerate = %d, want 2", len(turns))
	}
	if got := turns[1].text.Peek(); got != "Regenerated answer." {
		t.Fatalf("reply after Regenerate = %q", got)
	}
	if turns[1].feedback.Peek() != "" {
		t.Fatalf("the regenerated reply kept the old rating %q", turns[1].feedback.Peek())
	}
}

// TestReplyForkActionOpensNewChat checks the fork button under a reply copies
// the chat into a new one, as /fork does.
func TestReplyForkActionOpensNewChat(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "original answer"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "original question")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	orig := a.cur
	if err := tt.Click("Fork chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur == orig {
		t.Fatalf("Fork chat did not open a copy: %q", tt.Texts())
	}
	if len(a.convs.Peek()) != 2 {
		t.Fatalf("chats after Fork chat = %d, want 2", len(a.convs.Peek()))
	}
	if turns := a.turns.Peek(); len(turns) != 2 || turns[1].text.Peek() != "original answer" {
		t.Fatalf("the fork did not carry the history: %d turns", len(turns))
	}
}
