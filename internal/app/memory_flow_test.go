package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// testMemoryStore opens the memory store under the isolated profile.
func testMemoryStore(t *testing.T) *memory.Store {
	t.Helper()
	root, err := memoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	return memory.New(root)
}

// writeMemory writes one note through the store.
func writeMemory(t *testing.T, store *memory.Store, scope memory.Scope, project, name, desc, content string) {
	t.Helper()
	if _, err := store.Write(scope, project, memory.Entry{Name: name, Type: "project", Description: desc, Content: content}); err != nil {
		t.Fatalf("write memory %s: %v", name, err)
	}
}

// seedMemoryNote writes one note file straight into the store's scope folder.
// Write reindexes the whole scope on every note, so a test that needs many
// notes on disk seeds them directly instead.
func seedMemoryNote(t *testing.T, store *memory.Store, scope memory.Scope, project, name, desc, content string) {
	t.Helper()
	dir := store.ProjectDir(project)
	if scope == memory.Global {
		dir = store.GlobalDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	note := fmt.Sprintf("---\ntype: project\ndescription: %s\ncreated: 2026-01-02\nupdated: 2026-01-02\nsource: assistant\n---\n\n%s\n", desc, content)
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(note), 0o600); err != nil {
		t.Fatal(err)
	}
}

// sendTurn sends one line and waits for its user and reply turns to finish.
func sendTurn(t *testing.T, tt *ui.Tester, a *app, text string) {
	t.Helper()
	before := len(a.turns.Peek())
	sendPrompt(t, tt, text)
	waitTurnDone(t, tt, a, before+2)
}

// withMemory turns the memory tool group on, as the memory cases need.
func withMemory(c *config) { c.Tools.Memory = boolPtr(true) }

// TestMemoryContextAndTools checks the first message carries the <memory>
// block with both scopes and the model gets the five memory tools.
func TestMemoryContextAndTools(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Global, "", "reply-style", "How the person likes answers", "Be brief.")
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	sendAndWait(t, tt, a, "what are my reply style and build notes?")
	body := fm.bodyAt(0)
	users := strings.Join(userTextsOf(body), "\n")
	for _, want := range []string{"<memory>", "reply-style", "build-notes", "memory_write", "memory_search"} {
		if !strings.Contains(users, want) {
			t.Errorf("first message lacks %q:\n%s", want, users)
		}
	}
	tools := strings.Join(toolNamesOf(body), ",")
	for _, want := range []string{"memory_read", "memory_search", "memory_list", "memory_write", "memory_delete"} {
		if !strings.Contains(tools, want) {
			t.Errorf("tools lack %s: %s", want, tools)
		}
	}
}

// TestMemoryHiddenInUntrustedFolder checks an untrusted folder gets no
// <memory> block in its first message.
func TestMemoryHiddenInUntrustedFolder(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "secret-note", "Project note", "body")
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(false), withMemory)
	sendAndWait(t, tt, a, "hello")
	users := strings.Join(userTextsOf(fm.bodyAt(0)), "\n")
	if strings.Contains(users, "<memory>") || strings.Contains(users, "secret-note") {
		t.Fatalf("untrusted folder got a memory block:\n%s", users)
	}
}

// TestMemoryProjectWriteAuto checks a project-scope memory write runs in
// auto mode without the dialog, writes the note and a worktree chat of the
// same project sees it in its <memory> block.
func TestMemoryProjectWriteAuto(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"scope":       "project",
		"name":        "build-notes",
		"type":        "project",
		"description": "How to build the project",
		"content":     "Run go build ./...",
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "memory_write", args: string(args)}},
		modelTurn{text: "saved"},
		modelTurn{text: "worktree answer"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto"; withMemory(c) })
	sendAndWait(t, tt, a, "remember the build steps")
	if a.askOpen.Peek() {
		t.Fatal("a project memory write opened the approval dialog in auto mode")
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "Saved memory") {
		t.Fatalf("tool result = %q, want the saved note", joined)
	}
	store := testMemoryStore(t)
	if _, err := store.Read(memory.Project, dir, "build-notes"); err != nil {
		t.Fatalf("project memory was not written: %v", err)
	}

	// A second chat of the same project working in a worktree shares the
	// project's memory: the note is in its first message.
	a.newChat()
	tt.Frame()
	wt := t.TempDir()
	a.cur.worktree = wt
	sendTurn(t, tt, a, "build notes for this worktree")
	body := fm.bodyAt(2)
	users := strings.Join(userTextsOf(body), "\n")
	if !strings.Contains(users, "<memory>") || !strings.Contains(users, "build-notes") {
		t.Fatalf("worktree chat lacks the project memory:\n%s", users)
	}
	if !strings.Contains(users, store.ProjectDir(dir)) {
		t.Fatalf("worktree chat does not point at the project memory folder:\n%s", users)
	}
}

