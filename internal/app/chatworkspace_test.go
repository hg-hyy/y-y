package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
	"yy/internal/remote"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// plainChatConfig is a config for a chat outside any project with the fake
// model behind baseURL.
func plainChatConfig(baseURL string) config {
	return config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"}
}

// TestChatWorkspaceNaming checks the folder name of a chat: the day, a slug
// of the title and a short id from the session id, with Windows device names
// and overlong titles made safe.
func TestChatWorkspaceNaming(t *testing.T) {
	cases := []struct{ title, want string }{
		{"Fix Login Bug", "fix-login-bug"},
		{"修复登录问题", "修复登录问题"},
		{"what's up?  (v2)", "what-s-up-v2"},
		{"", "chat"},
		{"!!!", "chat"},
		{"CON", "chat-con"},
		{"com1", "chat-com1"},
		{"LPT9", "chat-lpt9"},
		{"console", "console"},
		{strings.Repeat("a", 40), strings.Repeat("a", 32)},
		{strings.Repeat("a", 31) + "-b", strings.Repeat("a", 31)},
	}
	for _, tc := range cases {
		if got := workspaceSlug(tc.title); got != tc.want {
			t.Errorf("workspaceSlug(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
	hex6 := regexp.MustCompile(`^[0-9a-f]{6}$`)
	a, b := workspaceShortID("sid-one"), workspaceShortID("sid-two")
	if !hex6.MatchString(a) {
		t.Errorf("workspaceShortID = %q, want six hex characters", a)
	}
	if a != workspaceShortID("sid-one") {
		t.Error("workspaceShortID is not stable for one session id")
	}
	if a == b {
		t.Errorf("two session ids share the short id %q", a)
	}
	at := time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)
	if got, want := chatWorkspaceName("Fix Login Bug", "sid-one", at), "2026-12-25-fix-login-bug-"+a; got != want {
		t.Errorf("chatWorkspaceName = %q, want %q", got, want)
	}
	if got := chatWorkspaceName("hi", "sid-one", time.Time{}); strings.HasPrefix(got, "0001-") || !strings.HasSuffix(got, "-"+a) {
		t.Errorf("chatWorkspaceName with zero time = %q, want today's date and the short id", got)
	}
}

// TestPerChatWorkspaceConfigDefault checks the setting is on unless the
// config turns it off.
func TestPerChatWorkspaceConfigDefault(t *testing.T) {
	if !(config{}).perChatWorkspaceOn() {
		t.Error("perChatWorkspaceOn is off by default, want on")
	}
	if !(config{PerChatWorkspace: boolPtr(true)}).perChatWorkspaceOn() {
		t.Error("perChatWorkspaceOn is off when set to true")
	}
	if (config{PerChatWorkspace: boolPtr(false)}).perChatWorkspaceOn() {
		t.Error("perChatWorkspaceOn is on when set to false")
	}
}

// TestFirstSendCreatesPerChatWorkspace checks a chat outside any project
// gets its own folder under .yy/chatspace on its first send, named after
// the day, the title and the short id, and works in it: the meta and the
// first message's environment name it, and a second chat with the same
// title gets another folder.
func TestFirstSendCreatesPerChatWorkspace(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "first"}, modelTurn{text: "second"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "make a page")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	root, err := workspacesRoot()
	if err != nil {
		t.Fatal(err)
	}
	if c.wsDir == "" {
		t.Fatalf("a new chat outside a project has no folder of its own (workDir %q)", a.workDir(c))
	}
	if !sameDir(filepath.Dir(c.wsDir), root) {
		t.Errorf("chat folder %q is not a direct child of %q", c.wsDir, root)
	}
	base := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-make-a-page-` + workspaceShortID(c.sid) + `$`)
	if !base.MatchString(filepath.Base(c.wsDir)) {
		t.Errorf("chat folder name %q, want <day>-make-a-page-%s", filepath.Base(c.wsDir), workspaceShortID(c.sid))
	}
	if st, err := os.Stat(c.wsDir); err != nil || !st.IsDir() {
		t.Errorf("chat folder %q was not made: %v", c.wsDir, err)
	}
	if got := a.workDir(c); got != c.wsDir {
		t.Errorf("workDir = %q, want the chat folder %q", got, c.wsDir)
	}
	if got := readMeta(t, c.store).Cwd; got != c.wsDir {
		t.Errorf("meta.json cwd = %q, want the chat folder %q", got, c.wsDir)
	}
	first := userTextsOf(fm.bodyAt(0))[0]
	if !strings.Contains(first, "cwd: "+c.wsDir+"\n") {
		t.Errorf("first message does not name the chat folder %q:\n%s", c.wsDir, first)
	}

	// Another chat with the same title gets its own folder.
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "make a page")
	waitTurnDone(t, tt, a, 2)
	second := a.cur
	if second.wsDir == "" || sameDir(second.wsDir, c.wsDir) {
		t.Fatalf("second chat works in %q, want a folder of its own (first %q)", second.wsDir, c.wsDir)
	}
	if !sameDir(filepath.Dir(second.wsDir), root) {
		t.Errorf("second chat folder %q is not under %q", second.wsDir, root)
	}
}

// TestPerChatWorkspaceSurvivesRestart checks the chat's folder comes back
// from meta.json after a restart, and that a legacy meta pointing at the
// shared root leaves the chat there.
func TestPerChatWorkspaceSurvivesRestart(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "answer"})
	cfg := plainChatConfig(baseURL)
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "keep this folder")
	waitTurnDone(t, tt, a, 2)
	sid, wsDir := a.cur.sid, a.cur.wsDir
	if wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	tt.Close()

	b := newTestApp(t, cfg)
	var restored *conversation
	for _, c := range b.convs.Peek() {
		if c.sid == sid {
			restored = c
		}
	}
	if restored == nil {
		t.Fatal("the chat did not come back after a restart")
	}
	if restored.wsDir != wsDir {
		t.Errorf("restored chat works in %q, want %q", restored.wsDir, wsDir)
	}
	if got := b.workDir(restored); got != wsDir {
		t.Errorf("restored workDir = %q, want %q", got, wsDir)
	}

	// A legacy chat whose meta still says the shared root stays there.
	shared := defaultWorkspace()
	m := readMeta(t, restored.store)
	m.Cwd = shared
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(sessionDirOf(t, sid), "meta.json"), string(raw)+"\n")
	d := newTestApp(t, cfg)
	for _, c := range d.convs.Peek() {
		if c.sid == sid {
			if c.wsDir != "" {
				t.Errorf("legacy chat got the folder %q", c.wsDir)
			}
			if got := d.workDir(c); !sameDir(got, shared) {
				t.Errorf("legacy chat works in %q, want the shared root %q", got, shared)
			}
			return
		}
	}
	t.Fatal("the chat is gone after the second restart")
}

// TestRestoredWorkspaceDirValidation checks only a chat's own folder under
// workspaces/ is restored from meta.json: the shared root, the workspaces
// root itself, a nested folder, a project folder and another chat's folder
// are refused.
func TestRestoredWorkspaceDirValidation(t *testing.T) {
	isolateProfile(t)
	root, err := workspacesRoot()
	if err != nil {
		t.Fatal(err)
	}
	sid := "1700000000000000000-7"
	short := workspaceShortID(sid)
	own := filepath.Join(root, "2026-12-25-hello-"+short)
	otherID := workspaceShortID("another-chat")
	if otherID == short {
		otherID = workspaceShortID("another-chat-2")
	}
	cases := []struct {
		name, cwd, want string
	}{
		{"own folder", own, own},
		{"shared root", defaultWorkspace(), ""},
		{"workspaces root", root, ""},
		{"another chat", filepath.Join(root, "2026-12-25-hello-"+otherID), ""},
		{"nested", filepath.Join(root, "sub", "2026-12-25-hello-"+short), ""},
		{"project folder", t.TempDir(), ""},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		if got := restoredWorkspaceDir(sid, tc.cwd); got != tc.want {
			t.Errorf("%s: restoredWorkspaceDir(%q) = %q, want %q", tc.name, tc.cwd, got, tc.want)
		}
	}
}

// TestOldChatStaysInSharedWorkspace checks a chat that already has a
// transcript but no folder of its own keeps working in the shared root when
// a new message is sent.
func TestOldChatStaysInSharedWorkspace(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "one"}, modelTurn{text: "two"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir == "" {
		t.Fatal("precondition: a new chat gets its own folder")
	}
	// Make it look like a chat from before per-chat folders: its transcript
	// exists and its meta names the shared root.
	shared := defaultWorkspace()
	c.wsDir = ""
	m := readMeta(t, c.store)
	m.Cwd = shared
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(sessionDirOf(t, c.sid), "meta.json"), string(raw)+"\n")

	sendPrompt(t, tt, "follow up")
	waitTurnDone(t, tt, a, 4)
	if c.wsDir != "" {
		t.Errorf("old chat got its own folder %q", c.wsDir)
	}
	if got := a.workDir(c); !sameDir(got, shared) {
		t.Errorf("old chat works in %q, want the shared root %q", got, shared)
	}
	if got := readMeta(t, c.store).Cwd; !sameDir(got, shared) {
		t.Errorf("old chat meta cwd = %q, want the shared root %q", got, shared)
	}
}

// TestProjectAndWorktreeChatsKeepTheirFolder checks a chat in a project or a
// worktree never gets a folder of its own, and a config with the setting off
// leaves a plain chat in the shared root.
func TestProjectAndWorktreeChatsKeepTheirFolder(t *testing.T) {
	t.Run("project chat", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
		sendAndWait(t, tt, a, "hello")
		c := a.cur
		if c.wsDir != "" {
			t.Errorf("project chat got a folder of its own %q", c.wsDir)
		}
		if got := a.workDir(c); !sameDir(got, dir) {
			t.Errorf("project chat works in %q, want the project %q", got, dir)
		}
		assertNoWorkspaces(t)
	})

	t.Run("worktree chat", func(t *testing.T) {
		isolateProfile(t)
		wt := t.TempDir()
		_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
		a := newTestApp(t, plainChatConfig(baseURL))
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		a.cur.worktree = wt
		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		c := a.cur
		if c.wsDir != "" {
			t.Errorf("worktree chat got a folder of its own %q", c.wsDir)
		}
		if got := a.workDir(c); !sameDir(got, wt) {
			t.Errorf("worktree chat works in %q, want the worktree %q", got, wt)
		}
		assertNoWorkspaces(t)
	})

	t.Run("setting off", func(t *testing.T) {
		isolateProfile(t)
		_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
		cfg := plainChatConfig(baseURL)
		cfg.PerChatWorkspace = boolPtr(false)
		a := newTestApp(t, cfg)
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		c := a.cur
		shared := defaultWorkspace()
		if c.wsDir != "" {
			t.Errorf("chat with the setting off got a folder of its own %q", c.wsDir)
		}
		if got := a.workDir(c); !sameDir(got, shared) {
			t.Errorf("chat with the setting off works in %q, want the shared root %q", got, shared)
		}
		if got := readMeta(t, c.store).Cwd; !sameDir(got, shared) {
			t.Errorf("chat with the setting off wrote meta cwd %q, want %q", got, shared)
		}
		assertNoWorkspaces(t)
	})
}

// assertNoWorkspaces fails when any per-chat folder was made.
func assertNoWorkspaces(t *testing.T) {
	t.Helper()
	root, err := workspacesRoot()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatalf("read %s: %v", root, err)
	}
	if len(entries) != 0 {
		t.Fatalf("per-chat folders were made: %v", entries)
	}
}

// TestSideChatInheritsParentWorkspace checks a side chat reads the folder of
// its main chat, and a side chat of a legacy chat stays in the shared root.
func TestSideChatInheritsParentWorkspace(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "main answer"}, modelTurn{text: "side answer"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "fix the bug")
	waitTurnDone(t, tt, a, 2)
	main := a.cur
	if main.wsDir == "" {
		t.Fatal("precondition: the main chat has no folder of its own")
	}
	a.sideCommand("/side", "why did it fail?")
	side := a.sideFor(main)
	if side == nil || !side.side {
		t.Fatal("the side chat did not open")
	}
	if a.cur != main {
		t.Fatal("the side chat took the main chat's place in the middle")
	}
	if side.wsDir != main.wsDir {
		t.Errorf("side chat works in %q, want the main chat's folder %q", side.wsDir, main.wsDir)
	}
	if got := a.workDir(side); got != main.wsDir {
		t.Errorf("side chat workDir = %q, want %q", got, main.wsDir)
	}
	waitSideDone(t, tt, a, 2)
	a.sideCommand("/side", "off")
	tt.Frame()
	if _, err := os.Stat(main.wsDir); err != nil {
		t.Errorf("closing the side chat removed the main chat's folder: %v", err)
	}

	// A side chat opened beside a legacy chat stays in the shared root.
	legacy := a.newConversationIn(0)
	legacySide := a.openSideChat(legacy)
	if legacySide == nil {
		t.Fatal("the side chat of a legacy chat did not open")
	}
	if legacySide.wsDir != "" {
		t.Errorf("side chat of a legacy chat got the folder %q", legacySide.wsDir)
	}
	if got := a.workDir(legacySide); !sameDir(got, defaultWorkspace()) {
		t.Errorf("side chat of a legacy chat works in %q, want the shared root", got)
	}
	a.removeSide(legacySide)
}

// TestRemoteChatStaysInSharedWorkspace checks a chat the phone starts stays
// in the shared workspace root, and a desktop message in it does not move it
// into a folder of its own.
func TestRemoteChatStaysInSharedWorkspace(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "phone answer"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	c := a.newConversationIn(0)
	io := newFakeTurnIO()
	queued, err := a.beginRemoteSend(c, "from the phone", io)
	if err != nil || queued {
		t.Fatalf("beginRemoteSend = queued %t, err %v; want a started turn", queued, err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) && !io.has(remote.EventTurnDone) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !io.has(remote.EventTurnDone) {
		t.Fatalf("the remote turn did not finish; events=%+v", io.events)
	}
	shared := defaultWorkspace()
	if !c.remote {
		t.Error("the remote chat is not marked remote")
	}
	if c.wsDir != "" {
		t.Errorf("remote chat got a folder of its own %q", c.wsDir)
	}
	if got := a.conversationRoot(c); !sameDir(got, shared) {
		t.Errorf("remote chat root = %q, want the shared root %q", got, shared)
	}
	if got := a.workDir(c); !sameDir(got, shared) {
		t.Errorf("remote chat works in %q, want the shared root %q", got, shared)
	}
	a.ensureChatWorkspace(c)
	if c.wsDir != "" {
		t.Errorf("a desktop message moved the remote chat into %q", c.wsDir)
	}
	assertNoWorkspaces(t)
}

// TestWorkspaceScopeSharesMemoryAcrossChats checks chats in their own
// folders share the shared workspace's memory scope: a note written for that
// scope shows up in the first message of every plain chat.
func TestWorkspaceScopeSharesMemoryAcrossChats(t *testing.T) {
	isolateProfile(t)
	scope := workspaceScope()
	if scope == "" {
		t.Fatal("workspaceScope is empty")
	}
	if want := memoryProjectFor(defaultWorkspace(), tools.GitRoot(defaultWorkspace())); scope != want {
		t.Fatalf("workspaceScope = %q, want the shared workspace's project %q", scope, want)
	}
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, scope, "ws-note", "Workspace note", "Shared by every plain chat.")
	fm, baseURL := newFakeModel(t, modelTurn{text: "one"}, modelTurn{text: "two"})
	cfg := plainChatConfig(baseURL)
	withMemory(&cfg)
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "tell me about ws-note")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	f := a.folderFor(c)
	if f.cwd != c.wsDir {
		t.Errorf("folderFor cwd = %q, want the chat folder %q", f.cwd, c.wsDir)
	}
	if f.project != scope {
		t.Errorf("folderFor project = %q, want the shared workspace scope %q", f.project, scope)
	}
	first := userTextsOf(fm.bodyAt(0))[0]
	for _, want := range []string{"<memory>", "ws-note", store.ProjectDir(scope)} {
		if !strings.Contains(first, want) {
			t.Errorf("first chat lacks %q in its memory block:\n%s", want, first)
		}
	}

	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "ws-note again")
	waitTurnDone(t, tt, a, 2)
	if a.cur.wsDir == "" || sameDir(a.cur.wsDir, c.wsDir) {
		t.Fatalf("second chat works in %q, want another folder (first %q)", a.cur.wsDir, c.wsDir)
	}
	second := userTextsOf(fm.bodyAt(1))[0]
	if !strings.Contains(second, "ws-note") || !strings.Contains(second, store.ProjectDir(scope)) {
		t.Errorf("second chat does not share the workspace memory:\n%s", second)
	}
}

// TestReleaseChatWorkspace checks an empty folder of a chat is removed and a
// folder with files is kept and reported; folders outside workspaces/ are
// never touched.
func TestReleaseChatWorkspace(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark"})
	root, err := workspacesRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	empty := filepath.Join(root, "2026-12-25-empty-"+workspaceShortID("empty-sid"))
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if kept := a.releaseChatWorkspace(&conversation{sid: "empty-sid", wsDir: empty}); kept != "" {
		t.Errorf("empty folder reported as kept: %q", kept)
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Errorf("empty folder %q was not removed: %v", empty, err)
	}

	keptDir := filepath.Join(root, "2026-12-25-work-"+workspaceShortID("work-sid"))
	if err := os.MkdirAll(keptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(keptDir, "notes.md")
	if err := os.WriteFile(note, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := a.releaseChatWorkspace(&conversation{sid: "work-sid", wsDir: keptDir}); !sameDir(got, keptDir) {
		t.Errorf("folder with files: releaseChatWorkspace = %q, want %q", got, keptDir)
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("folder with files lost its file: %v", err)
	}

	outside := t.TempDir()
	if got := a.releaseChatWorkspace(&conversation{sid: "x", wsDir: outside}); got != "" {
		t.Errorf("folder outside workspaces reported as kept: %q", got)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("folder outside workspaces was touched: %v", err)
	}
	if got := a.releaseChatWorkspace(nil); got != "" {
		t.Errorf("nil chat reported as kept: %q", got)
	}
	if got := a.releaseChatWorkspace(&conversation{}); got != "" {
		t.Errorf("chat without a folder reported as kept: %q", got)
	}
}

// TestDeleteChatKeepsItsWorkingFolder checks deleting a chat never deletes
// the files it wrote: a folder with files stays, an empty one is removed.
func TestDeleteChatKeepsItsWorkingFolder(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "answer"}, modelTurn{text: "answer"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "write a note")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	note := filepath.Join(c.wsDir, "note.txt")
	if err := os.WriteFile(note, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.deleteConversation(c)
	tt.Frame()
	if _, err := os.Stat(note); err != nil {
		t.Errorf("deleting the chat removed its file: %v", err)
	}
	if _, err := os.Stat(c.wsDir); err != nil {
		t.Errorf("deleting the chat removed its folder with files: %v", err)
	}

	// A chat whose folder stayed empty leaves no folder behind.
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "write nothing")
	waitTurnDone(t, tt, a, 2)
	emptyChat := a.cur
	if emptyChat.wsDir == "" {
		t.Fatal("precondition: the second chat has no folder of its own")
	}
	emptyDir := emptyChat.wsDir
	if entries, err := os.ReadDir(emptyDir); err != nil || len(entries) != 0 {
		t.Fatalf("precondition: new chat folder %q is not empty: %v (%v)", emptyDir, entries, err)
	}
	a.deleteConversation(emptyChat)
	tt.Frame()
	if _, err := os.Stat(emptyDir); !os.IsNotExist(err) {
		t.Errorf("empty chat folder %q survived the delete: %v", emptyDir, err)
	}
}

// TestHandoverWritesChatFolderAndSharedCopy checks /handover writes
// handover.md into the chat's own folder and leaves the same copy in the
// shared workspace root for the next new chat.
func TestHandoverWritesChatFolderAndSharedCopy(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: handoverAnswer},
	)
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "work on the task")
	waitTurnDone(t, tt, a, 2)
	wsDir := a.cur.wsDir
	if wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	sendTurn(t, tt, a, "/handover")
	own := filepath.Join(wsDir, handoverName)
	waitHandoverNotice(t, tt, a, own)
	raw, err := os.ReadFile(own)
	if err != nil {
		t.Fatalf("/handover did not write handover.md in the chat folder: %v (notice %q)", err, lastReplyText(a))
	}
	if !strings.Contains(string(raw), "Ship the /handover command.") {
		t.Errorf("handover.md lacks the answer:\n%s", raw)
	}
	shared := filepath.Join(defaultWorkspace(), handoverName)
	sharedRaw, err := os.ReadFile(shared)
	if err != nil {
		t.Fatalf("/handover left no copy in the shared root %q: %v", shared, err)
	}
	if string(sharedRaw) != string(raw) {
		t.Error("the shared root copy differs from the chat's handover.md")
	}
	if notice := lastReplyText(a); !strings.Contains(notice, own) {
		t.Errorf("/handover notice = %q, want the written path %q", notice, own)
	}
}

// TestLegacyWorkspacesMigrated checks the per-chat folders in the old
// .yy/workspaces folder are moved to .yy/chatspace at startup, the session
// whose meta.json named the old folder is repointed there with a fresh
// signature, the old folder is removed once it is empty, and a folder that
// already exists in chatspace is not overwritten.
func TestLegacyWorkspacesMigrated(t *testing.T) {
	isolateProfile(t)
	roots := chatspaceRoots()
	if len(roots) != 2 {
		t.Fatalf("chatspaceRoots() = %v, want the chatspace and workspaces roots", roots)
	}
	newRoot, oldRoot := roots[0], roots[1]
	if filepath.Base(newRoot) != "chatspace" || filepath.Base(oldRoot) != "workspaces" {
		t.Fatalf("roots = %v, want .../chatspace and .../workspaces", roots)
	}

	_, baseURL := newFakeModel(t, modelTurn{text: "answer"})
	cfg := plainChatConfig(baseURL)
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "keep this folder")
	waitTurnDone(t, tt, a, 2)
	sid, wsDir := a.cur.sid, a.cur.wsDir
	if wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	if err := os.WriteFile(filepath.Join(wsDir, "note.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt.Close()

	// Put the chat's folder back under the old workspaces root and point its
	// signed meta.json there, as it was before the rename.
	oldDir := filepath.Join(oldRoot, filepath.Base(wsDir))
	if err := os.MkdirAll(oldRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(wsDir, oldDir); err != nil {
		t.Fatal(err)
	}
	dir := sessionDirOf(t, sid)
	m, err := session.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.Cwd = oldDir
	if err := transcript.WriteMeta(dir, m); err != nil {
		t.Fatal(err)
	}

	b := newTestApp(t, cfg)
	newDir := filepath.Join(newRoot, filepath.Base(wsDir))
	if data, err := os.ReadFile(filepath.Join(newDir, "note.txt")); err != nil || string(data) != "keep me\n" {
		t.Errorf("the chat's file was not moved to %s: %q (%v)", newDir, data, err)
	}
	if _, err := os.Stat(oldRoot); !os.IsNotExist(err) {
		t.Errorf("the empty legacy folder %s was not removed: %v", oldRoot, err)
	}
	got, err := session.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cwd != newDir {
		t.Errorf("meta.json cwd = %q, want the moved folder %q", got.Cwd, newDir)
	}
	var restored *conversation
	for _, c := range b.convs.Peek() {
		if c.sid == sid {
			restored = c
		}
	}
	if restored == nil {
		t.Fatal("the chat did not come back after the migration")
	}
	if restored.wsDir != newDir {
		t.Errorf("restored chat works in %q, want the moved folder %q", restored.wsDir, newDir)
	}

	// A folder that already exists in chatspace is never overwritten: the
	// legacy folder stays, and a chat still working in it restores there.
	isolateProfile(t)
	roots = chatspaceRoots()
	newRoot, oldRoot = roots[0], roots[1]
	name := "2026-12-25-hello-" + workspaceShortID("sid-x")
	writeTestFile(t, filepath.Join(oldRoot, name, "old.txt"), "old\n")
	writeTestFile(t, filepath.Join(newRoot, name, "new.txt"), "new\n")
	migrateLegacyWorkspaces("")
	if data, err := os.ReadFile(filepath.Join(newRoot, name, "new.txt")); err != nil || string(data) != "new\n" {
		t.Errorf("the existing chatspace folder changed: %q (%v)", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(oldRoot, name, "old.txt")); err != nil || string(data) != "old\n" {
		t.Errorf("the legacy folder was removed: %q (%v)", data, err)
	}
	if got := restoredWorkspaceDir("sid-x", filepath.Join(oldRoot, name)); got != filepath.Join(oldRoot, name) {
		t.Errorf("a chat still in the legacy folder restores as %q, want %q", got, filepath.Join(oldRoot, name))
	}
}

// TestLegacyWorkspacesMigratedCopyFallback checks that when the rename fast
// path fails, the legacy folder is copied to chatspace, checked, and removed,
// and the session meta.json cwd is repointed and re-signed.
func TestLegacyWorkspacesMigratedCopyFallback(t *testing.T) {
	isolateProfile(t)
	roots := chatspaceRoots()
	newRoot, oldRoot := roots[0], roots[1]
	name := "2026-12-25-fallback-" + workspaceShortID("sid-f")
	oldDir := filepath.Join(oldRoot, name)
	writeTestFile(t, filepath.Join(oldDir, "note.txt"), "copy me\n")
	writeTestFile(t, filepath.Join(oldDir, "sub", "deep.txt"), "nested\n")
	sessionsRoot, err := transcript.RootDir()
	if err != nil {
		t.Fatal(err)
	}
	sid := "chat-fallback"
	dir := filepath.Join(sessionsRoot, sid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "fallback", Cwd: oldDir}); err != nil {
		t.Fatal(err)
	}
	oldRename := renameDir
	renameDir = func(src, dst string) error { return errors.New("injected rename failure") }
	defer func() { renameDir = oldRename }()
	migrateLegacyWorkspaces(sessionsRoot)
	renameDir = oldRename
	newDir := filepath.Join(newRoot, name)
	for rel, want := range map[string]string{"note.txt": "copy me\n", filepath.Join("sub", "deep.txt"): "nested\n"} {
		if data, err := os.ReadFile(filepath.Join(newDir, rel)); err != nil || string(data) != want {
			t.Errorf("%s after fallback copy = %q (%v), want %q", rel, data, err, want)
		}
	}
	if _, err := os.Stat(oldRoot); !os.IsNotExist(err) {
		t.Errorf("legacy folder not removed after fallback copy: %v", err)
	}
	m, err := session.Read(dir)
	if err != nil {
		t.Fatalf("session meta after fallback: %v", err)
	}
	if m.Cwd != newDir {
		t.Errorf("meta.json cwd = %q, want %q", m.Cwd, newDir)
	}
}

// TestMoveDirRollsBackWhenSourceCannotBeRemoved checks that a fallback copy
// whose source cannot be deleted (a file held open on Windows) leaves no
// half-made copy behind and keeps the source as it was.
func TestMoveDirRollsBackWhenSourceCannotBeRemoved(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("open file handles block deletion on Windows only")
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	writeTestFile(t, filepath.Join(src, "a.txt"), "held\n")
	h, err := os.Open(filepath.Join(src, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	oldRename := renameDir
	renameDir = func(src, dst string) error { return errors.New("injected rename failure") }
	err = moveDir(src, dst)
	renameDir = oldRename
	if err == nil {
		t.Fatal("moveDir succeeded while a source file was held open")
	}
	if _, statErr := os.Stat(dst); !os.IsNotExist(statErr) {
		t.Fatalf("failed moveDir left a copy behind: %v", statErr)
	}
	if data, rerr := os.ReadFile(filepath.Join(src, "a.txt")); rerr != nil || string(data) != "held\n" {
		t.Fatalf("source changed after failed move: %q (%v)", data, rerr)
	}
}
