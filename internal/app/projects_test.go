package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// projectWindow is a window with a folder for the tests to add.
func projectWindow(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// TestProjects keeps a folder as a project: the window works in it, the
// explorer shows it, and letting it go keeps the chats and the folder.
func TestProjects(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# Notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, tt := projectWindow(t)
	if !tt.HasText("Add a folder to keep chats together") {
		t.Fatalf("no empty projects hint: %q", tt.Texts())
	}

	a.addProjectFolder(dir)
	tt.Frame()
	if n := len(a.projects.Peek()); n != 1 {
		t.Fatalf("%d projects", n)
	}
	p := a.projects.Peek()[0]
	// A new project asks about trust right away, with its folder named.
	if !a.trustOpen.Peek() || !tt.HasText("Trust this folder?") || !tt.HasText(dir) {
		t.Fatalf("adding a project did not ask about trust: %q", tt.Texts())
	}
	if err := tt.Click("Trust folder"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !p.trusted || !p.trustAsked || a.trustOpen.Peek() {
		t.Fatalf("trust answer not kept: trusted=%v asked=%v open=%v", p.trusted, p.trustAsked, a.trustOpen.Peek())
	}
	if a.projID.Peek() != p.id {
		t.Fatal("the window is not in the new project")
	}
	// The explorer shows the folder, and the panel is open on it.
	if got := a.dirPath.Peek(); got != dir {
		t.Fatalf("the explorer shows %q", got)
	}
	if !a.panel.Peek() || a.panelTab.Peek() != tabFiles {
		t.Fatal("the panel does not show the explorer")
	}
	if !tt.HasText("notes.md") {
		t.Fatalf("the explorer does not list the folder: %q", tt.Texts())
	}
	// A new project starts empty: entering it does not make a chat on its
	// own, and the chat on show stays outside projects.
	if n := len(a.chatsIn(p.id)); n != 0 {
		t.Fatalf("a brand new project has %d chats, want 0", n)
	}
	if a.cur.proj != 0 {
		t.Fatal("a chat was moved into the new project unbidden")
	}

	// A new chat reuses that blank one and puts it under the project row,
	// rather than adding a second blank chat beside it.
	if err := tt.Click("New chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur.proj != p.id {
		t.Fatal("the new chat is not the project's")
	}
	if n := len(a.chatsIn(p.id)); n != 1 {
		t.Fatalf("%d chats under the project, want 1", n)
	}
	if n := len(a.chats.Peek()); n != 0 {
		t.Fatalf("%d chats in CHATS, want 0 for a project with all its chats", n)
	}
	for _, c := range a.chats.Peek() {
		if c.proj != 0 {
			t.Fatal("a chat in a project is listed in CHATS")
		}
	}

	// Back to every chat.
	if err := tt.Click("All chats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.projID.Peek() != 0 {
		t.Fatal("Every chat did not take")
	}

	// Removing the project keeps its chats and its folder.
	a.selectProject(p)
	tt.Frame()
	a.removeProject(p)
	tt.Frame()
	if len(a.projects.Peek()) != 0 || a.projID.Peek() != 0 {
		t.Fatalf("the project stayed: %d, %d", len(a.projects.Peek()), a.projID.Peek())
	}
	for _, c := range a.convs.Peek() {
		if c.proj != 0 {
			t.Fatal("a chat still points at the removed project")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.md")); err != nil {
		t.Fatalf("the folder was touched: %v", err)
	}
}

// TestExplorerFollowsTheChat moves the explorer to the folder of the chat on
// show, whichever project it is in.
func TestExplorerFollowsTheChat(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	a, tt := projectWindow(t)

	a.addProjectFolder(dirA)
	a.trustAnswer(false)
	a.newChat() // put the blank chat into the first project
	first := a.cur
	a.newTurn(true) // a chat with something in it stays where it is
	a.addProjectFolder(dirB)
	a.trustAnswer(false)
	tt.Frame()

	if len(a.projects.Peek()) != 2 {
		t.Fatalf("%d projects", len(a.projects.Peek()))
	}
	pa, pb := a.projects.Peek()[0], a.projects.Peek()[1]
	if first.proj != pa.id {
		t.Fatal("the first chat did not stay in the first project")
	}
	// Entering the second, empty project makes it current but does not drag
	// the first project's chat over; the explorer shows the new folder.
	// A New chat there would move the blank chat, but this one has content.
	if a.projID.Peek() != pb.id {
		t.Fatal("the window is not in the second project")
	}
	if got := a.dirPath.Peek(); got != dirB {
		t.Fatalf("the explorer shows %q, want %q", got, dirB)
	}

	// Switching away and back to the first project's chat brings its folder
	// back. (opening the chat already on show is a no-op.)
	outside := a.newConversation()
	a.openConversation(outside)
	a.openConversation(first)
	tt.Frame()
	if got := a.dirPath.Peek(); got != dirA {
		t.Fatalf("the explorer stayed on %q", got)
	}
	if a.projID.Peek() != pa.id {
		t.Fatal("the list is not on the project of the chat on show")
	}
}

// TestChatDirMatchesFolderFor checks the folder-only helper used by the
// explorer, the terminal and the @ menu agrees with folderFor for a chat
// without a project, a project's chat and a worktree chat.
func TestChatDirMatchesFolderFor(t *testing.T) {
	dir := t.TempDir()
	a, tt := projectWindow(t)
	tt.Frame()
	plain := a.cur
	if got, want := a.chatDir(plain), a.folderFor(plain).cwd; got != want || got == "" {
		t.Fatalf("default chat dir = %q, folderFor = %q", got, want)
	}
	a.addProjectFolder(dir)
	a.trustAnswer(false)
	p := a.projects.Peek()[0]
	projChat := &conversation{id: 9001, proj: p.id}
	if got, want := a.chatDir(projChat), a.folderFor(projChat).cwd; got != dir || got != want {
		t.Fatalf("project chat dir = %q, folderFor = %q, want %q", got, want, dir)
	}
	wt := t.TempDir()
	wtChat := &conversation{id: 9002, proj: p.id, worktree: wt}
	if got, want := a.chatDir(wtChat), a.folderFor(wtChat).cwd; got != wt || got != want {
		t.Fatalf("worktree chat dir = %q, folderFor = %q, want %q", got, want, wt)
	}
}

// TestProjectsSurvive reads the projects from the config of the run before.
func TestProjectsSurvive(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	a, tt := projectWindow(t)
	a.addProjectFolder(dir)
	a.trustAnswer(false)
	tt.Frame()

	b := newTestApp(t, loadConfig())
	if n := len(b.projects.Peek()); n != 1 {
		t.Fatalf("%d projects in the config", n)
	}
	if got := b.projects.Peek()[0].path; got != dir {
		t.Fatalf("the config kept %q", got)
	}
}

// TestRenameProject names a project from the dialog.
func TestRenameProject(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	a.addProjectFolder(t.TempDir())
	a.trustAnswer(false)
	tt.Frame()
	p := a.projects.Peek()[0]

	a.renameProject(p)
	tt.Frame()
	if !tt.HasText("Rename the project") {
		t.Fatalf("no dialog: %q", tt.Texts())
	}
	a.renameText.Set("Client work")
	a.saveRename()
	tt.Frame()
	if got := p.title(); got != "Client work" {
		t.Fatalf("named %q", got)
	}
	if !tt.HasText("Client work") {
		t.Fatalf("the row did not change: %q", tt.Texts())
	}
	if b := newTestApp(t, loadConfig()); b.projects.Peek()[0].title() != "Client work" {
		t.Fatal("the new name did not reach the config")
	}
}