// TestMemoryGlobalWriteAsks checks a global memory write asks in auto mode,
// explains why, and offers neither remember nor always allow.
func TestMemoryGlobalWriteAsks(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"scope":       "global",
		"name":        "reply-style",
		"type":        "user",
		"description": "How the person likes answers",
		"content":     "Be brief.",
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "memory_write", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto"; withMemory(c) })
	sendPrompt(t, tt, "remember my style")
	waitDialog(t, tt, a)
	if !tt.HasText("global memory") {
		t.Fatalf("the dialog does not explain the global memory write: %q", tt.Texts())
	}
	if tt.HasText("Remember for this session") {
		t.Fatal("a global memory write offered the remember box")
	}
	if tt.HasText("More approval options") || tt.HasText("Always allow calls like this") || tt.HasText("Always allow") {
		t.Fatal("a global memory write offered Always allow")
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	store := testMemoryStore(t)
	if _, err := store.Read(memory.Global, "", "reply-style"); err != nil {
		t.Fatalf("global memory was not written after Allow: %v", err)
	}
}

// TestMemoryGlobalWriteDeniedKeepsNothing checks a denied global write writes
// no note.
func TestMemoryGlobalWriteDeniedKeepsNothing(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"scope": "global", "name": "reply-style", "description": "Style", "content": "Be brief.",
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "memory_write", args: string(args)}},
		modelTurn{text: "ok"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto"; withMemory(c) })
	sendPrompt(t, tt, "remember my style")
	waitDialog(t, tt, a)
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	store := testMemoryStore(t)
	if entries, _ := store.List(memory.Global, ""); len(entries) != 0 {
		t.Fatalf("a denied global write left notes: %+v", entries)
	}
}

// TestMemoryToolsPlanAndMinimal checks plan mode mounts only the read-only
// memory tools and the four-tool minimal mode mounts none; the optional file
// memory extension is not mounted in either.
func TestMemoryToolsPlanAndMinimal(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "plan answer"},
		modelTurn{text: "minimal answer"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Extensions.FileMemory = boolPtr(true)
		withMemory(c)
	})
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	sendTurn(t, tt, a, "plan this")
	body := fm.bodyAt(0)
	tools := strings.Join(toolNamesOf(body), ",")
	for _, want := range []string{"memory_read", "memory_search", "memory_list"} {
		if !strings.Contains(tools, want) {
			t.Errorf("plan tools lack %s: %s", want, tools)
		}
	}
	if strings.Contains(tools, "memory_write") || strings.Contains(tools, "memory_delete") {
		t.Errorf("plan mode mounted a write memory tool: %s", tools)
	}
	if strings.Contains(systemTextOf(body), "File Based Memory") {
		t.Error("plan mode mounted the file memory extension")
	}
	sendTurn(t, tt, a, "/plan off")
	sendTurn(t, tt, a, "/tools on")
	sendTurn(t, tt, a, "basic only")
	body = fm.bodyAt(1)
	if got := toolNamesOf(body); strings.Join(got, ",") != "read_file,write_file,edit_file,bash,rg" {
		t.Errorf("minimal tools = %v, want the basic five", got)
	}
	if strings.Contains(systemTextOf(body), "File Based Memory") {
		t.Error("minimal mode mounted the file memory extension")
	}
}

