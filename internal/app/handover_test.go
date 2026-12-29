package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
)

// waitTurnText frames the window until the turn's text contains want.
func waitTurnText(t *testing.T, tt *ui.Tester, turn *turn, want string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if strings.Contains(turn.text.Peek(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the turn never showed %q: %q", want, turn.text.Peek())
}

// waitReplyText frames the window until the last reply shows want: a command
// that finishes its work in the background (e.g. /handover, /compact,
// /memory tidy) replaces its pending notice with the result later.
func waitReplyText(t *testing.T, tt *ui.Tester, a *app, want string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if strings.Contains(lastReplyText(a), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the reply never showed %q: %q", want, lastReplyText(a))
}

// waitHandoverNotice frames the window until the last reply shows want:
// /handover finishes its model call in the background after its first
// "writing" notice.
func waitHandoverNotice(t *testing.T, tt *ui.Tester, a *app, want string) {
	t.Helper()
	waitReplyText(t, tt, a, want)
}

// handoverAudits returns the audit entries /handover wrote for sid with the
// given action, newest last.
func handoverAudits(sid, action string) []audit.Entry {
	var out []audit.Entry
	for _, e := range audit.Recent(200) {
		if e.Type == audit.TypeFile && e.Tool == "/handover" && e.Session == sid && e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

// handoverAnswer is a complete five-section answer for /handover tests.
const handoverAnswer = `## Objective
Ship the /handover command.

## Important Details
### 关键约束
Read and write inside the project folder; no network calls.

### 关键决策
Write the handover in one model call over the chat transcript.

## Work State
### Completed
The command is added.

### Active
Writing tests.

### Blocked
None.

## Next Move
1. Run go test ./internal/app and check it passes.

## Relevant Files
- internal/app/handover.go — the command.
`

// TestHandoverCommandWritesHandoverFile checks /handover asks the model once
// with the five-section prompt and the session facts, strips a code fence
// and writes handover.md in the project folder.
func TestHandoverCommandWritesHandoverFile(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "```markdown\n" + handoverAnswer + "```"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "add the handover command")
	sendTurn(t, tt, a, "/handover")
	waitHandoverNotice(t, tt, a, filepath.Join(dir, "handover.md"))
	raw, err := os.ReadFile(filepath.Join(dir, "handover.md"))
	if err != nil {
		t.Fatalf("/handover did not write handover.md: %v (notice %q)", err, lastReplyText(a))
	}
	doc := string(raw)
	for _, want := range []string{
		"# Handover", "## Objective", "Ship the /handover command.", "## Important Details",
		"### 关键约束", "### 关键决策", "## Work State", "### Completed",
		"### Active", "### Blocked", "## Next Move", "## Relevant Files", "internal/app/handover.go",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("handover.md lacks %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "```") {
		t.Errorf("handover.md kept the code fence:\n%s", doc)
	}
	if want := handoverSourceMark + a.cur.sid + " -->"; !strings.Contains(doc, want) {
		t.Errorf("handover.md lacks the source chat marker %q:\n%s", want, doc)
	}
	for _, want := range []string{
		handoverWorkingMark + dir,
		handoverProjectMark + dir + " (trusted: true)",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("handover.md header lacks %q:\n%s", want, doc)
		}
	}
	if notice := lastReplyText(a); !strings.Contains(notice, filepath.Join(dir, "handover.md")) {
		t.Errorf("/handover notice = %q, want the written path", notice)
	}
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (one turn and one handover)", got)
	}
	body := fm.bodyAt(1)
	if sys := systemTextOf(body); !strings.Contains(sys, "## Objective") || !strings.Contains(sys, "## Relevant Files") || !strings.Contains(sys, "handover") {
		t.Errorf("handover system prompt = %q, want the five-section template", sys)
	}
	users := strings.Join(userTextsOf(body), "\n")
	for _, want := range []string{"Session facts", "Working folder: " + dir, "Approval mode: auto", "Tools mounted:", "read_file", "add the handover command"} {
		if !strings.Contains(users, want) {
			t.Errorf("handover input lacks %q:\n%s", want, users)
		}
	}
	// The input closes with an explicit request to write the document, after
	// the transcript: a model that only sees a conversation ending in a
	// question continues answering it instead of writing the handover.
	if !strings.Contains(users, "Now write the handover document") || !strings.Contains(users, "Do not continue the conversation") {
		t.Errorf("handover input lacks the closing request:\n%s", users)
	}
	if strings.LastIndex(users, "Now write the handover document") < strings.LastIndex(users, "add the handover command") {
		t.Errorf("handover request does not come after the transcript:\n%s", users)
	}
	// The command adds no transcript turn, so the audit entry is the record
	// that this chat ran /handover and where the document went.
	writes := handoverAudits(a.cur.sid, "write")
	if len(writes) != 1 {
		t.Fatalf("audit write entries for /handover = %d, want 1: %+v", len(writes), audit.Recent(50))
	}
	if want := filepath.Join(dir, "handover.md"); writes[0].Detail != want {
		t.Errorf("audit write detail = %q, want %q", writes[0].Detail, want)
	}
	if refused := handoverAudits(a.cur.sid, "refused"); len(refused) != 0 {
		t.Errorf("a successful /handover left refused entries: %+v", refused)
	}
}

// TestHandoverHeaderWritesRealFolders: yy writes the header's folder lines
// itself from the chat's provenance, the card still reads the time and the
// source chat from it, and a chat without a project or a sid carries no
// project line or source comment.
func TestHandoverHeaderWritesRealFolders(t *testing.T) {
	at := time.Date(2026, 12, 29, 10, 39, 0, 0, time.Local)
	h := handoverHeader(at, handoverOrigin{sid: "chat-1", workingFolder: `C:/work/chat`, projectFolder: `D:/proj`, projectTrusted: true})
	for _, want := range []string{
		"# Handover\n\n",
		"> Generated by yy /handover on 2026-12-29 10:39.\n",
		"> Working folder: C:/work/chat\n",
		"> Project folder: D:/proj (trusted: true)\n",
		handoverSourceMark + "chat-1 -->\n",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("header lacks %q:\n%s", want, h)
		}
	}
	if got := handoverGeneratedAt(h); got != "2026-12-29 10:39" {
		t.Errorf("handoverGeneratedAt(header) = %q, want the generated time", got)
	}
	if got := handoverSourceSID(h); got != "chat-1" {
		t.Errorf("handoverSourceSID(header) = %q, want chat-1", got)
	}
	bare := handoverHeader(at, handoverOrigin{workingFolder: `C:/work/chat`})
	if strings.Contains(bare, "Project folder") || strings.Contains(bare, handoverSourceMark) {
		t.Errorf("header of a chat without a project or sid has extra lines:\n%s", bare)
	}
}

// TestHandoverHeaderFoldersComeFromFactsNotModel: a model answer naming a
// wrong folder does not put that path in the header; the header keeps the
// working folder and project folder yy knows.
func TestHandoverHeaderFoldersComeFromFactsNotModel(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	wrong := `C:/Users/nobody/.yy/workspaces/old-chat`
	answer := strings.Replace(handoverAnswer, "- internal/app/handover.go — the command.",
		"- "+wrong+`\handover.md — the document.`, 1)
	_, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: answer})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "work")
	sendTurn(t, tt, a, "/handover")
	waitHandoverNotice(t, tt, a, filepath.Join(dir, handoverName))
	raw, err := os.ReadFile(filepath.Join(dir, handoverName))
	if err != nil {
		t.Fatalf("/handover did not write handover.md: %v", err)
	}
	doc := string(raw)
	header, _, _ := strings.Cut(doc, "\n## ")
	if !strings.Contains(header, handoverWorkingMark+dir) {
		t.Errorf("header lacks the real working folder %q:\n%s", dir, header)
	}
	if !strings.Contains(header, handoverProjectMark+dir+" (trusted: true)") {
		t.Errorf("header lacks the real project folder %q:\n%s", dir, header)
	}
	if strings.Contains(header, wrong) {
		t.Errorf("header took the model's wrong path:\n%s", header)
	}
}

// TestHandoverPromptKeepsOnlyWhatANewSessionCannotKnow pins the prompt rules
// that keep Important Details to constraints and decisions the next session
// cannot get itself: no restating of session facts, one place per fact,
// memories named rather than repeated, paths from facts or tool results, and
// background tasks never claimed running unless the facts list them.
func TestHandoverPromptKeepsOnlyWhatANewSessionCannotKnow(t *testing.T) {
	for _, want := range []string{
		"### 关键约束", "### 关键决策",
		"do not restate what it will see for itself",
		"Write each fact once",
		"name the memory entry",
		"never write that one is still running unless the session facts list it as running",
		"Paths must come from the session facts or a tool result",
		"Keep the five ## headings exactly as written below, in English",
		"even when the body is in another language",
	} {
		if !strings.Contains(handoverPrompt, want) {
			t.Errorf("handoverPrompt lacks %q", want)
		}
	}
	for _, gone := range []string{"### 角色边界", "### 环境约定", "### 可用工具链"} {
		if strings.Contains(handoverPrompt, gone) {
			t.Errorf("handoverPrompt still asks for %q", gone)
		}
	}
}

// TestHandoverFactsListBackgroundTasks: the handover input states this chat's
// background tasks from yy's task list instead of letting the model guess:
// none when there are none, a running task marked as belonging to this app
// run only (not carried over to a new session), finished tasks and other
// chats' tasks left out.
func TestHandoverFactsListBackgroundTasks(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t)
	a, _ := appInProject(t, dir, baseURL, boolPtr(true), nil)
	facts := a.handoverFacts(a.cur)
	if !strings.Contains(facts, "- Background tasks of this chat: none in this app run\n") {
		t.Errorf("facts of a chat without tasks lack the none line:\n%s", facts)
	}
	now := time.Now()
	a.taskMu.Lock()
	a.taskList = append(a.taskList,
		&bgTask{id: 1, convID: a.cur.id, command: "python -m http.server 8765", started: now},
		&bgTask{id: 2, convID: a.cur.id, command: "echo done", started: now, done: true, doneAt: now},
		&bgTask{id: 3, convID: a.cur.id + 999, command: "other chat task", started: now},
	)
	a.taskMu.Unlock()
	facts = a.handoverFacts(a.cur)
	if !strings.Contains(facts, "not carried over to a new session") {
		t.Errorf("facts do not mark a running task as this app run only:\n%s", facts)
	}
	for _, want := range []string{"  - 1: ", "python -m http.server 8765"} {
		if !strings.Contains(facts, want) {
			t.Errorf("facts lack running task detail %q:\n%s", want, facts)
		}
	}
	for _, unwanted := range []string{"echo done", "other chat task"} {
		if strings.Contains(facts, unwanted) {
			t.Errorf("facts list a finished or foreign task %q:\n%s", unwanted, facts)
		}
	}
}

// TestHandoverOnlyMentionAsksForNextStep: a message that is only the
// handover mention goes to the model with yy's note to ask the person what to
// do next and not start work; a message that adds an instruction, or mentions
// another file, goes without that note.
func TestHandoverOnlyMentionAsksForNextStep(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeHandoverDoc(t, dir, handoverAnswer, time.Date(2026, 12, 25, 9, 30, 0, 0, time.Local))
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "Which step should I start with?"},
		modelTurn{text: "Started."},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	for _, text := range []string{
		"@handover.md do the first step",
		"see @handover.md",
		"@notes.txt",
	} {
		expanded := a.expandAtRefs(text)
		if strings.Contains(expanded, "[yy]") {
			t.Fatalf("expandAtRefs(%q) added the ask-first note: %q", text, expanded)
		}
	}
	if got := a.expandAtRefs("@handover.md"); !strings.Contains(got, handoverAskFirst) || !strings.Contains(got, "File `handover.md`:") {
		t.Fatalf("a handover-only message lacks the ask-first note: %q", got)
	}
	sendTurn(t, tt, a, "@handover.md")
	waitTurnDone(t, tt, a, 2)
	first := lastUserText(fm.bodyAt(0))
	if !strings.Contains(first, "ask the person which next step they want") || !strings.Contains(first, "Do not start work") {
		t.Fatalf("the handover-only send lacks yy's ask-first note: %q", first)
	}
	if !strings.Contains(first, "Ship the /handover command.") {
		t.Fatalf("the handover-only send lost the document: %q", first)
	}
	sendTurn(t, tt, a, "@handover.md start with step 1")
	waitTurnDone(t, tt, a, 4)
	if second := lastUserText(fm.bodyAt(1)); strings.Contains(second, "[yy]") {
		t.Fatalf("a message with an instruction got the ask-first note: %q", second)
	}
}

// TestHandoverRefusesBadAnswerAndFailedCall checks an answer missing the
// sections or a failed call leaves an existing handover.md untouched.
func TestHandoverRefusesBadAnswerAndFailedCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "handover.md")
	if err := os.WriteFile(path, []byte("old handover\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "## Objective\nOnly one section."},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom","type":"invalid_request_error","code":"invalid"}}`},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "work")
	sendTurn(t, tt, a, "/handover")
	waitHandoverNotice(t, tt, a, "Important Details")
	if notice := lastReplyText(a); !strings.Contains(notice, "Important Details") || !strings.Contains(notice, "was not written") {
		t.Errorf("bad answer notice = %q, want the missing sections", notice)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "old handover\n" {
		t.Errorf("bad answer changed handover.md: %q", raw)
	}
	sendTurn(t, tt, a, "/handover")
	waitHandoverNotice(t, tt, a, "Could not write the handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "Could not write the handover") {
		t.Errorf("failed call notice = %q", notice)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "old handover\n" {
		t.Errorf("failed call changed handover.md: %q", raw)
	}
	refused := handoverAudits(a.cur.sid, "refused")
	if len(refused) != 2 {
		t.Fatalf("audit refused entries for /handover = %d, want 2 (bad answer and failed call): %+v", len(refused), audit.Recent(50))
	}
	if !strings.Contains(refused[0].Detail, "lacked sections") || !strings.Contains(refused[0].Detail, "Important Details") {
		t.Errorf("bad answer audit detail = %q, want the missing sections", refused[0].Detail)
	}
	if !strings.Contains(refused[1].Detail, "model call failed") {
		t.Errorf("failed call audit detail = %q, want the model call failure", refused[1].Detail)
	}
	if writes := handoverAudits(a.cur.sid, "write"); len(writes) != 0 {
		t.Errorf("a refused /handover left write entries: %+v", writes)
	}
}

// TestHandoverRefusesWhenBusyEmptySideOrNoKey checks the command refuses
// without calling the model or writing a file in those cases.
func TestHandoverRefusesWhenBusyEmptySideOrNoKey(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendTurn(t, tt, a, "/handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "Nothing to hand over yet") {
		t.Errorf("empty chat notice = %q", notice)
	}
	if fm.requests() != 0 {
		t.Fatalf("empty chat reached the model %d times", fm.requests())
	}
	sendTurn(t, tt, a, "hello")
	a.busy.Set(true)
	a.handoverCommand("/handover")
	a.busy.Set(false)
	if notice := lastReplyText(a); !strings.Contains(notice, "run is in flight") {
		t.Errorf("busy notice = %q", notice)
	}
	a.cur.side = true
	a.handoverCommand("/handover")
	a.cur.side = false
	if notice := lastReplyText(a); !strings.Contains(notice, "main chat") {
		t.Errorf("side chat notice = %q", notice)
	}
	a.cfg.APIKey = ""
	a.handoverCommand("/handover")
	if notice := lastReplyText(a); !strings.Contains(notice, "API key") {
		t.Errorf("no-key notice = %q", notice)
	}
	if fm.requests() != 1 {
		t.Errorf("model requests = %d, want only the hello turn", fm.requests())
	}
	if _, err := os.Stat(filepath.Join(dir, "handover.md")); err == nil {
		t.Fatal("a refused /handover wrote handover.md")
	}
}

// TestHandoverRedactsSecretsInDocument checks token shapes the model repeats
// are masked in handover.md while the Markdown layout stays intact.
func TestHandoverRedactsSecretsInDocument(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	answer := strings.Replace(handoverAnswer, "- internal/app/handover.go — the command.",
		"- internal/app/handover.go — the command.\n- used key sk-1234567890abcdef and postgres://user:hunter2@db.example/app", 1)
	_, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: answer})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "work")
	sendTurn(t, tt, a, "/handover")
	waitHandoverNotice(t, tt, a, filepath.Join(dir, "handover.md"))
	raw, err := os.ReadFile(filepath.Join(dir, "handover.md"))
	if err != nil {
		t.Fatalf("/handover did not write handover.md: %v", err)
	}
	doc := string(raw)
	if strings.Contains(doc, "sk-1234567890abcdef") || strings.Contains(doc, "hunter2") {
		t.Errorf("handover.md kept a secret:\n%s", doc)
	}
	if !strings.Contains(doc, "[redacted]") {
		t.Errorf("handover.md lacks the redaction marker:\n%s", doc)
	}
	if !strings.Contains(doc, "\n\n## Next Move\n") || !strings.Contains(doc, "\n### Blocked\nNone.\n") {
		t.Errorf("handover.md lost its Markdown layout:\n%s", doc)
	}
}

// TestMissingHandoverSectionsAndTrim checks the section check tolerates
// heading depth and case, and long input keeps its head and newest tail.
func TestMissingHandoverSectionsAndTrim(t *testing.T) {
	if missing := missingHandoverSections(handoverAnswer); len(missing) != 0 {
		t.Errorf("complete answer reported missing %v", missing)
	}
	shallow := strings.ReplaceAll(handoverAnswer, "## ", "### ")
	if missing := missingHandoverSections(shallow); len(missing) != 0 {
		t.Errorf("deeper headings reported missing %v", missing)
	}
	if missing := missingHandoverSections("## Objective\nOnly this."); len(missing) != 4 {
		t.Errorf("partial answer missing = %v, want 4 sections", missing)
	}
	for name, text := range map[string]string{
		"numbered":      "## 1. Objective\n## 2. Important Details\n## 3. Work State\n## 4. Next Move\n## 5. Relevant Files",
		"punctuated":    "## Objective:\n## Important Details：\n## Work State.\n## Next Move:\n## Relevant Files:",
		"emphasized":    "## **Objective**\n## *Important Details*\n## Work State\n## Next Move\n## Relevant Files",
		"parenthetical": "## Objective (goal)\n## Important Details（重要细节）\n## Work State\n## Next Move\n## Relevant Files",
		"localized":     "## 目标\n## 重要细节\n## 工作状态\n## 下一步\n## 相关文件",
	} {
		if missing := missingHandoverSections(text); len(missing) != 0 {
			t.Errorf("%s headings reported missing %v", name, missing)
		}
	}
	if got := stripHandoverFence("```markdown\n## Objective\n```"); got != "## Objective" {
		t.Errorf("stripHandoverFence = %q", got)
	}
	short := "short transcript"
	if trimHandoverInput(short) != short {
		t.Error("trimHandoverInput changed a short transcript")
	}
	long := "HEAD " + strings.Repeat("x", handoverMaxRunes) + " TAIL"
	got := trimHandoverInput(long)
	if n := len([]rune(got)); n > handoverMaxRunes {
		t.Errorf("trimmed input has %d runes, want at most %d", n, handoverMaxRunes)
	}
	if !strings.HasPrefix(got, "HEAD ") || !strings.HasSuffix(got, " TAIL") || !strings.Contains(got, "older messages omitted") {
		t.Errorf("trimmed input lost its head, tail or marker: %q...%q", got[:20], got[len(got)-20:])
	}
}

// TestHandoverDoesNotBlockTheWindow checks sending /handover returns to the
// window at once while its model call is still streaming: the call ran on the
// window's thread and froze yy until the model answered. The pending notice
// shows while the call waits, a second /handover is refused without reaching
// the model, the window keeps drawing, and the result replaces the pending
// notice and refreshes the handover card.
func TestHandoverDoesNotBlockTheWindow(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	// Release the gated model call even when the test fails early, so the
	// test server can close its open request.
	defer releaseGate()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: handoverAnswer, gate: gate},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "work")
	before := len(a.turns.Peek())
	a.draft.Set("/handover")
	done := make(chan struct{})
	go func() {
		a.send()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		releaseGate()
		<-done
		t.Fatal("sending /handover blocked the window while the model call was pending")
	}
	tt.Frame()
	if got := len(a.turns.Peek()); got != before+2 {
		t.Fatalf("turns after /handover = %d, want the pending exchange (%d)", got, before+2)
	}
	pending := a.turns.Peek()[before+1]
	if !strings.Contains(pending.text.Peek(), "Writing the handover document") {
		t.Fatalf("pending notice = %q, want the writing notice", pending.text.Peek())
	}
	// A second /handover while the first is pending is refused at once.
	a.draft.Set("/handover")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "being written already") {
		t.Fatalf("second /handover notice = %q", got)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests while pending = %d, want 2 (turn + one handover)", fm.requests())
	}
	if _, err := os.Stat(filepath.Join(dir, handoverName)); !os.IsNotExist(err) {
		t.Fatalf("handover.md appeared before the model answered: %v", err)
	}
	if !tt.HasText("being written already") {
		t.Fatalf("the window did not draw the refusal: %q", tt.Texts())
	}
	releaseGate()
	waitTurnText(t, tt, pending, filepath.Join(dir, handoverName))
	if a.cur.handoverPending.Load() {
		t.Fatal("the pending guard stayed set after the handover finished")
	}
	raw, err := os.ReadFile(filepath.Join(dir, handoverName))
	if err != nil || !strings.Contains(string(raw), "Ship the /handover command.") {
		t.Fatalf("handover.md after the call = %q (%v)", raw, err)
	}
	if !a.handoverCardNow().ok() {
		t.Fatal("the handover card was not refreshed after /handover wrote handover.md")
	}
}

