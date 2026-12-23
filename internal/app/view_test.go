package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSettings opens and closes the settings dialog.
func TestSettings(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	if tt.HasText("Add model") {
		t.Fatal("the settings are open before they are asked for")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Models") || !tt.HasText("Add model") || !tt.HasText("gpt-4.1-mini") {
		t.Fatalf("incomplete dialog: %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Add model") {
		t.Fatal("the dialog stayed open")
	}
}

// TestStop stops a run in flight.
func TestStop(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: chatTestServer(t), APIKey: "test", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	tt.Type("Compare two caching designs")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.busy.Peek() {
		t.Fatal("the run did not start")
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.busy.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if a.busy.Peek() {
		t.Fatal("the run did not stop")
	}
	if turns := a.turns.Peek(); len(turns) != 2 || !turns[1].done.Peek() {
		t.Fatalf("the reply did not finish: %d turns", len(turns))
	}
}

// TestNewChat forgets the conversation.
func TestNewChat(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: chatTestServer(t), APIKey: "test", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	tt.Type("Why did signups drop last week?")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	old := a.cur
	if err := tt.Click("New chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := len(a.turns.Peek()); n != 0 {
		t.Fatalf("%d turns after a new conversation", n)
	}
	if !tt.HasText("Ask anything. I'll read, compare, and summarize.") {
		t.Fatalf("no empty state in %q", tt.Texts())
	}
	// The run of the chat left behind ends before the temp profile goes.
	a.cancelRun(old.id)
	deadline := time.Now().Add(5 * time.Second)
	for old.busy && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
}

// TestSendWithoutKey shows a clear error in the turn instead of leaving it
// blank: with demo mode gone, an unset key has nothing to answer with.
func TestSendWithoutKey(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	tt.Type("hello")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		turns := a.turns.Peek()
		if len(turns) == 2 && turns[1].err.Peek() != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	turns := a.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("%d turns", len(turns))
	}
	if !strings.Contains(turns[1].err.Peek(), "API key") {
		t.Fatalf("no key hint in %q", turns[1].err.Peek())
	}
	if !turns[1].done.Peek() {
		t.Fatal("the turn did not finish")
	}
}

// TestPromptCardFillsDraft clicks a suggestion card of the empty chat: the
// card shows its question with a line under it, and a click puts the
// question in the composer without sending it.
func TestPromptCardFillsDraft(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()
	tt.Frame()

	cards := promptCards()
	if len(cards) != 3 {
		t.Fatalf("%d suggestion cards", len(cards))
	}
	for _, c := range cards {
		if !tt.HasText(c.text) || !tt.HasText(c.desc) {
			t.Fatalf("the empty chat lacks card %q / %q: %q", c.text, c.desc, tt.Texts())
		}
	}
	if err := tt.Click(cards[1].text); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != cards[1].text {
		t.Fatalf("the click filled %q, want %q", got, cards[1].text)
	}
	if n := len(a.turns.Peek()); n != 0 {
		t.Fatalf("the click sent %d turns", n)
	}
}