// TestMemoryDisabledByConfig checks tools.memory=false removes the block and
// the tools, even when the older memory.enabled still says on.
func TestMemoryDisabledByConfig(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Tools.Memory = boolPtr(false)
		c.Memory.Enabled = boolPtr(true)
	})
	sendAndWait(t, tt, a, "hello")
	body := fm.bodyAt(0)
	if strings.Contains(strings.Join(userTextsOf(body), "\n"), "<memory>") {
		t.Error("memory turned off still sent a <memory> block")
	}
	if strings.Contains(strings.Join(toolNamesOf(body), ","), "memory_") {
		t.Error("memory turned off still mounted memory tools")
	}
}

// TestCompactionReinjectsContextWithMemory checks the summary keeps a fresh
// <context> block (with the memory index) right after it.
func TestCompactionReinjectsContextWithMemory(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":2000}}`)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Model = "tiny"
		c.Compaction = compactionConfig{Enabled: boolPtr(true), Percent: 50, KeepRecentTokens: 200}
		withMemory(c)
	})
	big := "BIGPROMPTSTART build " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "how do I build it?")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1", n)
	}
	saved := savedTexts(t, a.cur.store.Path())
	if len(saved) < 2 || !strings.HasPrefix(saved[0], "assistant:[Summary]") {
		t.Fatalf("the transcript does not start with the summary: %q", saved)
	}
	if !strings.HasPrefix(saved[1], "user:<context>") || !strings.Contains(saved[1], "<memory>") || !strings.Contains(saved[1], "build-notes") {
		t.Fatalf("the context block was not re-injected after the summary: %q", saved[1])
	}
	// The model request after compaction carries the fresh context too.
	users := strings.Join(userTextsOf(fm.bodyAt(2)), "\n")
	if !strings.Contains(users, "<memory>") || !strings.Contains(users, "build-notes") {
		t.Fatalf("the request after compaction lacks the memory context:\n%s", users)
	}
}

// TestCompactionPruneDoesNotDuplicateContext checks a prune-only compaction
// pass keeps the first message and its <context> block as they are instead
// of stacking a second copy after it: after four turns of large reads the
// transcript carries exactly one <context> block.
func TestCompactionPruneDoesNotDuplicateContext(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "big.txt"), strings.Repeat("line of text 0123456789 abcdefghij\n", 45))
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":3000}}`)
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "read_file", args: `{"path":"big.txt"}`}},
		modelTurn{text: "first answer"},
		modelTurn{call: &modelCall{id: "c2", name: "read_file", args: `{"path":"big.txt"}`}},
		modelTurn{text: "second answer"},
		modelTurn{call: &modelCall{id: "c3", name: "read_file", args: `{"path":"big.txt"}`}},
		modelTurn{text: "third answer"},
		modelTurn{call: &modelCall{id: "c4", name: "read_file", args: `{"path":"big.txt"}`}},
		modelTurn{text: "fourth answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
		cfg.Compaction = compactionConfig{Enabled: boolPtr(true), Percent: 70, KeepRecentTokens: 200}
	})
	for i, prompt := range []string{"one", "two", "three", "four"} {
		sendPrompt(t, tt, prompt)
		waitTurnDone(t, tt, a, (i+1)*2)
	}
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("summarizer requests = %d, want 0 so only the prune layer ran", n)
	}
	saved := savedTexts(t, a.cur.store.Path())
	contexts := 0
	for _, s := range saved {
		if strings.Contains(s, "<context>") {
			contexts++
		}
	}
	if contexts != 1 {
		t.Fatalf("the transcript carries %d <context> blocks, want 1: %q", contexts, saved)
	}
	if len(saved) == 0 || !strings.HasPrefix(saved[0], "user:<context>") {
		t.Fatalf("the first message is not the original context message: %q", saved)
	}
}

// TestMemoryIndexTruncationInContext checks a large project memory says so
// in the <memory> block instead of silently dropping entries.
func TestMemoryIndexTruncationInContext(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	desc := strings.Repeat("long description ", 10)
	for i := 0; i < 45; i++ {
		seedMemoryNote(t, store, memory.Project, dir, "note-"+string(rune('a'+i%26))+string(rune('a'+i/26)), desc, "body")
	}
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	sendAndWait(t, tt, a, "long description notes")
	users := strings.Join(userTextsOf(fm.bodyAt(0)), "\n")
	if !strings.Contains(users, "showing ") || !strings.Contains(users, " of 45 entries; use memory_search to find the rest") {
		t.Fatalf("the <memory> block does not say the index was truncated:\n%s", users)
	}
}

