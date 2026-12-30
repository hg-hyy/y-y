package app

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"yy/internal/memory"
)

// TestClearRefusedWhileCompacting checks /clear is refused while /compact
// waits for its summary: clearing the chat behind the compaction used to let
// the summary write the old history back over the cleared one.
func TestClearRefusedWhileCompacting(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	defer releaseGate()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary, gate: gate},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	turnsBefore := len(a.turns.Peek())
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	pending := a.turns.Peek()[turnsBefore+1]
	if !strings.Contains(pending.text.Peek(), "Compacting the context") {
		t.Fatalf("pending notice = %q, want the compacting notice", pending.text.Peek())
	}
	// /clear on this chat while the summary is pending is refused, and the
	// history to compact is still there.
	a.draft.Set("/clear")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "compaction is running on this chat") {
		t.Fatalf("/clear reply while compacting = %q, want the refusal", got)
	}
	if items := a.cur.store.ItemsCopy(); len(items) == 0 {
		t.Fatal("/clear emptied the transcript while a compaction was running")
	}
	if tt.HasText("Cleared this chat") {
		t.Fatalf("the window drew the cleared notice: %q", tt.Texts())
	}
	// The summary runs in the background: give its request time to reach the
	// fake model before counting.
	deadline := time.Now().Add(5 * time.Second)
	for fm.requests() < 2 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want 2 (turn + summary)", fm.requests())
	}
	releaseGate()
	waitTurnText(t, tt, pending, "Compacted the history")
	if a.cur.compactPending.Load() {
		t.Fatal("the compact pending guard stayed set after the compaction finished")
	}
	saved := strings.Join(savedTexts(t, a.cur.store.Path()), "\n")
	if !strings.Contains(saved, "[Summary]\n## Goal") {
		t.Fatalf("transcript has no summary after the compaction:\n%s", saved)
	}
}

// TestCompactLeavesChatChangedWhileSummaryPending checks a transcript changed
// while the summary is being made is left as it is: the stale summary is not
// written over the new history, and the chat says why.
func TestCompactLeavesChatChangedWhileSummaryPending(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	defer releaseGate()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary, gate: gate},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	turnsBefore := len(a.turns.Peek())
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	pending := a.turns.Peek()[turnsBefore+1]
	if !strings.Contains(pending.text.Peek(), "Compacting the context") {
		t.Fatalf("pending notice = %q, want the compacting notice", pending.text.Peek())
	}
	// Another path changes the transcript while the summary is in flight: a
	// rewind to the start, as a message rewind does.
	if !a.cur.store.Rewind(0) {
		t.Fatal("rewind did not change the transcript")
	}
	releaseGate()
	waitTurnText(t, tt, pending, "changed while the summary was being made")
	if items := a.cur.store.ItemsCopy(); len(items) != 0 {
		t.Fatalf("the stale summary wrote %d items back into the cleared chat", len(items))
	}
	if raw, err := os.ReadFile(a.cur.store.Path()); err == nil && strings.Contains(string(raw), "[Summary]") {
		t.Fatalf("the stale summary reached transcript.json:\n%s", raw)
	}
	if a.cur.compactPending.Load() {
		t.Fatal("the compact pending guard stayed set after the superseded compaction")
	}
}

