package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// explicitActionBudget is the 120Hz frame budget for the explicit action
// gates, widened under the race detector as the other timing gates are.
func explicitActionBudget() time.Duration {
	hard := frame120
	if raceEnabled {
		hard *= 10
	}
	return hard
}

// TestOpenXlsxDoesNotBlockOnSlowRead: opening a workbook from the explorer
// reads and parses it in the background, so the call and the next frame stay
// inside one 120Hz refresh while the read is held open; the read-only tab
// lands once it finishes.
func TestOpenXlsxDoesNotBlockOnSlowRead(t *testing.T) {
	isolateProfile(t)
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	path := writeTempXLSX(t, "slow-book.xlsx", testBookFiles(testSalesRows, testNotesRows))
	slowReadFile(t, "slow-book.xlsx", 300*time.Millisecond)

	hard := explicitActionBudget()
	start := time.Now()
	a.openFile(path)
	open := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if open > hard {
		t.Fatalf("opening an xlsx took %v on the window's thread, want under %v (120Hz)", open, hard)
	}
	if frame > hard {
		t.Fatalf("frame after opening an xlsx took %v, want under %v (120Hz)", frame, hard)
	}
	waitTableIdle(t, tt, h)
	tb := h.activeTab()
	if tb == nil || !tb.readOnly || tb.book == nil || a.panelTab.Peek() != tabTable {
		t.Fatalf("the workbook did not land as a read-only table tab: %+v tab=%d", tb, a.panelTab.Peek())
	}
	t.Logf("xlsx open: open %s, frame %s", open, frame)
}

// TestOpenDocPathsDoesNotBlockOnSlowRead: opening files chosen from the open
// dialog reads them in the background, so the call and the next frame stay
// inside one 120Hz refresh while a read is held open; both files open once
// the reads land.
func TestOpenDocPathsDoesNotBlockOnSlowRead(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1000, 700)
	defer tt.Close()
	tt.Frame()
	a.panel.Set(true)
	tt.Frame()
	dir := t.TempDir()
	p1 := filepath.Join(dir, "slow-one.md")
	p2 := filepath.Join(dir, "slow-two.md")
	if err := os.WriteFile(p1, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	slowReadFile(t, "slow-one.md", 300*time.Millisecond)

	hard := explicitActionBudget()
	start := time.Now()
	a.openDocPaths([]string{p1, p2})
	call := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if call > hard {
		t.Fatalf("openDocPaths took %v on the window's thread, want under %v (120Hz)", call, hard)
	}
	if frame > hard {
		t.Fatalf("frame after openDocPaths took %v, want under %v (120Hz)", frame, hard)
	}
	waitDocsIdle(t, tt, a)
	if n := len(a.docTabs.Peek()); n != 2 {
		t.Fatalf("tabs = %d, want 2", n)
	}
	if a.docPath.Peek() != p2 || a.docText.Peek() != "two" {
		t.Fatalf("active doc = %q %q, want slow-two.md", a.docPath.Peek(), a.docText.Peek())
	}
	t.Logf("openDocPaths: call %s, frame %s", call, frame)
}

// TestExplorerClicksDoNotBlockOnSlowScan: entering a folder row and going up
// one level scan the folder in a goroutine, so the click and the next frame
// stay inside one 120Hz refresh while the scan is held open; the listing
// lands once it finishes.
func TestExplorerClicksDoNotBlockOnSlowScan(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "slow-sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(sub, "inner.md"), "inner\n")
	a, tt := panelWindow(t, tabWeb)
	if err := tt.Click("Files"); err != nil {
		t.Fatalf("open the Files tab: %v", err)
	}
	tt.Frame()
	a.loadDir(dir)
	tt.Frame()
	if !tt.HasText("slow-sub") {
		t.Fatalf("the explorer does not list slow-sub: %q", tt.Texts())
	}
	slowReadDir(t, "slow-sub", 300*time.Millisecond)
	hard := explicitActionBudget()

	start := time.Now()
	if err := tt.Click("slow-sub"); err != nil {
		t.Fatalf("click the folder row: %v", err)
	}
	enter := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if enter > hard {
		t.Fatalf("clicking a folder took %v with its scan slow, want under %v (120Hz)", enter, hard)
	}
	if frame > hard {
		t.Fatalf("frame after entering a folder took %v, want under %v (120Hz)", frame, hard)
	}
	waitExplorer(t, tt, a, "inner.md")

	start = time.Now()
	if err := tt.Click("Up one level"); err != nil {
		t.Fatalf("click Up one level: %v", err)
	}
	up := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame = time.Since(start)
	if up > hard {
		t.Fatalf("going up one level took %v, want under %v (120Hz)", up, hard)
	}
	if frame > hard {
		t.Fatalf("frame after going up took %v, want under %v (120Hz)", frame, hard)
	}
	waitExplorer(t, tt, a, "slow-sub")
}

