package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDeleteRunningCurrentChatCancelsRun checks deleting a chat whose run is
// in flight cancels the run, removes the chat only after the turn ended,
// moves its folder to the trash, and decrements the run count exactly once:
// another chat still running keeps its count and the ticker alive.
func TestDeleteRunningCurrentChatCancelsRun(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	dir2 := t.TempDir()
	yes := true
	gateA := make(chan struct{})
	gateB := make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", gate: gateA},
		modelTurn{text: "second answer", gate: gateB},
	)
	a, tt := appInProject(t, dir, baseURL, &yes, func(c *config) {
		c.Projects = append(c.Projects, projectConfig{Name: "other", Path: dir2, Trusted: &yes})
	})
	// Chat A starts a run that stays in flight in the background.
	sendPrompt(t, tt, "first")
	waitModelRequests(t, tt, fm, 1)
	first := a.cur
	// Chat B starts a run of its own in another project (a chat in the same
	// folder is refused while chat A's turn holds its workspace lock): two
	// turns are running now.
	a.projID.Set(2)
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "second")
	waitModelRequests(t, tt, fm, 2)
	second := a.cur
	if second == first {
		t.Fatal("chat B is the same chat as chat A")
	}
	if a.running != 2 {
		t.Fatalf("running = %d with two chats answering, want 2", a.running)
	}
	sid := second.sid
	dirOf := sessionDirOf(t, sid)

	a.deleteConversation(second)
	if a.cur == second || a.cur == nil {
		t.Fatalf("the window stayed on the deleted chat: cur=%v", a.cur)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.running == 1 && a.conversationByID(second.id) == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if a.conversationByID(second.id) != nil {
		t.Fatal("the deleted chat is still in the chat list")
	}
	if second.busy || a.cancels[second.id] != nil {
		t.Fatalf("the cancelled turn left busy=%v cancelSet=%v, want false and nil", second.busy, a.cancels[second.id] != nil)
	}
	if a.running != 1 {
		t.Fatalf("running = %d after deleting one of two runs, want 1", a.running)
	}
	if !a.ticking {
		t.Fatal("the ticker stopped while another chat is still answering")
	}
	if _, err := os.Stat(filepath.Join(a.sessionRoot(), ".trash", sid, "transcript.json")); err != nil {
		t.Fatalf("the deleted chat is not in the trash: %v", err)
	}
	if _, err := os.Stat(dirOf); !os.IsNotExist(err) {
		t.Fatalf("the session folder stayed at %s", dirOf)
	}
	// Chat A finishes on its own: the count reaches zero and the ticker stops.
	close(gateA)
	deadline = time.Now().Add(10 * time.Second)
	for a.running > 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if a.running != 0 || a.ticking {
		t.Fatalf("after the last turn: running=%d ticking=%v, want 0 and false", a.running, a.ticking)
	}
	if first.busy {
		t.Fatal("the background chat is still busy after its turn ended")
	}
}

// waitModelRequests frames the window until the fake model has received want
// requests.
func waitModelRequests(t *testing.T, tt interface{ Frame() }, fm *fakeModel, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() < want && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() < want {
		t.Fatalf("the model received %d requests, want %d", fm.requests(), want)
	}
}
