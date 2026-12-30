package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"yy/internal/tools"
)

// TestDiffPanelShowsEachChangedFile runs a turn that writes two files, then
// /diff: the changes panel opens on the right with both files listed, the
// newest on show in the diff viewer, and a press on a file shows its diff.
func TestDiffPanelShowsEachChangedFile(t *testing.T) {
	dir := t.TempDir()
	writeA, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hello world\n"})
	writeB, _ := json.Marshal(map[string]string{"path": "b.go", "content": "package main\n\nfunc main() {}\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeA)}},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: string(writeB)}},
		modelTurn{text: "wrote both"},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "write two files")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	if a.panel.Get() {
		t.Fatal("the panel opened before /diff was run")
	}

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	reply := lastReplyText(a)
	if !strings.Contains(reply, "a.txt (turn 1, created)") || !strings.Contains(reply, "b.go (turn 1, created)") {
		t.Fatalf("/diff reply = %q, want both files listed", reply)
	}
	if !a.panel.Get() || a.panelTab.Peek() != tabDiff {
		t.Fatalf("/diff left panel open=%v tab=%d, want the changes tab", a.panel.Get(), a.panelTab.Peek())
	}
	changes := a.diffChanges.Peek()
	if len(changes) != 2 {
		t.Fatalf("the changes are %+v, want two files", changes)
	}
	// Newest first: b.go was written after a.txt.
	if changes[0].Name != "b.go" || changes[1].Name != "a.txt" {
		t.Fatalf("changes order = %s, %s; want b.go then a.txt", changes[0].Name, changes[1].Name)
	}
	if !changes[0].Created || changes[0].Action != "Created" || changes[0].Old != "" ||
		changes[0].New != "package main\n\nfunc main() {}\n" {
		t.Fatalf("b.go change = %+v, want a created file diffed against nothing", changes[0])
	}
	if !tt.HasText("b.go") || !tt.HasText("a.txt") || !tt.HasText("Created") {
		t.Fatalf("the changes panel shows %q, want both files marked Created", tt.Texts())
	}
	// The newest change is on show in the diff viewer.
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if d.Old.String() != "" || d.New.String() != "package main\n\nfunc main() {}\n" {
		t.Fatalf("the viewer compares %q to %q", d.Old.String(), d.New.String())
	}
	if d.Layout != editor.DiffUnified {
		t.Fatalf("the viewer opens in layout %d, want unified", d.Layout)
	}
	if d.NoScrollbars || !d.KeepScrollbars {
		t.Fatal("the viewer hides its scroll bars or drops their thumbs, want its horizontal bar kept")
	}
	if hs := d.Hunks(); len(hs) == 0 {
		t.Fatal("the viewer found no changes for the created file")
	}

	// Pick the other file: the viewer shows its diff.
	if err := tt.Click("a.txt"); err != nil {
		t.Fatalf("the file row is not clickable: %v", err)
	}
	tt.Frame()
	if got := a.diffSel.Peek(); got != changes[1].ID {
		t.Fatalf("selected %q, want %q", got, changes[1].ID)
	}
	d = a.diffState
	if d == nil || d.Old.String() != "" || d.New.String() != "hello world\n" {
		t.Fatalf("the viewer after picking a.txt compares %v", d)
	}

	// Unified and split views switch, and the viewer is made anew in the
	// layout asked.
	if err := tt.Click("Split view"); err != nil {
		t.Fatalf("no split view button: %v", err)
	}
	tt.Frame()
	if a.diffLayout.Peek() != diffSplitLayout || a.diffState == nil || a.diffState.Layout != editor.DiffSplit {
		t.Fatalf("the split view did not take: layout %d, viewer %v", a.diffLayout.Peek(), a.diffState)
	}
	if err := tt.Click("Unified view"); err != nil {
		t.Fatalf("no unified view button: %v", err)
	}
	tt.Frame()
	if a.diffLayout.Peek() != diffUnifiedLayout || a.diffState == nil || a.diffState.Layout != editor.DiffUnified {
		t.Fatalf("the unified view did not take: layout %d, viewer %v", a.diffLayout.Peek(), a.diffState)
	}
}

// TestDiffPanelShowsEditOldAndNew edits an existing file through the real
// agent: the diff panel compares the saved copy with the file as it is now.
func TestDiffPanelShowsEditOldAndNew(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	const before = "line one\nline two\nline three\n"
	if err := os.WriteFile(note, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	editArgs, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "line two", "new_text": "line 2"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: string(editArgs)}},
		modelTurn{text: "edited it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "change line two")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	if a.panelTab.Peek() != tabDiff {
		t.Fatalf("panel tab = %d, want the changes tab", a.panelTab.Peek())
	}
	changes := a.diffChanges.Peek()
	if len(changes) != 1 {
		t.Fatalf("changes = %+v, want one", changes)
	}
	c := changes[0]
	if c.Action != "Edited" || c.Created || c.Old != before || c.New != "line one\nline 2\nline three\n" {
		t.Fatalf("change = %+v, want the edit's old and new text", c)
	}
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if added, deleted := d.Stats(); added != 1 || deleted != 1 {
		t.Fatalf("stats = +%d -%d, want +1 -1", added, deleted)
	}
	if !tt.HasText("note.txt") || !tt.HasText("Edited") {
		t.Fatalf("the changes panel shows %q", tt.Texts())
	}
}

