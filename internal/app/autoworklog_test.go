package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// withAutoWorklogIdle shortens the idle window for a test.
func withAutoWorklogIdle(t *testing.T, d time.Duration) {
	t.Helper()
	old := autoWorklogIdle
	autoWorklogIdle = d
	t.Cleanup(func() { autoWorklogIdle = old })
}

// worklogEntries counts the entries in today's work-log file.
func worklogEntries(store *memory.Store) (string, int) {
	text, _ := store.ReadWorklog(time.Now().Format("2006-01-02"))
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			n++
		}
	}
	return text, n
}

// waitWorklog frames the window until today's work log holds want entries.
func waitWorklog(t *testing.T, tt *ui.Tester, store *memory.Store, want int) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	text, n := worklogEntries(store)
	for time.Now().Before(deadline) && n < want {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
		text, n = worklogEntries(store)
	}
	if n != want {
		t.Fatalf("work log has %d entries, want %d:\n%s", n, want, text)
	}
	return text
}

// TestAutoWorklogAfterIdle checks a finished turn that wrote a file is written
// to the work log once the chat sits idle, assembled from the turn itself
// (prompt, reply, changed files, cost) with no model call.
func TestAutoWorklogAfterIdle(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, 20*time.Millisecond)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note.txt","content":"hello"}`}},
		modelTurn{text: "Done: wrote note.txt"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	store := testMemoryStore(t)
	sendAndWait(t, tt, a, "create note.txt")
	if fm.requests() < 2 {
		t.Fatalf("the turn made %d model requests, want 2", fm.requests())
	}
	text := waitWorklog(t, tt, store, 1)
	for _, want := range []string{"create note.txt", "Done: wrote note.txt", "edited note.txt", "1 tool calls", "cwd: " + dir} {
		if !strings.Contains(text, want) {
			t.Errorf("work log lacks %q:\n%s", want, text)
		}
	}
	// The entry stays a single entry once more frames run.
	tt.Frame()
	if _, n := worklogEntries(store); n != 1 {
		t.Fatalf("work log has %d entries after the idle write, want 1:\n%s", n, text)
	}
}

// TestAutoWorklogSkipsWhenModelLogged checks a turn whose model called
// worklog_write gets no second automatic entry.
func TestAutoWorklogSkipsWhenModelLogged(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, 20*time.Millisecond)
	dir := t.TempDir()
	logArgs, _ := json.Marshal(map[string]string{"task": "fix the build", "result": "build passes", "dead_ends": "tried a clean rebuild"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "worklog_write", args: string(logArgs)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	store := testMemoryStore(t)
	sendAndWait(t, tt, a, "fix the build")
	text := waitWorklog(t, tt, store, 1)
	if !strings.Contains(text, "fix the build") || !strings.Contains(text, "tried a clean rebuild") {
		t.Fatalf("the model's own entry is missing:\n%s", text)
	}
	// Wait past the idle window: no automatic entry may follow.
	time.Sleep(60 * time.Millisecond)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if text, n := worklogEntries(store); n != 1 {
		t.Fatalf("the turn was logged twice (%d entries):\n%s", n, text)
	}
}

// TestAutoWorklogSkipsPlainQuestion checks a plain question with no tools is
// never written to the work log.
func TestAutoWorklogSkipsPlainQuestion(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, 20*time.Millisecond)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "just an answer"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	store := testMemoryStore(t)
	sendAndWait(t, tt, a, "what is go?")
	time.Sleep(60 * time.Millisecond)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if text, n := worklogEntries(store); n != 0 {
		t.Fatalf("a plain question was logged (%d entries):\n%s", n, text)
	}
}

