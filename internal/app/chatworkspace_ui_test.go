package app

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestChatMenuOpensAndCopiesWorkingFolder checks a chat's menu opens the
// folder the chat works in and copies its path, with a toast naming it.
func TestChatMenuOpensAndCopiesWorkingFolder(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "write a file")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	var opened []string
	a.openFolder = func(dir string) error {
		opened = append(opened, dir)
		return nil
	}

	openMenu := func() {
		t.Helper()
		if err := tt.Hover("Open chat"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Chat options"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	openMenu()
	for _, item := range []string{"Open working folder", "Copy folder path", "Rename…", "Pin to top", "Delete"} {
		if _, ok := tt.Find(item); !ok {
			t.Fatalf("no %q in the chat menu: %q", item, tt.Texts())
		}
	}
	if err := tt.Click("Open working folder"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(opened) != 1 || !sameDir(opened[0], c.wsDir) {
		t.Fatalf("opened folders = %v, want the chat folder %q", opened, c.wsDir)
	}

	openMenu()
	if err := tt.Click("Copy folder path"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !sameDir(got, c.wsDir) {
		t.Fatalf("clipboard = %q, want the chat folder %q", got, c.wsDir)
	}
	if !tt.HasText(tr("Copied the folder path: ", "已复制目录路径：") + c.wsDir) {
		t.Fatalf("no copy toast: %q", tt.Texts())
	}
}

// TestHeaderShowsWorkingFolder checks the header names the folder the chat
// works in and a click on it opens that folder.
func TestHeaderShowsWorkingFolder(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "write a file")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	base := filepath.Base(c.wsDir)
	tt.Frame()
	r, ok := tt.Find(base)
	if !ok || r.W <= 0 || r.H <= 0 || r.Y < 0 || r.Y+r.H > 48 {
		t.Fatalf("the header does not name the chat folder %q: %q", base, tt.Texts())
	}
	var opened []string
	a.openFolder = func(dir string) error {
		opened = append(opened, dir)
		return nil
	}
	if err := tt.Click(base); err != nil {
		t.Fatalf("click the folder badge: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || !sameDir(opened[0], c.wsDir) {
		t.Fatalf("opened folders = %v, want the chat folder %q", opened, c.wsDir)
	}
}

// TestDeleteToastNamesKeptFolder checks deleting a chat whose files are kept
// says where they are.
func TestDeleteToastNamesKeptFolder(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "write a file")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir == "" {
		t.Fatal("precondition: the chat has no folder of its own")
	}
	writeTestFile(t, filepath.Join(c.wsDir, "note.txt"), "keep me\n")
	a.deleteConversation(c)
	tt.Frame()
	want := fmt.Sprintf(tr("Deleted the chat; its files are kept in %s", "已删除聊天，聊天产生的文件保留在 %s"), c.wsDir)
	if !tt.HasText(want) {
		t.Fatalf("delete toast does not name the kept folder %q: %q", c.wsDir, tt.Texts())
	}
}

// TestPerChatWorkspaceSettingSaves checks the "Separate folder per chat"
// switch of the General page writes per_chat_workspace to config.json on
// Save, that reopening the settings shows the saved state, and that with
// the switch off the next chat works in the shared workspace root.
func TestPerChatWorkspaceSettingSaves(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	openSettings := func() {
		t.Helper()
		if err := tt.Click("Settings"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	save := func() {
		t.Helper()
		if err := tt.Click("Save"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	openSettings()
	if !tt.HasText("Separate folder per chat") {
		t.Fatalf("the general page lacks the folder switch: %q", tt.Texts())
	}
	if spots := settingsSearch("folder per chat"); len(spots) != 1 || spots[0].title[0] != "Separate folder per chat" {
		t.Fatalf("settings search for the folder switch = %v", spots)
	}
	clickInSettings(t, tt, "Separate folder per chat")
	tt.Frame()
	save()
	if a.cfg.PerChatWorkspace == nil || *a.cfg.PerChatWorkspace {
		t.Fatalf("saved per-chat folder = %v, want off", a.cfg.PerChatWorkspace)
	}
	if loadConfig().perChatWorkspaceOn() {
		t.Fatal("config.json per-chat folder = on, want off")
	}
	// With the switch off the next chat works in the shared root.
	sendPrompt(t, tt, "write a file")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.wsDir != "" || !sameDir(a.workDir(c), defaultWorkspace()) {
		t.Fatalf("chat with the switch off: wsDir=%q workDir=%q, want the shared root %q", c.wsDir, a.workDir(c), defaultWorkspace())
	}
	if got := readMeta(t, c.store).Cwd; !sameDir(got, defaultWorkspace()) {
		t.Fatalf("meta cwd with the switch off = %q, want %q", got, defaultWorkspace())
	}
	assertNoWorkspaces(t)

	// Reopening the settings fills the switch from the config, not from
	// what the form last held; turning it back on saves true.
	a.prefsUI().perChatWorkspace.Set(true)
	openSettings()
	if a.prefsUI().perChatWorkspace.Peek() {
		t.Fatal("reopening the settings kept the stale switch state, want the saved off")
	}
	clickInSettings(t, tt, "Separate folder per chat")
	tt.Frame()
	save()
	if a.cfg.PerChatWorkspace == nil || !*a.cfg.PerChatWorkspace {
		t.Fatalf("saved per-chat folder = %v, want on", a.cfg.PerChatWorkspace)
	}
	if !loadConfig().perChatWorkspaceOn() {
		t.Fatal("config.json per-chat folder = off, want on")
	}
}
