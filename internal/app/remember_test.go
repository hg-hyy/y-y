package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// TestRememberCommand checks /remember saves a note without asking the model
// in the chat's scope, takes an explicit scope as its last word, refuses a
// secret, and is offered by the / menu.
func TestRememberCommand(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)

	a.draft.Set("/rem")
	tt.Frame()
	offered := false
	for _, it := range a.slashMatches() {
		if it.Name == "/remember" {
			offered = true
		}
	}
	if !offered {
		t.Fatal("the slash menu does not offer /remember")
	}
	a.draft.Set("")
	tt.Frame()

	sendTurn(t, tt, a, "/remember 构建命令是 go build ./...")
	if reply := lastReplyText(a); !strings.Contains(reply, "Remembered") || !strings.Contains(reply, "project") {
		t.Fatalf("/remember did not report the project note: %q", reply)
	}
	store := testMemoryStore(t)
	entries, err := store.List(memory.Project, dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("project notes = %+v, %v; want one note", entries, err)
	}
	if e := entries[0]; e.Type != "project" || !strings.Contains(e.Content, "go build ./...") || !strings.Contains(e.Description, "构建命令") {
		t.Fatalf("saved note = %+v, want the remembered text as a project note", e)
	}

	sendTurn(t, tt, a, "/remember answer briefly global")
	if reply := lastReplyText(a); !strings.Contains(reply, "Remembered") || !strings.Contains(reply, "global") {
		t.Fatalf("/remember global did not report the global note: %q", reply)
	}
	if g, _ := store.List(memory.Global, ""); len(g) != 1 || g[0].Type != "user" || g[0].Content != "answer briefly" {
		t.Fatalf("global notes = %+v, want one user note", g)
	}

	sendTurn(t, tt, a, "/remember")
	if reply := lastReplyText(a); !strings.Contains(reply, "Usage: /remember") {
		t.Fatalf("/remember without text did not print the usage: %q", reply)
	}

	// A secret is refused and nothing is written.
	sendTurn(t, tt, a, "/remember my api_key: abc12345")
	if reply := lastReplyText(a); !strings.Contains(reply, "Not saved") {
		t.Fatalf("/remember accepted a secret: %q", reply)
	}
	sendTurn(t, tt, a, "/remember key sk-abcdefgh12345678")
	if reply := lastReplyText(a); !strings.Contains(reply, "Not saved") {
		t.Fatalf("/remember accepted a token: %q", reply)
	}
	if g, _ := store.List(memory.Global, ""); len(g) != 1 {
		t.Fatalf("a refused /remember changed global notes: %+v", g)
	}
	if p, _ := store.List(memory.Project, dir); len(p) != 1 {
		t.Fatalf("a refused /remember changed project notes: %+v", p)
	}

	// An untrusted folder refuses the note, as the memory tools do.
	untrusted, ttU := appInProject(t, t.TempDir(), baseURL, boolPtr(false), withMemory)
	_ = a
	sendTurn(t, ttU, untrusted, "/remember should not be saved")
	if reply := lastReplyText(untrusted); !strings.Contains(reply, "not trusted") {
		t.Fatalf("/remember in an untrusted folder did not refuse: %q", reply)
	}
	if g, _ := store.List(memory.Global, ""); len(g) != 1 {
		t.Fatalf("an untrusted /remember wrote to global: %+v", g)
	}
}

// TestRememberReplyMenu checks the reply menu offers Remember this reply and
// saves the reply's text in the chat's scope.
func TestRememberReplyMenu(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "The build uses go build ./..."})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	sendAndWait(t, tt, a, "how do I build")
	tt.Frame()

	if err := tt.RightClick("yy"); err != nil {
		t.Fatalf("right-click the reply: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Remember this reply"); err != nil {
		t.Fatalf("choose Remember this reply: %v", err)
	}
	tt.Frame()
	store := testMemoryStore(t)
	entries, err := store.List(memory.Project, dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("project notes = %+v, %v; want the remembered reply", entries, err)
	}
	if !strings.Contains(entries[0].Content, "The build uses go build ./...") {
		t.Fatalf("saved note = %+v, want the reply's text", entries[0])
	}
}

