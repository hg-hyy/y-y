package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestLongConversationFrameTime renders a chat with 240 turns and checks a
// frame stays inside a generous budget, so a leak or accidental O(n^2) work
// in the list or ticker is caught in CI.
func TestLongConversationFrameTime(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	// Fill the chat with 200 exchanges directly in its turns.
	for i := 0; i < 120; i++ {
		u := a.newTurn(true)
		u.text.Set(fmt.Sprintf("question %d: %s", i, "some repeated words to make the message realistic"))
		r := a.newTurn(false)
		r.text.Set(fmt.Sprintf("answer %d: %s", i, "a reasonably long answer that wraps over a few lines in the thread"))
		r.done.Set(true)
	}
	// The first frame lays out every turn; later frames should be cheap.
	start := time.Now()
	tt.Frame()
	first := time.Since(start)
	start = time.Now()
	tt.Frame()
	next := time.Since(start)
	if first > 8*time.Second {
		t.Fatalf("laying out a 240-turn chat took %s, want under 8s", first)
	}
	if next > 500*time.Millisecond {
		t.Fatalf("a settled frame of a 240-turn chat takes %s, want under 500ms", next)
	}
	t.Logf("240-turn frame time: first %s, next %s", first, next)
}