// TestMemoryCommands checks /memory shows both scopes, lists and forgets a
// note, and the / menu offers it.
func TestMemoryCommands(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Global, "", "reply-style", "How the person likes answers", "Be brief.")
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	a.draft.Set("/mem")
	tt.Frame()
	offered := false
	for _, it := range a.slashMatches() {
		if it.Name == "/memory" {
			offered = true
		}
	}
	if !offered {
		t.Fatal("the slash menu does not offer /memory")
	}
	a.draft.Set("")
	tt.Frame()

	sendTurn(t, tt, a, "/memory")
	if reply := lastReplyText(a); !strings.Contains(reply, "Long-term memory: on") || !strings.Contains(reply, "reply-style") || !strings.Contains(reply, "build-notes") {
		t.Fatalf("/memory does not show both scopes: %q", reply)
	}
	sendTurn(t, tt, a, "/memory list global")
	if reply := lastReplyText(a); !strings.Contains(reply, "reply-style") || strings.Contains(reply, "build-notes") {
		t.Fatalf("/memory list global shows the wrong notes: %q", reply)
	}
	sendTurn(t, tt, a, "/memory forget build-notes project")
	if reply := lastReplyText(a); !strings.Contains(reply, "Forgot memory") {
		t.Fatalf("/memory forget did not report the deletion: %q", reply)
	}
	if entries, _ := store.List(memory.Project, dir); len(entries) != 0 {
		t.Fatalf("/memory forget left the note: %+v", entries)
	}
	sendTurn(t, tt, a, "/doctor")
	if reply := lastReplyText(a); !strings.Contains(reply, "Memory: on (global 1, project 0)") {
		t.Fatalf("/doctor does not report memory: %q", reply)
	}
}

// TestMemoryTidyMergesWithOneModelCall checks /memory tidy replaces the scope
// with the model's merged list and leaves it as it was when the answer is
// unusable.
func TestMemoryTidyMergesWithOneModelCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-one", "Build step one", "Run go build.")
	writeMemory(t, store, memory.Project, dir, "build-two", "Build step two", "Run go build ./...")
	merged := `[{"name":"build-notes","type":"project","description":"How to build","content":"Run go build ./..."}]`
	_, baseURL := newFakeModel(t,
		modelTurn{text: merged},
		modelTurn{text: "not json at all"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendTurn(t, tt, a, "/memory tidy project")
	// /memory tidy finishes its model call in the background: wait for the
	// result notice to replace the pending one.
	waitReplyText(t, tt, a, "2 notes became 1")
	if reply := lastReplyText(a); !strings.Contains(reply, "2 notes became 1") {
		t.Fatalf("/memory tidy did not report the merge: %q", reply)
	}
	entries, err := store.List(memory.Project, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "build-notes" {
		t.Fatalf("tidied notes = %+v, want one merged note", entries)
	}

	// A second tidy whose answer is not a list keeps the note as it was.
	writeMemory(t, store, memory.Project, dir, "extra", "Another note", "Body.")
	sendTurn(t, tt, a, "/memory tidy project")
	waitReplyText(t, tt, a, "memory was left as it was")
	if reply := lastReplyText(a); !strings.Contains(reply, "memory was left as it was") {
		t.Fatalf("/memory tidy with a bad answer did not say memory was kept: %q", reply)
	}
	if entries, _ := store.List(memory.Project, dir); len(entries) != 2 {
		t.Fatalf("a failed tidy changed the notes: %+v", entries)
	}
}

// TestMemoryFilesLiveUnderProfile checks the notes are plain files under
// %USERPROFILE%\.yy\memories, readable by the person.
func TestMemoryFilesLiveUnderProfile(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	path := filepath.Join(store.ProjectDir(dir), "build-notes.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the note is not a plain file: %v", err)
	}
	for _, want := range []string{"type: project", "description: How to build", "Run go build."} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("note file lacks %q:\n%s", want, raw)
		}
	}
	if _, err := os.Stat(filepath.Join(store.ProjectDir(dir), "MEMORY.md")); err != nil {
		t.Fatalf("the index file was not written: %v", err)
	}
}