// TestDefaultWorkspaceSharesMemoryAcrossChats checks a chat in the default
// workspace has a project scope keyed by that workspace, so a note saved in
// one chat shows in the next chat's <memory> block instead of piling every
// note into global or having no project scope at all.
func TestDefaultWorkspaceSharesMemoryAcrossChats(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "hello back"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Tools: toolConfig{Memory: boolPtr(true)}})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendTurn(t, tt, a, "/remember 默认工作区也要记住：回答用中文")
	if reply := lastReplyText(a); !strings.Contains(reply, "Remembered") {
		t.Fatalf("/remember in the default workspace failed: %q", reply)
	}
	f := a.folderFor(a.cur)
	if f.project == "" {
		t.Fatal("a chat in the default workspace has no memory scope")
	}
	store := testMemoryStore(t)
	entries, err := store.List(memory.Project, f.project)
	if err != nil || len(entries) != 1 || !strings.Contains(entries[0].Content, "回答用中文") {
		t.Fatalf("workspace notes = %+v, %v; want the remembered text", entries, err)
	}
	if g, _ := store.List(memory.Global, ""); len(g) != 0 {
		t.Fatalf("a default-workspace /remember wrote to global: %+v", g)
	}

	a.newChat()
	tt.Frame()
	// The message names what the note is about: the <memory> block lists only
	// the notes that match the opening message (zero-injection gate).
	sendTurn(t, tt, a, "hello, 回答用中文")
	users := strings.Join(userTextsOf(fm.bodyAt(0)), "\n")
	if !strings.Contains(users, "<memory>") || !strings.Contains(users, "回答用中文") {
		t.Fatalf("the next chat in the default workspace lacks the note:\n%s", users)
	}
	if !strings.Contains(users, store.ProjectDir(f.project)) {
		t.Fatalf("the next chat does not point at the workspace memory folder:\n%s", users)
	}
}

// TestMemorySystemPromptRule checks the standing memory rule is in the
// system prompt when the memory tools are writable, and absent in plan mode
// (read-only tools) and with memory off.
func TestMemorySystemPromptRule(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "ok"},
		modelTurn{text: "plan answer"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	sendAndWait(t, tt, a, "hello")
	sys := systemTextOf(fm.bodyAt(0))
	for _, want := range []string{"Long-term memory: when a task changes files", "worklog_write", "Never store secrets"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt lacks the memory rule %q:\n%s", want, sys)
		}
	}
	sendTurn(t, tt, a, "/plan on")
	sendTurn(t, tt, a, "plan this")
	if sys := systemTextOf(fm.bodyAt(1)); strings.Contains(sys, "Long-term memory: when a task changes files") {
		t.Errorf("plan mode (read-only tools) got the memory write rule:\n%s", sys)
	}

	isolateProfile(t)
	fmOff, baseURLOff := newFakeModel(t, modelTurn{text: "ok"})
	off, ttOff := appInProject(t, t.TempDir(), baseURLOff, boolPtr(true), nil)
	sendAndWait(t, ttOff, off, "hello")
	if sys := systemTextOf(fmOff.bodyAt(0)); strings.Contains(sys, "Long-term memory: when a task changes files") {
		t.Errorf("memory off got the memory rule:\n%s", sys)
	}
}

// TestSettingsMemoryListsAndForgetsNotes checks the settings memory card
// lists the notes of both scopes and Forget deletes one and redraws the list.
func TestSettingsMemoryListsAndForgetsNotes(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	if _, err := store.Write(memory.Global, "", memory.Entry{Name: "reply-style", Type: "user", Description: "How the person likes answers", Content: "Be brief."}); err != nil {
		t.Fatal(err)
	}
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	_, baseURL := newFakeModel(t)
	_, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Long-term memory", "Global", "This project", "1 note",
		"[user] reply-style", "How the person likes answers", "[project] build-notes", "How to build"} {
		if !tt.HasText(want) {
			t.Fatalf("the memory card lacks %q: %q", want, tt.Texts())
		}
	}
	clickInSettings(t, tt, "Forget")
	if g, _ := store.List(memory.Global, ""); len(g) != 0 {
		t.Fatalf("Forget left the global note: %+v", g)
	}
	if p, _ := store.List(memory.Project, dir); len(p) != 1 {
		t.Fatalf("Forget removed the project note too: %+v", p)
	}
	if !tt.HasText("0 notes") || tt.HasText("How the person likes answers") {
		t.Fatalf("the memory card did not redraw after Forget: %q", tt.Texts())
	}
}