// TestCompactionDoesNotBlockOtherChats checks a background /compact in one
// chat does not freeze another chat: its sends, its turns and its own
// /compact keep working while the first model call waits.
func TestCompactionDoesNotBlockOtherChats(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gateA := make(chan struct{})
	gateB := make(chan struct{})
	var onceA, onceB sync.Once
	releaseA := func() { onceA.Do(func() { close(gateA) }) }
	releaseB := func() { onceB.Do(func() { close(gateB) }) }
	defer releaseA()
	defer releaseB()
	// Concurrent chats reach the fake server in any order, so route each
	// request by what it carries.
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary, gate: gateA},
		modelTurn{text: "other answer"},
		modelTurn{text: testSummary, gate: gateB},
	)
	fm.pickBy(func(body map[string]any) int {
		summary := strings.Contains(systemTextOf(body), "You are a conversation summarizer")
		text := strings.Join(userTextsOf(body), "\n")
		switch {
		case summary && strings.Contains(text, "BIGPROMPTSTART"):
			return 1
		case summary && strings.Contains(text, "hello other chat"):
			return 3
		case strings.Contains(lastUserText(body), "hello other chat"):
			return 2
		default:
			return 0
		}
	})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	chatA := a.cur
	turnsBefore := len(a.turns.Peek())
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	pendingA := a.turns.Peek()[turnsBefore+1]
	if !strings.Contains(pendingA.text.Peek(), "Compacting the context") {
		t.Fatalf("chat A compact notice = %q", pendingA.text.Peek())
	}
	// A send in chat A is still held back, with its draft kept.
	a.draft.Set("stays in A")
	a.send()
	tt.Frame()
	if got := a.draft.Peek(); got != "stays in A" {
		t.Fatalf("send in the compacting chat changed the draft to %q, want it kept", got)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests after the held send = %d, want 2", fm.requests())
	}

	// A new chat is not frozen by chat A's compaction.
	a.newChatNow()
	chatB := a.cur
	if chatB == nil || chatB == chatA {
		t.Fatal("new chat did not switch to another conversation")
	}
	a.draft.Set("hello other chat")
	a.send()
	tt.Frame()
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("send in the other chat was refused: draft = %q, want empty", got)
	}
	waitTurnDone(t, tt, a, 2)
	if fm.requests() != 3 {
		t.Fatalf("model requests = %d, want 3 (turn A, summary A, turn B)", fm.requests())
	}

	// Chat B can start its own compaction while chat A's is still pending.
	turnsB := len(a.turns.Peek())
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	pendingB := a.turns.Peek()[turnsB+1]
	if !strings.Contains(pendingB.text.Peek(), "Compacting the context") {
		t.Fatalf("chat B compact notice = %q", pendingB.text.Peek())
	}
	if !chatB.compactPending.Load() || !chatA.compactPending.Load() {
		t.Fatal("both chats should have their own compaction in flight")
	}
	// A second /compact in chat B is refused as usual.
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "running already") {
		t.Fatalf("second /compact in chat B = %q, want the refusal", got)
	}
	releaseB()
	waitTurnText(t, tt, pendingB, "Compacted the history")
	if chatB.compactPending.Load() {
		t.Fatal("chat B's compact guard stayed set after its compaction finished")
	}
	if !chatA.compactPending.Load() {
		t.Fatal("chat B's compaction released chat A's guard")
	}
	releaseA()
	waitTurnText(t, tt, pendingA, "Compacted the history")
	if chatA.compactPending.Load() {
		t.Fatal("chat A's compact guard stayed set after its compaction finished")
	}
}

// TestMemoryTidyIsPerScopeAndChat checks a running /memory tidy only holds
// its own scope and chat: another chat keeps talking and a forget on the
// same scope waits, while a second tidy of that scope is refused.
func TestMemoryTidyIsPerScopeAndChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-one", "Build step one", "Run go build.")
	writeMemory(t, store, memory.Project, dir, "build-two", "Build step two", "Run go build ./...")
	merged := `[{"name":"build-notes","type":"project","description":"How to build","content":"Run go build ./..."}]`
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	defer releaseGate()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: merged, gate: gate},
		modelTurn{text: "other answer"},
	)
	fm.pickBy(func(body map[string]any) int {
		if strings.Contains(lastUserText(body), "hello other chat") {
			return 1
		}
		return 0
	})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withMemory)
	before := len(a.turns.Peek())
	a.draft.Set("/memory tidy project")
	a.send()
	tt.Frame()
	pending := a.turns.Peek()[before+1]
	if !strings.Contains(pending.text.Peek(), "Tidying the memory") {
		t.Fatalf("pending notice = %q, want the tidying notice", pending.text.Peek())
	}
	// A forget on the same scope waits for the tidy that is rewriting it.
	a.draft.Set("/memory forget build-one project")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "A memory tidy is rewriting this scope") {
		t.Fatalf("/memory forget during tidy = %q, want the refusal", got)
	}
	if entries, _ := store.List(memory.Project, dir); len(entries) != 2 {
		t.Fatalf("notes changed while the tidy was pending: %+v", entries)
	}
	// Another chat keeps working: its send reaches the model and finishes.
	a.newChatNow()
	chatB := a.cur
	if chatB == nil {
		t.Fatal("new chat did not open")
	}
	a.draft.Set("hello other chat")
	a.send()
	tt.Frame()
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("send in the other chat was refused: draft = %q", got)
	}
	waitTurnDone(t, tt, a, 2)
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want the tidy plus the other chat's turn", fm.requests())
	}
	// The other chat's tidy on the same scope is refused while the first
	// tidy still runs, so two answers cannot rewrite the scope at once.
	a.draft.Set("/memory tidy project")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "running already on this scope") {
		t.Fatalf("/memory tidy in the other chat = %q, want the scope refusal", got)
	}
	releaseGate()
	waitTurnText(t, tt, pending, "2 notes became 1")
	if chatB.memoryTidyPending.Load() {
		t.Fatal("the other chat's tidy guard was set by the refused tidy")
	}
	entries, err := store.List(memory.Project, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "build-notes" {
		t.Fatalf("tidied notes = %+v, want one merged note", entries)
	}
}
