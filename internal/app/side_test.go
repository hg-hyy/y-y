package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/sandbox"
	"yy/internal/session"
)

// TestSideChatOpensWithBriefAndDoesNotTouchMain checks /side opens a
// read-only side chat on its own agent with a brief of the main chat: the
// main transcript is unchanged, only one journal line is added, the banner
// shows, the side request carries the brief and the read-only tool set, and
// /side off deletes the side folder and returns to the main chat.
func TestSideChatOpensWithBriefAndDoesNotTouchMain(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "main answer"},
		modelTurn{text: "side answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "fix the login bug")
	waitTurnDone(t, tt, a, 2)
	main := a.cur
	mainDir := main.store.Dir()
	beforeTranscript, err := os.ReadFile(main.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	beforeItems := len(main.store.ItemsCopy())

	a.sideCommand("/side", "why does the test fail?")
	if a.cur == nil || !a.cur.side {
		t.Fatalf("side chat did not open: %+v", a.cur)
	}
	side := a.cur
	if side.sideParent != main.id {
		t.Fatalf("side chat parent = %d, want %d", side.sideParent, main.id)
	}
	waitTurnDone(t, tt, a, 2)
	if got := lastReplyText(a); got != "side answer" {
		t.Fatalf("side reply = %q, want side answer", got)
	}
	// The banner names the side chat and says it is read-only.
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{tr("Side chat · read-only", "侧栏 · 只读"), tr("main chat", "主聊天")} {
		if !strings.Contains(texts, want) {
			t.Fatalf("side banner missing %q: %q", want, texts)
		}
	}
	// The main chat's transcript is untouched and only one journal line was
	// added there.
	afterTranscript, err := os.ReadFile(main.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(beforeTranscript) != string(afterTranscript) {
		t.Fatalf("the main transcript changed while the side chat ran (%d -> %d bytes)", len(beforeTranscript), len(afterTranscript))
	}
	if got := len(main.store.ItemsCopy()); got != beforeItems {
		t.Fatalf("main items = %d, want %d", got, beforeItems)
	}
	events, err := session.Events(mainDir)
	if err != nil {
		t.Fatal(err)
	}
	sideEvents := 0
	for _, ev := range events {
		if ev.Type == "side" {
			sideEvents++
			if !strings.Contains(ev.Text, "opened (seed") {
				t.Fatalf("side journal event = %q, want the seed stats", ev.Text)
			}
		}
	}
	if sideEvents != 1 {
		t.Fatalf("main journal side events = %d, want 1", sideEvents)
	}
	// The side request carries the brief as a hidden harness message, the
	// question, the side prompt and only the read-only tools.
	req := fm.bodyAt(1)
	joined := strings.Join(userTextsOf(req), "\n")
	for _, want := range []string{
		"[harness] side-chat brief of the main chat",
		"## Main goal",
		"fix the login bug",
		"why does the test fail?",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("side request missing %q:/n%s", want, joined)
		}
	}
	if sys := systemTextOf(req); !strings.Contains(sys, "read-only side chat") {
		t.Fatalf("side system prompt is not the side prompt: %q", sys)
	}
	tools := toolNamesOf(req)
	if !hasString(tools, "read_file") {
		t.Fatalf("side request has no read_file: %v", tools)
	}
	for _, banned := range []string{"write_file", "edit_file", "bash", "research", "ask_user", "run_script", "desktop_mouse"} {
		if hasString(tools, banned) {
			t.Fatalf("side request mounts %q: %v", banned, tools)
		}
	}
	for _, name := range tools {
		if !researchTools[name] {
			t.Fatalf("side request mounts %q, outside the read-only set: %v", name, tools)
		}
	}
	// The brief is not shown as a user turn in the side chat.
	if turns := a.turns.Peek(); len(turns) != 2 || turns[0].text.Peek() != "why does the test fail?" {
		t.Fatalf("side turns = %d, first = %q; want the question first and no brief bubble", len(turns), turns[0].text.Peek())
	}

	sideDir := sessionDirOf(t, side.sid)
	a.sideCommand("/side", "off")
	tt.Frame()
	if a.cur != main {
		t.Fatalf("after /side off the window shows %+v, want the main chat", a.cur)
	}
	if a.sideFor(main) != nil {
		t.Fatal("the side chat is still attached to the main chat")
	}
	if _, err := os.Stat(sideDir); err == nil {
		t.Fatalf("side folder %s survived /side off", sideDir)
	}
	if got := strings.Join(tt.Texts(), "\n"); strings.Contains(got, tr("Side chat · read-only", "侧栏 · 只读")) {
		t.Fatalf("the side banner is still shown after closing: %q", got)
	}
	if after, err := os.ReadFile(main.store.Path()); err != nil || string(after) != string(beforeTranscript) {
		t.Fatalf("the main transcript changed after closing the side chat")
	}
}

// TestSideChatGateIsReadOnly checks the side gate refuses tools outside the
// read-only set with the side chat named, allows a read inside the workspace
// and fails closed on a path rule that would need the person.
func TestSideChatGateIsReadOnly(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	gate := readOnlyGate(a, sideGateWho).(agent.Hooks).Function
	if gate == nil {
		t.Fatal("readOnlyGate has no function hook")
	}
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	call := func(name, args string) (string, bool) {
		ran := false
		tl := functool.MustNew(functool.Config{Name: name, Description: "test", ArgName: "x"},
			func(ctx context.Context, x string) (string, error) { return "ran", nil })
		res, err := gate(func(context.Context) (any, error) {
			ran = true
			return "ran", nil
		}, ctx, &agent.FunctionInvocationContext{Function: tl, CallID: "c1", Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text, _ := res.(string)
		return text, ran
	}
	if text, ran := call("read_file", `{"path":"note.txt"}`); !ran || text != "ran" {
		t.Errorf("read_file in the workspace did not run: %q ran=%v", text, ran)
	}
	for _, tc := range []struct{ name, args, want string }{
		{"write_file", `{"path":"a.txt","content":"x"}`, "the read-only side chat may not call write_file"},
		{"bash", `{"command":"ls"}`, "the read-only side chat may not call bash"},
		{"ask_user", `{"question":"?"}`, "the read-only side chat may not call ask_user"},
	} {
		text, ran := call(tc.name, tc.args)
		if ran || !strings.Contains(text, tc.want) {
			t.Errorf("%s: got %q ran=%v, want a refusal containing %q", tc.name, text, ran, tc.want)
		}
	}
	if text, ran := call("read_file", `{"path":".env"}`); ran || !strings.HasPrefix(text, "Error:") {
		t.Errorf("read_file .env: got %q ran=%v, want a fail-closed Error", text, ran)
	}
}

// TestSideChatRunsWhileMainIsBusy checks a side chat can be asked while the
// main chat's turn is still running: the main run is not interrupted, the
// side answer arrives first, and closing the side chat brings the main chat
// back with its finished answer.
func TestSideChatRunsWhileMainIsBusy(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "main answer", delay: 1500 * time.Millisecond},
		modelTurn{text: "side answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	main := a.cur
	sendPrompt(t, tt, "long task")
	if !a.busy.Peek() {
		t.Fatal("the main chat is not busy after sending")
	}
	a.sideCommand("/side", "quick question")
	if a.cur == nil || !a.cur.side {
		t.Fatalf("side chat did not open while the main chat runs: %+v", a.cur)
	}
	waitTurnDone(t, tt, a, 2)
	if got := lastReplyText(a); got != "side answer" {
		t.Fatalf("side reply = %q, want side answer", got)
	}
	// The main chat kept running in the background and finishes on its own.
	deadline := time.Now().Add(10 * time.Second)
	for main.busy && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if main.busy {
		t.Fatal("the main chat's run did not finish while the side chat was open")
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want 2 (main and side)", fm.requests())
	}
	a.sideCommand("/side", "off")
	tt.Frame()
	if a.cur != main {
		t.Fatalf("after closing, the window shows %+v, want the main chat", a.cur)
	}
	mainTurns := a.turns.Peek()
	if len(mainTurns) == 0 || mainTurns[len(mainTurns)-2].text.Peek() != "main answer" && lastReplyText(a) != "main answer" {
		found := false
		for _, tn := range mainTurns {
			if tn.text.Peek() == "main answer" {
				found = true
			}
		}
		if !found {
			t.Fatalf("the main chat lost its answer: %q", mainTurns[len(mainTurns)-1].text.Peek())
		}
	}
}

// TestSideChatCleanedOnRestart checks a side chat left open when yy closes is
// not restored and its folder is removed at the next start, while the main
// chat and its transcript come back.
func TestSideChatCleanedOnRestart(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "main answer"},
		modelTurn{text: "side answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	main := a.cur
	a.sideCommand("/side", "quick")
	waitTurnDone(t, tt, a, 2)
	side := a.cur
	if side == nil || !side.side {
		t.Fatalf("side chat did not open: %+v", side)
	}
	sideDir := sessionDirOf(t, side.sid)
	if _, err := os.Stat(sideDir); err != nil {
		t.Fatalf("side folder missing before restart: %v", err)
	}
	_ = fm
	// Let go of the locks as a closed yy would, then start a fresh app on
	// the same profile.
	a.releaseSessionLocks()
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &yes}},
	}
	b := newTestApp(t, cfg)
	defer b.releaseSessionLocks()
	sawMain := false
	for _, c := range b.convs.Peek() {
		if c.side {
			t.Fatalf("a side chat was restored: %+v", c)
		}
		if c.sid == main.sid {
			sawMain = true
		}
	}
	if !sawMain {
		t.Fatal("the main chat was not restored")
	}
	if _, err := os.Stat(sideDir); err == nil {
		t.Fatalf("side folder %s survived the restart", sideDir)
	}
}

