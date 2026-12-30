package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/snapshot"
)

// waitFor polls cond until it holds or the test times out.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition was not met in time")
}

// waitNoRuns frames the window until no chat has a run in flight, on show or
// in the background.
func waitNoRuns(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		busy := false
		for _, c := range a.convs.Peek() {
			if c.busy {
				busy = true
				break
			}
		}
		if a.running == 0 && !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("runs did not finish: running=%d", a.running)
}

// TestTwoChatsInOneProjectDoNotRunTogether checks a second chat in the same
// folder is refused while the first one's turn is running, and can run once
// that turn ends: two chats must not write one folder at the same time.
func TestTwoChatsInOneProjectDoNotRunTogether(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", gate: gate},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	first := a.cur
	sendPrompt(t, tt, "first question")
	waitFor(t, func() bool { return fm.requests() == 1 })

	a.newChat()
	tt.Frame()
	second := a.cur
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 2)
	turns := a.turns.Peek()
	reply := turns[len(turns)-1]
	if msg := reply.err.Peek(); !strings.Contains(msg, "Another chat is running in this folder") {
		t.Fatalf("second chat error = %q, want it refused because another chat is running", msg)
	}
	if fm.requests() != 1 {
		t.Fatalf("the model was called %d times, want only the first chat's call", fm.requests())
	}

	close(gate)
	waitNoRuns(t, tt, a)
	if len(first.turns) < 2 || !strings.Contains(first.turns[1].text.Peek(), "first answer") {
		t.Fatalf("first chat reply = %+v, want its answer", first.turns)
	}

	// Once the first chat's turn ended, the second chat can run in the folder.
	a.openConversation(second)
	tt.Frame()
	sendPrompt(t, tt, "second question again")
	waitTurnDone(t, tt, a, 4)
	if got := lastReplyText(a); !strings.Contains(got, "second answer") {
		t.Fatalf("second chat reply = %q, want its answer after the first ended", got)
	}
	if fm.requests() != 2 {
		t.Fatalf("the model was called %d times, want 2", fm.requests())
	}
}

// TestChatsInDifferentProjectsRunTogether checks the lock is per folder: a
// chat in another project (or a chat with its own worktree) runs alongside a
// chat in the first project.
func TestChatsInDifferentProjectsRunTogether(t *testing.T) {
	isolateProfile(t)
	dir1, dir2 := t.TempDir(), t.TempDir()
	gate1, gate2 := make(chan struct{}), make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "answer one", gate: gate1},
		modelTurn{text: "answer two", gate: gate2},
	)
	yes := true
	cfg := config{
		BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Projects: []projectConfig{
			{Name: "one", Path: dir1, Trusted: &yes},
			{Name: "two", Path: dir2, Trusted: &yes},
		},
	}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.projID.Set(1)
	a.newChat()
	tt.Frame()
	first := a.cur
	sendPrompt(t, tt, "first question")
	waitFor(t, func() bool { return fm.requests() == 1 })

	a.projID.Set(2)
	a.newChat()
	tt.Frame()
	second := a.cur
	sendPrompt(t, tt, "second question")
	waitFor(t, func() bool { return fm.requests() == 2 })
	if a.running != 2 {
		t.Fatalf("running = %d while both chats wait on the model, want 2", a.running)
	}
	close(gate1)
	close(gate2)
	waitNoRuns(t, tt, a)
	if got := lastReplyText(a); !strings.Contains(got, "answer two") {
		t.Fatalf("second chat reply = %q, want its answer", got)
	}
	if len(first.turns) < 2 || !strings.Contains(first.turns[1].text.Peek(), "answer one") {
		t.Fatalf("first chat reply = %+v, want its answer", first.turns)
	}
	_ = second
}

// TestUndoRefusedWhileAnotherChatRunsInFolder checks /undo takes the folder's
// workspace lock: it refuses while another chat is running there, and once
// that chat finished its newer snapshot blocks restoring the older one.
func TestUndoRefusedWhileAnotherChatRunsInFolder(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "before\n")
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t, modelTurn{text: "slow answer", gate: gate})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	chatA := a.cur
	if _, err := snapshot.New(snapshot.DefaultDir()).Take(chatA.sid, 1, dir); err != nil {
		t.Fatalf("Take snapshot for chat A: %v", err)
	}
	writeTestFile(t, filepath.Join(dir, "note.txt"), "changed\n")

	a.newChatNow()
	tt.Frame()
	sendPrompt(t, tt, "slow question")
	waitFor(t, func() bool { return fm.requests() == 1 })

	// Back in chat A, /undo must not restore files under the running chat.
	a.openConversation(chatA)
	tt.Frame()
	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "Another chat is running in this folder") {
		t.Fatalf("/undo while another chat runs = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "changed\n" {
		t.Fatalf("note.txt = %q, want it untouched by the refused undo", got)
	}

	close(gate)
	waitNoRuns(t, tt, a)

	// Chat B's turn took a newer snapshot of the same folder, so restoring
	// chat A's older snapshot is refused even with no run in flight.
	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "Undo refused: another chat") {
		t.Fatalf("/undo after another chat ran = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "changed\n" {
		t.Fatalf("note.txt = %q, want it untouched by the refused undo", got)
	}
}
