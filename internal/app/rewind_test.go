package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// TestRewindAfterStopRestoresWorkspaceAndTranscript stops a run after its
// shell command changed the workspace, then rewinds to before the message:
// the message and its stopped reply leave the thread and the transcript, the
// files go back to how they were, the message returns to the composer, and
// the next request no longer carries the dropped turn.
func TestRewindAfterStopRestoresWorkspaceAndTranscript(t *testing.T) {
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "before\n")
	cmd := "printf 'after\\n' > note.txt; printf 'new\\n' > added.txt"
	if strings.HasPrefix(sh.Name, "pwsh") || strings.HasPrefix(sh.Name, "powershell") {
		cmd = "Set-Content -Path note.txt -Value after; Set-Content -Path added.txt -Value new"
	}
	args, _ := json.Marshal(map[string]string{"command": cmd})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "slow answer", delay: 5 * time.Second},
		modelTurn{text: "fresh answer"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "change note.txt")
	waitRequests(t, tt, fm, 2)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); strings.TrimSpace(string(got)) == "after" {
			break
		}
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); strings.TrimSpace(string(got)) != "after" {
		t.Fatalf("the shell command did not run before the stop: note.txt = %q", got)
	}
	typeEnter(t, tt, "/stop")
	waitTurnDone(t, tt, a, 2)
	waitIdle(t, tt, a)
	turns := a.turns.Peek()
	if len(turns) != 2 || !turns[0].mine {
		t.Fatalf("turns before rewind = %d, want the message and its stopped reply", len(turns))
	}

	a.rewindTo(turns[0])
	tt.Frame()
	if got := len(a.turns.Peek()); got != 0 {
		t.Fatalf("turns after rewind = %d, want 0", got)
	}
	store := a.cur.store
	if store == nil || store.Len() != 0 || store.MetaCopy().Turn != 0 {
		t.Fatalf("transcript after rewind: %d items, turn %d; want empty", store.Len(), store.MetaCopy().Turn)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "before\n" {
		t.Fatalf("note.txt after rewind = %q, want before", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "added.txt")); !os.IsNotExist(err) {
		t.Fatalf("added.txt still exists after rewind: %v", err)
	}
	if got := a.draft.Peek(); got != "change note.txt" {
		t.Fatalf("draft after rewind = %q, want the message back", got)
	}
	snaps := snapshot.New(snapshot.DefaultDir()).List(a.cur.sid)
	if len(snaps) == 0 || !snaps[0].Undone {
		t.Fatalf("snapshots after rewind = %+v, want the dropped turn's snapshot undone", snaps)
	}

	a.draft.Set("")
	sendPrompt(t, tt, "second try")
	waitTurnDone(t, tt, a, 2)
	waitIdle(t, tt, a)
	if fm.requests() != 3 {
		t.Fatalf("model requests = %d, want 3", fm.requests())
	}
	users := userTextsOf(fm.bodyAt(2))
	if len(users) != 1 || !strings.HasSuffix(strings.TrimSpace(users[0]), "second try") {
		t.Fatalf("request after rewind user texts = %v, want only the new message", users)
	}
	for _, u := range users {
		if strings.Contains(u, "change note.txt") || strings.Contains(u, "slow answer") {
			t.Fatalf("request after rewind still carries the dropped turn: %v", users)
		}
	}
	if got := a.cur.store.MetaCopy().Turn; got != 1 {
		t.Fatalf("turn counter after the new answer = %d, want 1", got)
	}
}

// TestRewindToEarlierMessageKeepsEarlierTurn rewinds to the second message of
// a finished chat through its hover button: only the second exchange leaves,
// the first stays in the thread and in the model's history, and the second
// turn's file change is taken back.
func TestRewindToEarlierMessageKeepsEarlierTurn(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "before\n")
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: `{"path":"note.txt","old_text":"before","new_text":"changed"}`}},
		modelTurn{text: "second answer"},
		modelTurn{text: "third answer"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	waitIdle(t, tt, a)
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)
	waitIdle(t, tt, a)
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "changed\n" {
		t.Fatalf("note.txt after turn 2 = %q, want changed", got)
	}

	r, ok := tt.Find("second question")
	if !ok {
		t.Fatalf("no second message to hover: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if err := tt.Click("Rewind to here"); err != nil {
		t.Fatalf("click rewind: %v", err)
	}
	tt.Frame()
	turns := a.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("turns after rewind = %d, want 2 (first exchange kept)", len(turns))
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "before\n" {
		t.Fatalf("note.txt after rewind = %q, want before", got)
	}
	if got := a.cur.store.MetaCopy().Turn; got != 1 {
		t.Fatalf("turn counter after rewind = %d, want 1", got)
	}
	if got := a.draft.Peek(); got != "second question" {
		t.Fatalf("draft after rewind = %q, want the rewound message", got)
	}

	a.draft.Set("")
	sendPrompt(t, tt, "third question")
	waitTurnDone(t, tt, a, 4)
	waitIdle(t, tt, a)
	users := userTextsOf(fm.bodyAt(3))
	all := strings.Join(users, "\n")
	if !strings.Contains(all, "first question") {
		t.Fatalf("request after rewind lost the kept turn: %v", users)
	}
	if strings.Contains(all, "second question") || strings.Contains(all, "second answer") {
		t.Fatalf("request after rewind kept the dropped turn: %v", users)
	}
}

// TestRewindRefusedWhileBusy clicks rewind while a run is in flight: nothing
// changes, and the chat goes on until the user stops it.
func TestRewindRefusedWhileBusy(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow answer", delay: 5 * time.Second},
		modelTurn{text: "late answer"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "slow question")
	waitRequests(t, tt, fm, 1)
	turns := a.turns.Peek()
	if len(turns) != 2 || !turns[0].mine {
		t.Fatalf("turns = %d while the run is in flight, want the message and its reply", len(turns))
	}
	a.rewindTo(turns[0])
	if got := len(a.turns.Peek()); got != 2 {
		t.Fatalf("turns after a busy rewind = %d, want 2 (nothing changed)", got)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("draft after a busy rewind = %q, want empty", got)
	}
	typeEnter(t, tt, "/stop")
	waitTurnDone(t, tt, a, 2)
	waitIdle(t, tt, a)
}

// TestSnapshotBoundaryCountsStoppedTurns checks the rebuilt-chat boundary: a
// stopped turn keeps its number for the next message, so the attempt counts
// the messages before it that share the turn number.
func TestSnapshotBoundaryCountsStoppedTurns(t *testing.T) {
	st, err := transcript.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.ReplaceItems([]*message.Message{
		message.NewText("first"),
		message.NewText("[harness] turn 1 | context 10 tokens"),
		message.NewText("stopped message"),
		message.NewText("[harness] the user stopped this turn before it finished."),
		message.NewText("second"),
		message.NewText("answer"),
		message.NewText("[harness] turn 2 | context 10 tokens"),
	})
	st.SetMeta(func(m *transcript.Meta) { m.Turn = 2 })
	cases := []struct{ start, turn, attempt int }{
		{0, 1, 0},
		{2, 2, 0},
		{4, 2, 1},
	}
	for _, tc := range cases {
		turn, attempt := snapshotBoundary(st, tc.start)
		if turn != tc.turn || attempt != tc.attempt {
			t.Errorf("boundary at %d = turn %d attempt %d, want turn %d attempt %d", tc.start, turn, attempt, tc.turn, tc.attempt)
		}
	}
}
