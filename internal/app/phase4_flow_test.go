package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// typeEnter focuses the composer, types text and presses Enter: the way a
// message is sent while a run is in flight and the Send button is a Stop.
func typeEnter(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type(text)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}

// lastReplyText is the text of the last reply turn of the chat on show.
func lastReplyText(a *app) string {
	turns := a.turns.Peek()
	if len(turns) == 0 {
		return ""
	}
	return turns[len(turns)-1].text.Peek()
}

// sessionDirOf is a chat's folder under the sessions root.
func sessionDirOf(t *testing.T, sid string) string {
	t.Helper()
	dir, err := transcript.SessionDir(sid)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestSessionsSurviveRestart runs a chat, closes the app and opens it again
// on the same profile: the chat is listed, its history is back, and the next
// message carries both the old exchange and the new question.
func TestSessionsSurviveRestart(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: "second answer"})
	cfg := config{
		BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
	}
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	sid := a.cur.sid
	tt.Close()

	// Restart: a new app over the same profile.
	b := newTestApp(t, cfg)
	tt2 := ui.NewTester(b.view, 1120, 760)
	defer tt2.Close()
	tt2.Frame()

	convs := b.convs.Peek()
	if len(convs) != 1 {
		t.Fatalf("restored %d chats, want 1", len(convs))
	}
	if b.cur == nil || b.cur.sid != sid {
		t.Fatalf("the restored chat on show = %v, want %s", b.cur, sid)
	}
	if got := b.cur.title.Peek(); got != "first question" {
		t.Fatalf("restored title = %q", got)
	}
	if b.cur.proj != 1 {
		t.Fatalf("restored chat is in project %d, want its project 1", b.cur.proj)
	}
	turns := b.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("restored %d turns, want 2", len(turns))
	}
	if turns[0].text.Peek() != "first question" || turns[1].text.Peek() != "first answer" || !turns[1].done.Peek() {
		t.Fatalf("restored turns = %q / %q", turns[0].text.Peek(), turns[1].text.Peek())
	}
	meta := readMeta(t, b.cur.store)
	if meta.Title != "first question" || meta.ProjectPath != dir || meta.Model != "m" ||
		meta.Provider != "openai" || !meta.Trusted || meta.Turn != 1 ||
		meta.CreatedAt.IsZero() || meta.UpdatedAt.IsZero() {
		t.Fatalf("meta.json = %+v", meta)
	}

	// Continue the chat: the next request carries the old history first.
	sendPrompt(t, tt2, "second question")
	waitTurnDone(t, tt2, b, 4)
	body := fm.bodyAt(1)
	users := userTextsOf(body)
	if len(users) != 3 {
		t.Fatalf("second request user texts = %v, want the old question, the meter line and the new question", users)
	}
	if !strings.HasPrefix(users[0], "<context>") || !strings.Contains(users[0], "first question") {
		t.Fatalf("the restored first message = %q", users[0])
	}
	if users[2] != "second question" {
		t.Fatalf("the new message = %q", users[2])
	}
	if !strings.Contains(systemTextOf(body), "editable context is ") {
		t.Fatalf("system prompt = %q", systemTextOf(body))
	}
	saved := savedTexts(t, b.cur.store.Path())
	joined := strings.Join(saved, "\n")
	for _, want := range []string{"first question", "assistant:first answer", "user:second question", "assistant:second answer"} {
		if !strings.Contains(joined, want) {
			t.Errorf("saved transcript is missing %q:\n%s", want, joined)
		}
	}
}