// TestDiffPanelShowsRepeatedEdits changes one file over two turns: each
// turn's change compares what the file was before that turn with what it
// was after it, not always with the file as it stands now.
func TestDiffPanelShowsRepeatedEdits(t *testing.T) {
	dir := t.TempDir()
	writeArgs, _ := json.Marshal(map[string]string{"path": "x.txt", "content": "v1\n"})
	editArgs, _ := json.Marshal(map[string]string{"path": "x.txt", "old_text": "v1", "new_text": "v2"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeArgs)}},
		modelTurn{text: "wrote it"},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(editArgs)}},
		modelTurn{text: "changed it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write x")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "change x")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	changes := a.diffChanges.Peek()
	if len(changes) != 2 {
		t.Fatalf("changes = %+v, want two turns of one file", changes)
	}
	if changes[0].Turn != 2 || changes[0].Old != "v1\n" || changes[0].New != "v2\n" {
		t.Fatalf("the newest change = %+v, want turn 2 comparing v1 with v2", changes[0])
	}
	if changes[1].Turn != 1 || changes[1].Old != "" || changes[1].New != "v1\n" || changes[1].Action != "Created" {
		t.Fatalf("the first change = %+v, want turn 1 creating v1", changes[1])
	}
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if got := d.Old.String(); got != "v1\n" {
		t.Fatalf("the viewer compares from %q, want v1", got)
	}
	if got := d.New.String(); got != "v2\n" {
		t.Fatalf("the viewer compares to %q, want v2", got)
	}
}

// TestDiffPanelUndoButtonRestoresAndMarksUndone presses the panel's undo
// button: the turn's files are put back, the change is kept in the list
// marked undone, and its diff is no longer shown.
func TestDiffPanelUndoButtonRestoresAndMarksUndone(t *testing.T) {
	dir := t.TempDir()
	writeA, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hello\n"})
	writeB, _ := json.Marshal(map[string]string{"path": "b.txt", "content": "world\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeA)}},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: string(writeB)}},
		modelTurn{text: "wrote both"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write two files")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDiff {
		t.Fatalf("panel open=%v tab=%d, want the changes tab", a.panel.Get(), a.panelTab.Peek())
	}
	if a.diffState == nil {
		t.Fatal("no diff viewer before the undo")
	}

	if err := tt.Click("Undo last turn"); err != nil {
		t.Fatalf("no undo button in the diff panel: %v", err)
	}
	waitDiffReady(t, tt, a)
	tt.Frame()
	// Both files of the turn are gone again, and the changes are marked
	// undone rather than taken off the list.
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after the undo: %v", name, err)
		}
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Restored 2 file(s) to how they were before turn 1") {
		t.Fatalf("undo reply = %q", reply)
	}
	changes := a.diffChanges.Peek()
	if len(changes) != 2 {
		t.Fatalf("changes after undo = %+v, want two kept and marked undone", changes)
	}
	for _, c := range changes {
		if !c.Undone {
			t.Fatalf("change %s was not marked undone: %+v", c.Name, c)
		}
	}
	if a.diffState != nil {
		t.Fatalf("the diff viewer stayed on an undone change: %+v", a.diffState)
	}
	if !tt.HasText("Undone") || !tt.HasText("This change was undone") {
		t.Fatalf("the diff panel does not mark the change undone: %q", tt.Texts())
	}
	if a.panelTab.Peek() != tabDiff {
		t.Fatal("the undo left the changes tab")
	}
}

