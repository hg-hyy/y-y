package app

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestRunningChatStaysInItsOwnChat runs a turn in chat a, switches to a new
// chat b while it is still going, and checks chat b shows none of chat a's
// run: no background strip, no running step line and no trajectory dialog.
// Switching back to chat a shows its own activity again.
func TestRunningChatStaysInItsOwnChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	args, _ := json.Marshal(map[string]string{"command": "echo step-marker"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "bash", args: string(args)}},
		modelTurn{text: "done", gate: gate},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello from chat a")
	running := a.cur
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() < 2 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() < 2 {
		t.Fatal("the model call never reached the fake model")
	}
	tt.Frame()
	if !tt.HasText("Run activity") {
		t.Fatalf("chat a's own activity strip is missing: %q", tt.Texts())
	}
	// Open chat a's trajectory, then switch away: the dialog must not stay
	// over the other chat.
	if err := tt.Click("Run activity"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.trajOpen.Peek() || !tt.HasText("Run trajectory") {
		t.Fatalf("the trajectory dialog did not open: %q", tt.Texts())
	}

	a.newChat()
	tt.Frame()
	other := a.cur
	if other == running {
		t.Fatal("the new chat did not open")
	}
	if a.trajOpen.Peek() || tt.HasText("Run trajectory") {
		t.Fatalf("chat a's trajectory stayed over chat b: %q", tt.Texts())
	}
	if a.hasBackgroundTasks() || a.backgroundTaskCounts() != 0 {
		t.Fatalf("chat b counts chat a's running turn: has=%v count=%d", a.hasBackgroundTasks(), a.backgroundTaskCounts())
	}
	texts := strings.Join(tt.Texts(), "\n")
	for _, leak := range []string{"Background tasks", "Expand background tasks", "Open background chat", "Stop background chat", "Still using tokens", "仍在消耗 token", "step-marker", "Run activity"} {
		if strings.Contains(texts, leak) {
			t.Fatalf("chat b shows chat a's run (%q): %q", leak, tt.Texts())
		}
	}

	// Back on chat a its own activity strip is there again.
	if err := tt.Click("hello from chat a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != running {
		t.Fatalf("clicking the chat did not open it: on show %q", a.cur.title.Peek())
	}
	if !tt.HasText("Run activity") {
		t.Fatalf("chat a lost its activity strip after switching back: %q", tt.Texts())
	}
	// And chat b still shows no strip while chat a's turn is in flight.
	a.openConversation(other)
	tt.Frame()
	if a.hasBackgroundTasks() || a.backgroundTaskCounts() != 0 || tt.HasText("Background tasks") {
		t.Fatalf("chat b shows a background strip from chat a's turn: count=%d texts=%q", a.backgroundTaskCounts(), tt.Texts())
	}
	open()
	a.openConversation(running)
	waitTurnDone(t, tt, a, 2)
}