// TestForkChatIndependently forks a chat and changes both sides: each keeps
// its own history and neither sees the other's messages.
func TestForkChatIndependently(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	trusted := true
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "original answer"},
		modelTurn{text: "fork answer"},
		modelTurn{text: "original again"},
	)
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "original question")
	waitTurnDone(t, tt, a, 2)
	orig := a.cur
	origSID := orig.sid

	sendPrompt(t, tt, "/fork")
	tt.Frame()
	if a.cur == orig {
		t.Fatalf("/fork did not open the copy: %q", tt.Texts())
	}
	fork := a.cur
	if fork.sid == "" || fork.sid == origSID {
		t.Fatalf("fork sid = %q, want a new one (original %q)", fork.sid, origSID)
	}
	if got := fork.title.Peek(); got != "original question (fork)" {
		t.Fatalf("fork title = %q", got)
	}
	if len(a.convs.Peek()) != 2 {
		t.Fatalf("%d chats after /fork, want 2", len(a.convs.Peek()))
	}
	if turns := a.turns.Peek(); len(turns) != 2 || turns[0].text.Peek() != "original question" || turns[1].text.Peek() != "original answer" {
		t.Fatalf("fork did not bring the history: %v turns", len(a.turns.Peek()))
	}

	// Change the copy: the original's transcript stays as it was.
	sendPrompt(t, tt, "fork question")
	waitTurnDone(t, tt, a, 4)
	origSaved := savedTexts(t, filepath.Join(sessionDirOf(t, origSID), "transcript.json"))
	if strings.Contains(strings.Join(origSaved, "|"), "fork question") {
		t.Fatalf("the fork wrote into the original transcript: %v", origSaved)
	}
	users := userTextsOf(fm.bodyAt(1))
	if len(users) == 0 || users[len(users)-1] != "fork question" || !strings.Contains(users[0], "original question") {
		t.Fatalf("fork request user texts = %v", users)
	}

	// Go back to the original and continue: it never saw the fork's question.
	a.openConversation(orig)
	tt.Frame()
	if len(a.turns.Peek()) != 2 {
		t.Fatalf("original has %d turns, want 2", len(a.turns.Peek()))
	}
	sendPrompt(t, tt, "original follow-up")
	waitTurnDone(t, tt, a, 4)
	users = userTextsOf(fm.bodyAt(2))
	if len(users) == 0 || users[len(users)-1] != "original follow-up" {
		t.Fatalf("original request user texts = %v", users)
	}
	if strings.Contains(strings.Join(users, "|"), "fork question") {
		t.Fatalf("the original request carries the fork's question: %v", users)
	}
}

// TestDeleteChatTrashOrRemove checks a deleted chat goes to the sessions
// trash folder by default, and is removed outright when the config says so.
func TestDeleteChatTrashOrRemove(t *testing.T) {
	t.Run("trash keeps the folder", func(t *testing.T) {
		isolateHome(t)
		dir := t.TempDir()
		trusted := true
		_, baseURL := newFakeModel(t, modelTurn{text: "answer"})
		a, tt := projectAppWith(t, dir, baseURL, &trusted)
		sendPrompt(t, tt, "keep me")
		waitTurnDone(t, tt, a, 2)
		c := a.cur
		sid := c.sid
		dirOf := sessionDirOf(t, sid)

		a.deleteConversation(c)
		tt.Frame()
		trash := filepath.Join(a.sessionRoot(), ".trash", sid)
		if _, err := os.Stat(filepath.Join(trash, "transcript.json")); err != nil {
			t.Fatalf("the deleted chat is not in the trash: %v", err)
		}
		if _, err := os.Stat(dirOf); !os.IsNotExist(err) {
			t.Fatalf("the session folder stayed at %s", dirOf)
		}
		if infos, err := session.List(a.sessionRoot()); err != nil || len(infos) != 0 {
			t.Fatalf("the trash shows in the chat list: %v (%v)", infos, err)
		}
	})

	t.Run("remove deletes outright", func(t *testing.T) {
		isolateHome(t)
		dir := t.TempDir()
		trusted := true
		no := false
		_, baseURL := newFakeModel(t, modelTurn{text: "answer"})
		a := newTestApp(t, config{
			BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
			TrashSessions: &no,
			Projects:      []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
		})
		a.projID.Set(1)
		a.newChat()
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		sendPrompt(t, tt, "drop me")
		waitTurnDone(t, tt, a, 2)
		sid := a.cur.sid
		dirOf := sessionDirOf(t, sid)

		a.deleteConversation(a.cur)
		tt.Frame()
		if _, err := os.Stat(dirOf); !os.IsNotExist(err) {
			t.Fatalf("the session folder stayed at %s", dirOf)
		}
		if _, err := os.Stat(filepath.Join(a.sessionRoot(), ".trash", sid)); !os.IsNotExist(err) {
			t.Fatal("the chat went to the trash though trashSessions is false")
		}
	})
}