// TestMemoryTidyDoesNotBlockTheWindow checks sending /memory tidy returns to
// the window at once while its model call is still streaming: the call ran
// on the window's thread and froze yy until the model answered. The pending
// notice shows while the call waits, a second tidy is refused without
// reaching the model, a new message is held back with its draft kept, the
// notes are untouched before the answer, and the result replaces the pending
// notice.
func TestMemoryTidyDoesNotBlockTheWindow(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-one", "Build step one", "Run go build.")
	writeMemory(t, store, memory.Project, dir, "build-two", "Build step two", "Run go build ./...")
	merged := `[{"name":"build-notes","type":"project","description":"How to build","content":"Run go build ./..."}]`
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	// Release the gated model call even when the test fails early, so the
	// test server can close its open request.
	defer releaseGate()
	fm, baseURL := newFakeModel(t, modelTurn{text: merged, gate: gate})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	before := len(a.turns.Peek())
	a.draft.Set("/memory tidy project")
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
		t.Fatal("sending /memory tidy blocked the window while the model call was pending")
	}
	tt.Frame()
	if got := len(a.turns.Peek()); got != before+2 {
		t.Fatalf("turns after /memory tidy = %d, want the pending exchange (%d)", got, before+2)
	}
	pending := a.turns.Peek()[before+1]
	if !strings.Contains(pending.text.Peek(), "Tidying the memory") {
		t.Fatalf("pending notice = %q, want the tidying notice", pending.text.Peek())
	}
	// A second tidy while the first is pending is refused at once.
	a.draft.Set("/memory tidy project")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "running already") {
		t.Fatalf("second /memory tidy notice = %q", got)
	}
	waitModelRequests(t, tt, fm, 1)
	if fm.requests() != 1 {
		t.Fatalf("model requests while pending = %d, want 1 (the pending tidy)", fm.requests())
	}
	if entries, _ := store.List(memory.Project, dir); len(entries) != 2 {
		t.Fatalf("notes changed before the model answered: %+v", entries)
	}
	// A normal message is held back while the tidy is pending, keeping its draft.
	a.draft.Set("hello")
	a.send()
	tt.Frame()
	if a.draft.Peek() != "hello" {
		t.Fatalf("draft = %q, want the message kept while the tidy is pending", a.draft.Peek())
	}
	if !tt.HasText("Memory tidying is still running") {
		t.Fatalf("the window did not draw the hold-back: %q", tt.Texts())
	}
	releaseGate()
	waitTurnText(t, tt, pending, "2 notes became 1")
	if a.cur.memoryTidyPending.Load() {
		t.Fatal("the tidy pending guard stayed set after the tidy finished")
	}
	entries, err := store.List(memory.Project, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "build-notes" {
		t.Fatalf("tidied notes = %+v, want one merged note", entries)
	}
}

// TestMemoryTidyTimeoutReleasesGuard checks a tidy call that never answers is
// stopped at the timeout: the notice says so, memory is left as it was and
// the pending guard is released so a later tidy runs again.
func TestMemoryTidyTimeoutReleasesGuard(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-one", "Build step one", "Run go build.")
	writeMemory(t, store, memory.Project, dir, "build-two", "Build step two", "Run go build ./...")
	merged := `[{"name":"build-notes","type":"project","description":"How to build","content":"Run go build ./..."}]`
	gate := make(chan struct{})
	defer close(gate)
	fm, baseURL := newFakeModel(t, modelTurn{text: merged, gate: gate})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	old := memoryTidyTimeout
	memoryTidyTimeout = 150 * time.Millisecond
	defer func() { memoryTidyTimeout = old }()
	before := len(a.turns.Peek())
	a.draft.Set("/memory tidy project")
	a.send()
	tt.Frame()
	pending := a.turns.Peek()[before+1]
	waitTurnText(t, tt, pending, "timed out")
	if a.cur.memoryTidyPending.Load() {
		t.Fatal("the tidy pending guard stayed set after the timeout")
	}
	if entries, _ := store.List(memory.Project, dir); len(entries) != 2 {
		t.Fatalf("a timed-out tidy changed the notes: %+v", entries)
	}
	if fm.requests() != 1 {
		t.Fatalf("model requests = %d, want one timed-out tidy", fm.requests())
	}
}