// TestPendingWorktreeSendDoesNotBlockOnSlowGit: sending the first message of
// a chat with a pending worktree starts the worktree in the background, so
// the send and the next frame stay inside one 120Hz refresh while git
// worktree add is held open; the message goes out and the worktree lands
// once git finishes.
func TestPendingWorktreeSendDoesNotBlockOnSlowGit(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	orig := gitWorktreeAdd
	t.Cleanup(func() { gitWorktreeAdd = orig })
	gitWorktreeAdd = func(dir string, args ...string) (string, error) {
		time.Sleep(300 * time.Millisecond)
		return orig(dir, args...)
	}
	c.pendingWorktree = &pendingWorktree{base: "HEAD", branch: ui.NewSignal("yy/slow-12345678")}
	a.syncWorktreePending()
	a.draft.Set("hello from a pending worktree")
	tt.Frame()

	hard := explicitActionBudget()
	start := time.Now()
	a.send()
	send := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if send > hard {
		t.Fatalf("sending with a pending worktree took %v on the window's thread, want under %v (120Hz)", send, hard)
	}
	if frame > hard {
		t.Fatalf("frame after sending took %v, want under %v (120Hz)", frame, hard)
	}
	waitWorktreeIdle(t, tt, a)
	if c.worktree == "" || c.worktreeBranch != "yy/slow-12345678" {
		t.Fatalf("the worktree did not land: worktree=%q branch=%q texts=%q", c.worktree, c.worktreeBranch, tt.Texts())
	}
	waitTurnDone(t, tt, a, 2)
	if c.pendingWorktree != nil {
		t.Fatal("the pending worktree stayed after the worktree was created")
	}
	t.Logf("pending worktree send: send %s, frame %s", send, frame)
}

// TestWorktreeCommandDoesNotBlockOnSlowGit: /worktree creates the worktree
// in a goroutine, so the command and the next frame stay inside one 120Hz
// refresh while git worktree add is held open; the notice and the worktree
// land once git finishes.
func TestWorktreeCommandDoesNotBlockOnSlowGit(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	orig := gitWorktreeAdd
	t.Cleanup(func() { gitWorktreeAdd = orig })
	gitWorktreeAdd = func(dir string, args ...string) (string, error) {
		time.Sleep(300 * time.Millisecond)
		return orig(dir, args...)
	}
	hard := explicitActionBudget()
	start := time.Now()
	a.worktreeCommand("/worktree", "feat-slow")
	cmd := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if cmd > hard {
		t.Fatalf("/worktree took %v on the window's thread, want under %v (120Hz)", cmd, hard)
	}
	if frame > hard {
		t.Fatalf("frame after /worktree took %v, want under %v (120Hz)", frame, hard)
	}
	waitWorktreeIdle(t, tt, a)
	if c.worktree == "" || c.worktreeBranch != "feat-slow" {
		t.Fatalf("the worktree did not land: worktree=%q branch=%q texts=%q", c.worktree, c.worktreeBranch, tt.Texts())
	}
	if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, "feat-slow") {
		t.Fatalf("no /worktree success notice: %q", texts)
	}
	t.Logf("/worktree: cmd %s, frame %s", cmd, frame)
}

// TestRefreshDiffDoesNotBlockOnSlowLoader: the explicit Diff refresh (undo,
// rewind, a new turn) reads the chat's changes in the background, so the
// call and the next frame stay inside one 120Hz refresh while the loader is
// held open; the changes land once it finishes.
func TestRefreshDiffDoesNotBlockOnSlowLoader(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeA, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "alpha\n"})
	writeB, _ := json.Marshal(map[string]string{"path": "b.txt", "content": "beta\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeA)}},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: string(writeB)}},
		modelTurn{text: "wrote both"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write two files")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	orig := diffChangesLoader
	t.Cleanup(func() { diffChangesLoader = orig })
	diffChangesLoader = func(sid, root string) []diffChange {
		time.Sleep(300 * time.Millisecond)
		return orig(sid, root)
	}
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	// Draw the panel once before the measured refresh so the frame measures
	// the refresh's own work, not the panel's first layout.
	tt.Frame()
	tt.Frame()

	hard := explicitActionBudget()
	start := time.Now()
	a.refreshDiff()
	call := time.Since(start)
	start = time.Now()
	tt.Frame()
	frame := time.Since(start)
	if call > hard {
		t.Fatalf("refreshDiff took %v on the window's thread, want under %v (120Hz)", call, hard)
	}
	if frame > hard {
		t.Fatalf("frame after refreshDiff took %v, want under %v (120Hz)", frame, hard)
	}
	waitDiffReady(t, tt, a)
	if got := len(a.diffChanges.Peek()); got != 2 {
		t.Fatalf("changes = %d, want 2 after the refresh landed", got)
	}
	t.Logf("refreshDiff: call %s, frame %s", call, frame)
}