// TestAutoWorklogSkipsReadOnlyMode checks plan mode (read-only tools) logs
// nothing even when the model makes several tool calls.
func TestAutoWorklogSkipsReadOnlyMode(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, 20*time.Millisecond)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{call: &modelCall{id: "call-2", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "planned"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	store := testMemoryStore(t)
	sendTurn(t, tt, a, "/plan on")
	sendAndWait(t, tt, a, "read note.txt twice")
	time.Sleep(60 * time.Millisecond)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if text, n := worklogEntries(store); n != 0 {
		t.Fatalf("plan mode was logged (%d entries):\n%s", n, text)
	}
}

// TestAutoWorklogFlushesOnNextMessage checks a turn still waiting for its idle
// window is written as soon as the person sends the next message, so a quick
// follow-up does not lose the earlier task.
func TestAutoWorklogFlushesOnNextMessage(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, time.Hour)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note.txt","content":"hello"}`}},
		modelTurn{text: "Done: wrote note.txt"},
		modelTurn{text: "you are welcome"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	store := testMemoryStore(t)
	sendAndWait(t, tt, a, "create note.txt")
	if text, n := worklogEntries(store); n != 0 {
		t.Fatalf("the entry was written before the chat sat idle (%d entries):\n%s", n, text)
	}
	sendTurn(t, tt, a, "thanks")
	text, n := worklogEntries(store)
	if n != 1 || !strings.Contains(text, "create note.txt") {
		t.Fatalf("the pending turn was not flushed on the next message (%d entries):\n%s", n, text)
	}
}

// TestAutoWorklogFlushesOnQuitAndStops checks teardown drops pending turns,
// while quitting yy writes them first.
func TestAutoWorklogFlushesOnQuitAndStops(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, time.Hour)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note.txt","content":"hello"}`}},
		modelTurn{text: "Done: wrote note.txt"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	store := testMemoryStore(t)
	sendAndWait(t, tt, a, "create note.txt")
	if _, n := worklogEntries(store); n != 0 {
		t.Fatalf("the entry was written before the idle window: %d entries", n)
	}
	// A test teardown drops the pending turn.
	a.stopAutoWorklogs(false)
	if text, n := worklogEntries(store); n != 0 {
		t.Fatalf("stop without flush wrote the entry (%d entries):\n%s", n, text)
	}

	// A second app: quitting flushes the pending turn.
	isolateProfile(t)
	dir2 := t.TempDir()
	_, baseURL2 := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note2.txt","content":"hello"}`}},
		modelTurn{text: "Done: wrote note2.txt"},
	)
	b, tt2 := appInProject(t, dir2, baseURL2, boolPtr(true), withMemory)
	store2 := testMemoryStore(t)
	sendAndWait(t, tt2, b, "create note2.txt")
	if _, n := worklogEntries(store2); n != 0 {
		t.Fatalf("the entry was written before the idle window: %d entries", n)
	}
	b.stopAutoWorklogs(true)
	text, n := worklogEntries(store2)
	if n != 1 || !strings.Contains(text, "create note2.txt") {
		t.Fatalf("quit did not flush the pending turn (%d entries):\n%s", n, text)
	}
}

// TestAutoWorklogSkipsUntrustedFolder checks an untrusted folder is never
// written to automatically, even when the turn made several tool calls.
func TestAutoWorklogSkipsUntrustedFolder(t *testing.T) {
	isolateProfile(t)
	withAutoWorklogIdle(t, 20*time.Millisecond)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{call: &modelCall{id: "call-2", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "read it"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(false), withMemory)
	store := testMemoryStore(t)
	sendAndWait(t, tt, a, "hello")
	time.Sleep(60 * time.Millisecond)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if text, n := worklogEntries(store); n != 0 {
		t.Fatalf("an untrusted folder was logged (%d entries):\n%s", n, text)
	}
}

// TestMemoryStatsShowIndexUsage checks the memory card and /memory say how
// much of the 4 KB index budget the notes use and how many work-log days
// there are.
func TestMemoryStatsShowIndexUsage(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	if _, err := store.AppendWorklog(time.Now(), memory.WorklogEntry{Task: "build it", Result: "built"}); err != nil {
		t.Fatal(err)
	}
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("This project") || !tt.HasText("1 note · index") {
		t.Fatalf("the memory card lacks the project count: %q", tt.Texts())
	}
	if !tt.HasText("index ") || !tt.HasText("of 4 KB") {
		t.Fatalf("the memory card lacks the index usage: %q", tt.Texts())
	}
	if !tt.HasText("Work log") || !tt.HasText("1 day · 0 KB") {
		t.Fatalf("the memory card lacks the work-log stats: %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sendTurn(t, tt, a, "/memory")
	if reply := lastReplyText(a); !strings.Contains(reply, "of 4 KB") || !strings.Contains(reply, "Work log: 1 days") {
		t.Fatalf("/memory lacks the stats: %q", reply)
	}
}