// assertPairedToolCalls checks every tool call in a chat-completions request
// has a tool result with its id before the next assistant message.
func assertPairedToolCalls(t *testing.T, body map[string]any) {
	t.Helper()
	msgs, _ := body["messages"].([]any)
	var open []string
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		role, _ := msg["role"].(string)
		switch role {
		case "assistant":
			if len(open) != 0 {
				t.Fatalf("tool call(s) %v have no result before the next assistant message", open)
			}
			calls, _ := msg["tool_calls"].([]any)
			for _, c := range calls {
				cm, _ := c.(map[string]any)
				if id, _ := cm["id"].(string); id != "" {
					open = append(open, id)
				}
			}
		case "tool":
			id, _ := msg["tool_call_id"].(string)
			for i, want := range open {
				if want == id {
					open = append(open[:i], open[i+1:]...)
					break
				}
			}
		}
	}
	if len(open) != 0 {
		t.Fatalf("the request carries bare tool call(s): %v", open)
	}
}

// TestCrashSnapshotRepaired leaves a transcript with a tool call and no
// result, as a crash would, and opens the app: the call is repaired before
// anything is sent, so the model never receives a bare call.
func TestCrashSnapshotRepaired(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	trusted := true
	sid := "1700000000000000000-1"
	sdir := sessionDirOf(t, sid)
	writeTestFile(t, filepath.Join(sdir, "transcript.json"), `{"items":[
{"role":"user","contents":[{"type":"text","text":"look at note.txt"}]},
{"role":"assistant","id":"1","contents":[{"type":"functionCall","callID":"call-1","name":"read_file","arguments":"{\"path\":\"note.txt\"}"}]}
]}`)
	at := time.Now().Add(-time.Hour)
	if err := transcript.WriteMeta(sdir, transcript.Meta{
		Title: "crashed chat", ProjectPath: dir, Trusted: true,
		Provider: "openai", Model: "m", CreatedAt: at, UpdatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}

	fm, baseURL := newFakeModel(t, modelTurn{text: "recovered"})
	a := newTestApp(t, config{
		BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
	})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if len(a.convs.Peek()) != 1 || a.cur == nil || a.cur.sid != sid {
		t.Fatalf("restored chats = %d, cur = %v", len(a.convs.Peek()), a.cur)
	}
	raw, err := os.ReadFile(filepath.Join(sdir, "transcript.json"))
	if err != nil {
		t.Fatal(err)
	}
	var repaired struct {
		Items []struct {
			Role     string `json:"role"`
			Contents []struct {
				Type   string `json:"type"`
				CallID string `json:"callID"`
				Result string `json:"result"`
			} `json:"contents"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &repaired); err != nil {
		t.Fatalf("transcript.json: %v\n%s", err, raw)
	}
	if len(repaired.Items) != 3 || repaired.Items[2].Role != "tool" ||
		len(repaired.Items[2].Contents) != 1 || repaired.Items[2].Contents[0].Type != "functionResult" ||
		repaired.Items[2].Contents[0].CallID != "call-1" ||
		repaired.Items[2].Contents[0].Result != "[harness] this tool call has no result: read_file" {
		t.Fatalf("the crashed transcript was not repaired on disk:\n%s", raw)
	}
	events, err := session.Events(sdir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ev := range events {
		if ev.Type == "repair" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the repair is not in the journal: %v", events)
	}

	sendPrompt(t, tt, "after crash")
	waitTurnDone(t, tt, a, 4)
	body := fm.bodyAt(0)
	assertPairedToolCalls(t, body)
	results := toolResultsOf(body)
	if len(results) != 1 || !strings.Contains(results[0], "[harness] this tool call has no result: read_file") {
		t.Fatalf("tool results = %v, want the harness note for the lost call", results)
	}
}

// TestMessageDuringRunBecomesNextTurn sends a message while the model call
// is in flight: it waits in the queue card and runs as a turn of its own
// once the first turn ends, with its own reply.
func TestMessageDuringRunBecomesNextTurn(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 400 * time.Millisecond},
		modelTurn{text: "second answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	deadline := time.Now().Add(5 * time.Second)
	for fm.requests() < 1 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.busy.Peek() {
		t.Fatal("the run finished before the message could be sent")
	}
	typeEnter(t, tt, "next message")
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("the draft stayed %q after the message went to the queue", got)
	}
	if turns := a.turns.Peek(); len(turns) != 2 {
		t.Fatalf("turns after queuing = %d, want 2: a queued message is not a turn yet", len(turns))
	}

	waitTurnDone(t, tt, a, 4)
	if fm.requests() < 2 {
		t.Fatalf("the model was called %d times, want the queued message to start a turn", fm.requests())
	}
	users := userTextsOf(fm.bodyAt(1))
	if len(users) == 0 || users[len(users)-1] != "next message" {
		t.Fatalf("second request user texts = %v, want next message last", users)
	}
	turns := a.turns.Peek()
	if !turns[2].mine || turns[2].text.Peek() != "next message" {
		t.Fatalf("third turn = %+v, want the queued message as the user's", turns[2])
	}
	if got := turns[3].text.Peek(); !strings.Contains(got, "second answer") {
		t.Fatalf("reply = %q, want the answer to the queued message", got)
	}
}

// TestStopCommandKillsToolProcess stops a run while its shell command is
// sleeping: /stop cancels the turn, the command's process is killed, and the
// stopped turn leaves no unanswered tool call in the transcript.
func TestStopCommandKillsToolProcess(t *testing.T) {
	isolateHome(t)
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	cmd := "echo started > started.txt; sleep 2; echo done > marker.txt"
	if strings.HasPrefix(sh.Name, "pwsh") || strings.HasPrefix(sh.Name, "powershell") {
		cmd = "Set-Content -Path started.txt -Value started; Start-Sleep -Seconds 2; Set-Content -Path marker.txt -Value done"
	}
	args, _ := json.Marshal(map[string]string{"command": cmd})
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "should not be reached"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "run the slow command")
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if _, err := os.Stat(filepath.Join(dir, "started.txt")); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(dir, "started.txt")); err != nil {
		t.Fatalf("the shell command never started: %v (%q)", err, tt.Texts())
	}

	typeEnter(t, tt, "/stop")
	waitTurnDone(t, tt, a, 2)
	if a.busy.Peek() {
		t.Fatal("still busy after /stop")
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "marker.txt")); err == nil {
		t.Fatal("the stopped shell command kept running and wrote its marker")
	}
	if fm.requests() != 1 {
		t.Fatalf("the model was called %d times, want only the one that asked for the command", fm.requests())
	}
	raw, err := os.ReadFile(a.cur.store.Path())
	if err != nil {
		t.Fatalf("the stopped turn left no transcript: %v", err)
	}
	var file struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("transcript.json: %v\n%s", err, raw)
	}
	if len(file.Items) == 0 {
		t.Fatalf("the stopped turn left an empty transcript:\n%s", raw)
	}
	saved := string(raw)
	if !strings.Contains(saved, "run the slow command") {
		t.Fatalf("the stopped turn lost the prompt: %s", raw)
	}
	if !strings.Contains(saved, session.NoResultText("bash")) {
		t.Fatalf("the unanswered call got no harness result: %s", raw)
	}
	if !strings.Contains(saved, "the user stopped this turn") {
		t.Fatalf("the stopped turn left no note for the model: %s", raw)
	}
	st, err := transcript.Open(a.cur.store.Dir())
	if err != nil {
		t.Fatalf("reopen the transcript: %v", err)
	}
	if _, changed := session.RepairItemsWith(st.ItemsCopy(), session.RepairNote); changed {
		t.Fatalf("the stopped turn left an unanswered tool call: %s", raw)
	}
}

// TestStoppedTurnKeepsContextForNextMessage stops a turn while the model is
// still answering and asks a follow-up: the next request must still carry
// what was asked and the note that the turn was stopped.
func TestStoppedTurnKeepsContextForNextMessage(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "late answer", delay: 5 * time.Second},
		modelTurn{text: "You asked me to remember the blue elephant."},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "remember the blue elephant")
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() == 0 {
		t.Fatal("the model was never called")
	}
	typeEnter(t, tt, "/stop")
	waitTurnDone(t, tt, a, 2)
	if a.busy.Peek() {
		t.Fatal("still busy after /stop")
	}
	sendPrompt(t, tt, "what did I ask you to remember?")
	waitTurnDone(t, tt, a, 4)
	body := fm.bodyAt(1)
	if body == nil {
		t.Fatal("the follow-up never reached the model")
	}
	users := userTextsOf(body)
	foundPrompt, foundNote := false, false
	for _, u := range users {
		if strings.Contains(u, "remember the blue elephant") {
			foundPrompt = true
		}
		if strings.Contains(u, "the user stopped this turn") {
			foundNote = true
		}
	}
	if !foundPrompt || !foundNote {
		t.Fatalf("the follow-up lost the stopped turn: prompt %v, note %v, users %q", foundPrompt, foundNote, users)
	}
}

// TestUndoRestoresFiles checks /undo puts the files of the last turn back
// byte for byte, /rewind-files is the same command, and a chat without kept
// changes says so.
func TestUndoRestoresFiles(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	const original = "line one\r\nline two\r\n"
	writeTestFile(t, note, original)
	writeArgs, _ := json.Marshal(map[string]string{"path": "note.txt", "content": "first change\n"})
	editArgs, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "line one", "new_text": "line ONE"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-0", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeArgs)}},
		modelTurn{text: "written"},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(editArgs)}},
		modelTurn{text: "edited"},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "rewrite note.txt")
	waitTurnDone(t, tt, a, 2)
	if got, _ := os.ReadFile(note); string(got) != "first change\n" {
		t.Fatalf("after write_file note.txt = %q", got)
	}

	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if got, _ := os.ReadFile(note); string(got) != original {
		t.Fatalf("after /undo note.txt = %q, want %q", got, original)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Restored 1 file(s) to how they were before turn 1") {
		t.Fatalf("/undo reply = %q", reply)
	}

	// The next turn edits the restored file; /rewind-files is the same undo.
	sendPrompt(t, tt, "change it again")
	waitTurnDone(t, tt, a, 6)
	if got, _ := os.ReadFile(note); !strings.Contains(string(got), "line ONE") {
		t.Fatalf("after the edit note.txt = %q, want the edited line", got)
	}
	sendPrompt(t, tt, "/rewind-files")
	tt.Frame()
	if got, _ := os.ReadFile(note); string(got) != original {
		t.Fatalf("after /rewind-files note.txt = %q, want %q", got, original)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "before turn 2") {
		t.Fatalf("/rewind-files reply = %q", reply)
	}
	saved := strings.Join(savedTexts(t, a.cur.store.Path()), "\n")
	if !strings.Contains(saved, "[harness] the user undid the file changes of turn 1") {
		t.Fatalf("the undo was not noted in the transcript:\n%s", saved)
	}

	// A chat with no kept changes says there is nothing to undo.
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Nothing to undo") {
		t.Fatalf("/undo on a fresh chat = %q", reply)
	}
}

// TestChatCommands checks /rename, /new, /resume (by name and by recency),
// /clear and /stop at rest.
func TestChatCommands(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "answer one"},
		modelTurn{text: "answer two"},
		modelTurn{text: "fresh answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first chat")
	waitTurnDone(t, tt, a, 2)
	first := a.cur

	sendPrompt(t, tt, "/stop")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Nothing is running") {
		t.Fatalf("/stop at rest = %q", reply)
	}

	sendPrompt(t, tt, "/rename Renamed chat")
	tt.Frame()
	if got := first.title.Peek(); got != "Renamed chat" {
		t.Fatalf("title after /rename = %q", got)
	}
	if meta := readMeta(t, first.store); meta.Title != "Renamed chat" {
		t.Fatalf("meta.json title = %q", meta.Title)
	}

	sendPrompt(t, tt, "/new")
	tt.Frame()
	if a.cur == first {
		t.Fatal("/new did not open a new chat")
	}
	if len(a.convs.Peek()) != 2 {
		t.Fatalf("%d chats after /new, want 2", len(a.convs.Peek()))
	}
	if turns := a.turns.Peek(); len(turns) != 0 {
		t.Fatalf("the new chat has %d turns", len(turns))
	}

	sendPrompt(t, tt, "/resume Renamed")
	tt.Frame()
	if a.cur != first {
		t.Fatalf("/resume by name opened %q", a.cur.title.Peek())
	}
	if turns := a.turns.Peek(); len(turns) != 2 || turns[1].text.Peek() != "answer one" {
		t.Fatalf("the resumed chat has %d turns", len(a.turns.Peek()))
	}

	// A second chat, newer than the first: /resume with no argument goes to it.
	sendPrompt(t, tt, "/new")
	tt.Frame()
	second := a.cur
	sendPrompt(t, tt, "second chat")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "/new")
	tt.Frame()
	sendPrompt(t, tt, "/resume")
	tt.Frame()
	if a.cur != second {
		t.Fatalf("/resume without an argument opened %q, want the latest other chat", a.cur.title.Peek())
	}

	// /clear empties the chat: its transcript and the next request's history.
	sendPrompt(t, tt, "/resume Renamed")
	tt.Frame()
	sendPrompt(t, tt, "/clear")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Cleared this chat") {
		t.Fatalf("/clear reply = %q", reply)
	}
	if raw, err := os.ReadFile(first.store.Path()); err == nil {
		t.Fatalf("the cleared transcript is still on disk: %s", raw)
	}
	sendPrompt(t, tt, "fresh start")
	waitTurnDone(t, tt, a, 4)
	users := userTextsOf(fm.bodyAt(2))
	if len(users) != 1 || !strings.Contains(users[0], "fresh start") {
		t.Fatalf("the request after /clear = %v, want only the new message", users)
	}
	if strings.Contains(strings.Join(users, "|"), "first chat") {
		t.Fatalf("the cleared history came back: %v", users)
	}
}

// TestConcurrentChatsStaySeparate runs two chats in two folders at the same
// time (one folder each, so neither is refused by the other's workspace lock):
// each transcript and each request carries only its own messages. The two
// answers wait on gates, so both model calls are certainly in flight before
// either finishes and the test never depends on machine speed.
func TestConcurrentChatsStaySeparate(t *testing.T) {
	isolateProfile(t)
	dir1, dir2 := t.TempDir(), t.TempDir()
	gate1, gate2 := make(chan struct{}), make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "alpha answer", gate: gate1},
		modelTurn{text: "beta answer", gate: gate2},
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
	sendPrompt(t, tt, "alpha")
	alpha := a.cur
	waitFor(t, func() bool { return fm.requests() == 1 })

	a.projID.Set(2)
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "beta")
	beta := a.cur
	waitFor(t, func() bool { return fm.requests() == 2 })
	if a.running != 2 {
		t.Fatalf("running = %d while both chats wait on the model, want 2", a.running)
	}

	close(gate1)
	close(gate2)
	waitNoRuns(t, tt, a)
	if alpha.store == nil || beta.store == nil ||
		alpha.store.MetaCopy().Turn != 1 || beta.store.MetaCopy().Turn != 1 {
		t.Fatalf("turns = %d and %d, want 1 and 1", alpha.store.MetaCopy().Turn, beta.store.MetaCopy().Turn)
	}
	alphaSaved := strings.Join(savedTexts(t, alpha.store.Path()), "\n")
	betaSaved := strings.Join(savedTexts(t, beta.store.Path()), "\n")
	if !strings.Contains(alphaSaved, "alpha") || !strings.Contains(alphaSaved, "alpha answer") ||
		strings.Contains(alphaSaved, "beta") {
		t.Fatalf("alpha transcript:\n%s", alphaSaved)
	}
	if !strings.Contains(betaSaved, "beta") || !strings.Contains(betaSaved, "beta answer") ||
		strings.Contains(betaSaved, "alpha") {
		t.Fatalf("beta transcript:\n%s", betaSaved)
	}
	if n := fm.requests(); n != 2 {
		t.Fatalf("model calls = %d, want 2", n)
	}
	for i := 0; i < 2; i++ {
		users := strings.Join(userTextsOf(fm.bodyAt(i)), "|")
		hasAlpha := strings.Contains(users, "alpha")
		hasBeta := strings.Contains(users, "beta")
		if hasAlpha == hasBeta {
			t.Fatalf("request %d carries alpha=%v beta=%v: %s", i, hasAlpha, hasBeta, users)
		}
	}
}
