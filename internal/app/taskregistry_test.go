package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/tools"
)

// TestBackgroundTaskWritesRegistry checks a background command is saved as
// running when it starts and updated as done with its output when it ends.
func TestBackgroundTaskWritesRegistry(t *testing.T) {
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	isolateProfile(t)
	dir := t.TempDir()
	cmd := asyncSleepCommand(sh, 2, "registry-done", "done.txt")
	args, _ := json.Marshal(map[string]string{"command": cmd, "description": "slow job"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash_async", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	t.Cleanup(a.cancelAllTasks)
	sendPrompt(t, tt, "start the slow job")
	waitTurnDone(t, tt, a, 2)
	sdir := sessionDirOf(t, a.cur.sid)
	recs, err := readTaskRegistry(sdir)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Done || recs[0].Title != "slow job" || recs[0].Command != cmd {
		t.Fatalf("registry while the task runs = %+v", recs)
	}
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		recs, _ = readTaskRegistry(sdir)
		if len(recs) == 1 && recs[0].Done {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(recs) != 1 || !recs[0].Done || recs[0].Interrupted || recs[0].Code != 0 || recs[0].Output == "" {
		a.taskMu.Lock()
		list := make([]bgTask, 0, len(a.taskList))
		for _, tk := range a.taskList {
			list = append(list, *tk)
		}
		a.taskMu.Unlock()
		t.Fatalf("registry after the task ended = %+v; live tasks = %+v", recs, list)
	}
}

// TestBackgroundTasksSurviveRestartAsInterrupted checks a background command
// still saved as running in a chat's tasks.json comes back interrupted after
// a restart: it does not show as a running pill or count as background work,
// task_status names it interrupted, the chat says so once, and a task that
// had already finished is untouched.
func TestBackgroundTasksSurviveRestartAsInterrupted(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "first answer"})
	cfg := config{
		BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
	}
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "run the build in the background")
	waitTurnDone(t, tt, a, 2)
	sid := a.cur.sid
	sdir := sessionDirOf(t, sid)
	started := time.Now().Add(-2 * time.Minute).UTC()
	recs := []taskRecord{
		{ID: 7, Title: "nightly build", Command: "go build ./...", Started: started},
		{ID: 8, Title: "quick check", Command: "go vet ./...", Started: started, Done: true, DoneAt: started.Add(time.Second)},
	}
	if err := writeTaskRegistry(sdir, recs); err != nil {
		t.Fatal(err)
	}
	tt.Close()

	// Restart: a new app over the same profile.
	b := newTestApp(t, cfg)
	tt2 := ui.NewTester(b.view, 1120, 760)
	defer tt2.Close()
	tt2.Frame()
	if b.cur == nil || b.cur.sid != sid {
		t.Fatalf("restored chat = %v, want %s", b.cur, sid)
	}
	if n := b.backgroundTaskCounts(); n != 0 {
		t.Fatalf("background task count after restart = %d, want 0 (no zombie pill)", n)
	}
	if b.hasBackgroundTasks() {
		t.Fatal("hasBackgroundTasks is true after restart, want the interrupted task not to count as running")
	}
	// The chat says the command was cut off, once.
	notes := 0
	for _, trn := range b.turns.Peek() {
		if trn.note != nil && strings.Contains(trn.note.Peek(), "nightly build") && strings.Contains(trn.note.Peek(), "interrupted by a restart") {
			notes++
		}
	}
	if notes != 1 {
		t.Fatalf("interrupted-task notices in the chat = %d, want 1", notes)
	}
	for _, trn := range b.turnsFromStore(b.cur, b.cur.store) {
		if trn.note != nil && strings.Contains(trn.note.Peek(), "nightly build") {
			t.Fatalf("interrupted-task notice repeated on reopen: %q", trn.note.Peek())
		}
	}
	// The registry now says interrupted and noticed; the finished task is
	// left as it was.
	got, err := readTaskRegistry(sdir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("saved tasks = %d, want 2", len(got))
	}
	if !got[0].Done || !got[0].Interrupted || !got[0].Noticed {
		t.Errorf("running task after restart = %+v, want done, interrupted and noticed", got[0])
	}
	if got[1].Interrupted || got[1].Noticed || !got[1].Done || got[1].Code != 0 {
		t.Errorf("finished task changed by the restart: %+v", got[1])
	}
	// task_status of the chat reports the interrupted task, not as running.
	ctx := context.WithValue(context.Background(), runKey{}, &runContext{conv: b.cur.id})
	out := b.taskStatus(ctx, tools.TaskStatusInput{ID: 7})
	if !strings.Contains(out, "interrupted by a restart") {
		t.Errorf("task_status for the interrupted task = %q", out)
	}
	if strings.Contains(out, "still running") {
		t.Errorf("task_status still calls the interrupted task running: %q", out)
	}
}