// TestDiffPanelFollowsUndoCommand types /undo while the changes tab shows:
// the file is restored and the change is marked undone in the panel too.
func TestDiffPanelFollowsUndoCommand(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	const before = "line one\nline two\nline three\n"
	if err := os.WriteFile(note, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	editArgs, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "line two", "new_text": "line 2"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: string(editArgs)}},
		modelTurn{text: "edited it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "change line two")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if a.diffState == nil {
		t.Fatal("no diff viewer before the undo")
	}

	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	data, err := os.ReadFile(note)
	if err != nil || string(data) != before {
		t.Fatalf("note.txt after /undo = %q, %v, want %q", data, err, before)
	}
	if a.panelTab.Peek() != tabDiff {
		t.Fatalf("the panel left the changes tab: %d", a.panelTab.Peek())
	}
	changes := a.diffChanges.Peek()
	if len(changes) != 1 || !changes[0].Undone {
		t.Fatalf("changes after /undo = %+v, want one marked undone", changes)
	}
	if a.diffState != nil {
		t.Fatalf("the diff viewer stayed on an undone change: %+v", a.diffState)
	}
	if !tt.HasText("Undone") {
		t.Fatalf("the diff panel does not mark the change undone: %q", tt.Texts())
	}
}

// TestDiffPanelEmptyState: /diff in a chat without changes only says so in
// the chat and leaves the panel alone; the changes tab on its own shows the
// empty state.
func TestDiffPanelEmptyState(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "hi"})
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "No file changes") {
		t.Fatalf("empty /diff = %q", reply)
	}
	if a.panel.Get() {
		t.Fatal("an empty /diff opened the panel")
	}

	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	tt.Frame()
	if !tt.HasText("No file changes recorded in this chat yet.") {
		t.Fatalf("the empty changes tab shows %q", tt.Texts())
	}
	if a.diffState != nil {
		t.Fatal("an empty changes tab made a diff viewer")
	}
}

// TestDiffTabConfigName keeps the changes tab's name in config.json and
// restores the panel on it.
func TestDiffTabConfigName(t *testing.T) {
	isolateProfile(t)
	if got := panelTabName(tabDiff); got != "diff" {
		t.Fatalf("the changes tab is named %q in config, want diff", got)
	}
	a := newTestApp(t, config{
		BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark",
		Window: windowConfig{PanelTab: "diff", PanelOpen: true},
	})
	if got := a.panelTab.Peek(); got != tabDiff {
		t.Fatalf("the panel opens on tab %d, want the changes tab", got)
	}
	if w := a.windowLayout(); w.PanelTab != "diff" {
		t.Fatalf("the layout names tab %q, want diff", w.PanelTab)
	}
}

// shellWriteNote is a shell command that replaces note.txt with exactly
// "after\n" in the shell the app runs it in. PowerShell has no printf
// built-in: a printf.exe picked up from another toolchain on PATH can start
// after the redirection truncated the file and leave it empty, so the
// PowerShell form writes the bytes itself. It uses Set-Content rather than
// [IO.File]::WriteAllText: the .NET write APIs are a dangerous command and
// would stop for approval in Auto mode instead of running.
func shellWriteNote(t *testing.T) string {
	t.Helper()
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	if strings.HasPrefix(sh.Name, "pwsh") || strings.HasPrefix(sh.Name, "powershell") {
		return "Set-Content -NoNewline -Path note.txt -Value \"after`n\""
	}
	return "printf 'after\\n' > note.txt"
}