// TestSideChatRules checks the side chat's guards: it cannot be forked or
// get a worktree, it is hidden from the chat lists, and deleting its main
// chat removes it too.
func TestSideChatRules(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	main := a.cur
	a.sideCommand("/side", "")
	if a.cur == nil || !a.cur.side {
		t.Fatalf("/side alone did not open a side chat: %q", tt.Texts())
	}
	side := a.cur
	for _, c := range a.chats.Peek() {
		if c.side {
			t.Fatalf("a side chat is listed in the chats list: %+v", c)
		}
	}
	a.forkChat()
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), tr("side chat cannot be forked", "侧栏对话不能分叉")) {
		t.Fatalf("no fork refusal for the side chat: %q", tt.Texts())
	}
	a.worktreeCommand("/worktree", "feat-side")
	tt.Frame()
	if side.worktree != "" {
		t.Fatalf("a side chat got a worktree: %q", side.worktree)
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), tr("side chat is read-only", "侧栏对话是只读")) {
		t.Fatalf("no worktree refusal for the side chat: %q", tt.Texts())
	}
	// Deleting the main chat takes its side chat and folder with it.
	sideDir := sessionDirOf(t, side.sid)
	a.deleteConversation(main)
	tt.Frame()
	if a.sideFor(main) != nil {
		t.Fatal("the side chat outlived its main chat")
	}
	for _, c := range a.convs.Peek() {
		if c == side || c == main {
			t.Fatalf("deleted chat still in convs: %+v", c)
		}
	}
	if _, err := os.Stat(sideDir); err == nil {
		t.Fatalf("side folder %s survived deleting the main chat", sideDir)
	}
}