// TestHandoverTimeoutReleasesPendingGuard checks a model call that never
// answers is stopped at the timeout: the notice says so, no file is written
// and the pending guard is released so a later /handover runs again.
func TestHandoverTimeoutReleasesPendingGuard(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	defer close(gate)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: handoverAnswer, gate: gate},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	old := handoverTimeout
	handoverTimeout = 150 * time.Millisecond
	defer func() { handoverTimeout = old }()
	sendAndWait(t, tt, a, "work")
	before := len(a.turns.Peek())
	a.draft.Set("/handover")
	a.send()
	tt.Frame()
	pending := a.turns.Peek()[before+1]
	waitTurnText(t, tt, pending, "timed out")
	if a.cur.handoverPending.Load() {
		t.Fatal("the pending guard stayed set after the timeout")
	}
	if _, err := os.Stat(filepath.Join(dir, handoverName)); !os.IsNotExist(err) {
		t.Fatalf("a timed-out /handover wrote handover.md: %v", err)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want the turn and one timed-out handover", fm.requests())
	}
}

// TestHandoverResultRefusesEmptyAnswer: a blank answer gets its own notice
// instead of claiming all five sections are missing, and writes no file.
func TestHandoverResultRefusesEmptyAnswer(t *testing.T) {
	dir := t.TempDir()
	notice, wrote, reason := handoverResult(dir, "  \n\n ", nil, false, handoverOrigin{})
	if wrote {
		t.Fatal("handoverResult wrote a file for an empty answer")
	}
	if !strings.Contains(reason, "empty") {
		t.Errorf("empty answer reason = %q, want the empty answer", reason)
	}
	if !strings.Contains(notice, "handover.md") {
		t.Errorf("notice does not mention handover.md: %q", notice)
	}
	if _, err := os.Stat(filepath.Join(dir, handoverName)); !os.IsNotExist(err) {
		t.Errorf("handover.md exists after an empty answer: %v", err)
	}
}