// TestDiffPanelShowsShellChanges runs a turn whose shell command changes a
// file the file tools never saved: /diff still lists it and compares the
// file before the turn with the file after it.
func TestDiffPanelShowsShellChanges(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(note, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"command": shellWriteNote(t)})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "changed it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "change note from the shell")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	changes := a.diffChanges.Peek()
	if len(changes) != 1 {
		t.Fatalf("changes = %+v, want the one shell change", changes)
	}
	c := changes[0]
	if c.Path != note || c.Name != "note.txt" || c.Action != "Updated" || c.Created || c.Undone {
		t.Fatalf("change = %+v, want note.txt updated", c)
	}
	if c.Old != "before\n" || c.New != "after\n" {
		t.Fatalf("change compares %q with %q, want before with after", c.Old, c.New)
	}
	if !strings.HasPrefix(c.ID, "snapshot:") {
		t.Fatalf("change id = %q, want a snapshot change", c.ID)
	}
	if !a.panel.Get() || a.panelTab.Peek() != tabDiff {
		t.Fatalf("panel open=%v tab=%d, want the changes tab", a.panel.Get(), a.panelTab.Peek())
	}
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made for the shell change")
	}
	if d.Old.String() != "before\n" || d.New.String() != "after\n" {
		t.Fatalf("the viewer compares %q to %q", d.Old.String(), d.New.String())
	}
}

// TestDiffPanelShowsBinaryFile writes a file with a NUL byte: the diff panel
// lists it but says it is binary instead of comparing raw bytes as text.
func TestDiffPanelShowsBinaryFile(t *testing.T) {
	dir := t.TempDir()
	writeArgs, _ := json.Marshal(map[string]string{"path": "bin.dat", "content": "a\x00b"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeArgs)}},
		modelTurn{text: "wrote it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write a binary file")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	changes := a.diffChanges.Peek()
	if len(changes) != 1 {
		t.Fatalf("changes = %+v, want one", changes)
	}
	if c := changes[0]; !strings.Contains(c.Err, "binary") {
		t.Fatalf("change error = %q, want a binary file notice", c.Err)
	}
	if a.diffState != nil {
		t.Fatalf("a binary file was compared as text: %+v", a.diffState)
	}
	if !tt.HasText("This is a binary file and cannot be compared here.") {
		t.Fatalf("the diff panel shows %q, want the binary notice", tt.Texts())
	}
}

// TestDiffPanelNoChangesForNoopTurn runs a turn that changes no file: /diff
// lists no change and leaves the panel closed even though a snapshot exists.
func TestDiffPanelNoChangesForNoopTurn(t *testing.T) {
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "true"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "did nothing"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "do nothing")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	if changes := a.diffChanges.Peek(); len(changes) != 0 {
		t.Fatalf("changes = %+v, want none for a turn that changed nothing", changes)
	}
	if a.panel.Get() {
		t.Fatal("/diff opened the panel for a turn that changed nothing")
	}
}

