package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTipChipFillsDraft clicks a command pill of the empty chat: every tip
// shows its command, and a click puts it in the composer without sending it.
func TestTipChipFillsDraft(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()
	tt.Frame()

	tips := tipCards()
	if len(tips) != 3 {
		t.Fatalf("%d tip chips, want 3", len(tips))
	}
	for _, tp := range tips {
		if !tt.HasText(tp.text) {
			t.Fatalf("the empty chat lacks the tip %q: %q", tp.text, tt.Texts())
		}
	}
	if err := tt.Click(tips[1].text); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != tips[1].text {
		t.Fatalf("the click filled %q, want %q", got, tips[1].text)
	}
	if n := len(a.turns.Peek()); n != 0 {
		t.Fatalf("the click sent %d turns", n)
	}
}

// TestComposerPlaceholder checks the hint of the empty composer: the plain
// prompt without a chat, one tip per chat id (the same every time it is
// asked), and an accessible name that stays the plain prompt, so focusing
// the composer never depends on the tip on show.
func TestComposerPlaceholder(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tips := composerTips()
	saved := a.cur
	a.cur = nil
	base := a.composerPlaceholder()
	a.cur = saved
	if base != tips[0] {
		t.Fatalf("placeholder without a chat = %q, want %q", base, tips[0])
	}
	if a.cur == nil {
		t.Fatal("the app starts without a chat")
	}

	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()
	tt.Frame()
	if err := tt.Focus(tips[0]); err != nil {
		t.Fatalf("the composer is not focusable by %q: %v", tips[0], err)
	}
	if !tt.Focused(tips[0]) {
		t.Fatalf("the composer did not take the focus under the name %q", tips[0])
	}

	was := a.cur.id
	defer func() { a.cur.id = was }()
	seen := map[string]int{}
	for id := 1; id <= len(tips); id++ {
		a.cur.id = id
		got := a.composerPlaceholder()
		want := tips[id%len(tips)]
		if got != want {
			t.Fatalf("chat %d placeholder = %q, want %q", id, got, want)
		}
		if again := a.composerPlaceholder(); again != got {
			t.Fatalf("chat %d placeholder changed between reads: %q then %q", id, got, again)
		}
		if prev, dup := seen[got]; dup {
			t.Fatalf("chats %d and %d show the same placeholder %q", prev, id, got)
		}
		seen[got] = id
	}
}