// TestDiffDetailFitsNarrowPanel checks the change's header row on the
// narrowest panel: the long path gives way, and the counts and the action
// badge keep their room beside it instead of collapsing to nothing.
func TestDiffDetailFitsNarrowPanel(t *testing.T) {
	dir := newGitDiffRepo(t)
	name := "internal/very/long/path/with/a/long/name/narrow_panel_test.go"
	writeTestFile(t, filepath.Join(dir, name), "a\nb\nc\nd\n")
	runTestGit(t, dir, "add", "-A")
	runTestGit(t, dir, "commit", "-q", "-m", "base")
	writeTestFile(t, filepath.Join(dir, name), "a\nB\nc\nd\ne\n")
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	tt.Resize(minWidth, 760)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcUnstaged})
	changes := a.diffChanges.Peek()
	if len(changes) != 1 {
		t.Fatalf("changes = %+v, want one", changes)
	}
	c := changes[0]
	if c.Add == 0 || c.Del == 0 {
		t.Fatalf("the change counts +%d -%d, want both", c.Add, c.Del)
	}
	boxes := map[string]ui.Rect{}
	for _, ai := range tt.AccessAll() {
		boxes[ai.Name] = ai.Bounds
	}
	pathBox, ok := boxes[shortPath(c.Path)]
	if !ok || pathBox.W <= 0 || pathBox.H <= 0 {
		t.Fatalf("the path %q has no room: %+v", shortPath(c.Path), pathBox)
	}
	prev := pathBox.X + pathBox.W
	stats := []string{fmt.Sprintf("+%d", c.Add), fmt.Sprintf("-%d", c.Del), artifactActionName(c.Action)}
	for _, s := range stats {
		b, ok := boxes[s]
		if !ok || b.W <= 0 || b.H <= 0 {
			t.Fatalf("the header's %q has no room on the narrow panel: %+v", s, b)
		}
		if b.X < prev-0.5 {
			t.Fatalf("the header's %q at %v overlaps what is before it, ending at %v", s, b.X, prev)
		}
		prev = b.X + b.W
	}
}

// waitDiff pumps frames until cond holds: a Diff refresh started by opening
// the tab or switching chats runs off the window's thread.
func waitDiff(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if !time.Now().Before(deadline) {
			tt.Frame()
			t.Fatalf("timed out waiting for %s", what)
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}

// TestHiddenDiffTabSkipsChangesOnChatSwitch checks that switching chats
// while the Diff tab is not on show leaves the chat's kept changes for the
// next time the tab opens, instead of reading them on every switch; the tab
// reads them as soon as it shows, and shows the new chat's own changes.
func TestHiddenDiffTabSkipsChangesOnChatSwitch(t *testing.T) {
	dir := t.TempDir()
	writeA, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hello world\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeA)}},
		modelTurn{text: "wrote it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write one file")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	first := a.cur

	orig := diffChangesLoader
	defer func() { diffChangesLoader = orig }()
	var loads atomic.Int32
	diffChangesLoader = func(sid, root string) []diffChange {
		loads.Add(1)
		return orig(sid, root)
	}

	// The panel is closed: the switch must not read the changes.
	a.newChat()
	tt.Frame()
	if got := loads.Load(); got != 0 {
		t.Fatalf("switching chats read the Diff tab's changes %d time(s) with the panel closed", got)
	}
	if !a.diffStale {
		t.Fatal("the switch did not leave the Diff tab's changes for later")
	}

	// Opening the Changes tab reads them once and shows the new chat's own
	// (empty) list.
	a.panel.Set(true)
	tt.Frame()
	if err := tt.Click(tr("Changes", "改动")); err != nil {
		t.Fatalf("click the Changes tab: %v", err)
	}
	waitDiff(t, tt, "the Changes tab to read the changes", func() bool {
		return loads.Load() == 1 && !a.diffStale && len(a.diffChanges.Peek()) == 0
	})
	if got := loads.Load(); got != 1 {
		t.Fatalf("opening the Changes tab read the changes %d time(s), want 1", got)
	}
	if a.diffStale {
		t.Fatal("the Diff tab still marks its changes stale after opening")
	}
	if list := a.diffChanges.Peek(); len(list) != 0 {
		t.Fatalf("the new chat's Diff tab shows %+v, want none", list)
	}
	if !tt.HasText(tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")) {
		t.Fatalf("the new chat's Diff tab shows %q, want its empty state", tt.Texts())
	}

	// Switching back with the tab on show reads at once and lists the
	// first chat's change.
	a.openConversation(first)
	waitDiff(t, tt, "the first chat's changes after switching back", func() bool {
		list := a.diffChanges.Peek()
		return loads.Load() == 2 && len(list) == 1 && list[0].Name == "a.txt"
	})
	if got := loads.Load(); got != 2 {
		t.Fatalf("switching back with the Diff tab on show read the changes %d time(s), want 2", got)
	}
	list := a.diffChanges.Peek()
	if len(list) != 1 || list[0].Name != "a.txt" {
		t.Fatalf("the first chat's Diff tab shows %+v, want a.txt", list)
	}
}
