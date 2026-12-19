package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/memory"
	"yy/internal/session"
)

// TestWorklogWriteAndMetrics checks the model can log a finished task, that
// the entry lands in the work log, and that the journal records the turn's
// metrics plus the memory notes the chat injected and opened.
func TestWorklogWriteAndMetrics(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	store := testMemoryStore(t)
	writeMemory(t, store, memory.Project, dir, "build-notes", "How to build", "Run go build.")
	readArgs, _ := json.Marshal(map[string]string{"scope": "project", "name": "build-notes"})
	logArgs, _ := json.Marshal(map[string]string{
		"task": "fix the build", "result": "build passes", "dead_ends": "none", "cost": "2 turns",
	})
	usage := &modelUsage{prompt: 1000, completion: 200, cached: 400}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "memory_read", args: string(readArgs)}, usage: usage},
		modelTurn{call: &modelCall{id: "call-2", name: "worklog_write", args: string(logArgs)}, usage: usage},
		modelTurn{text: "done", usage: usage},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto"; withMemory(c) })
	sendAndWait(t, tt, a, "fix the build")
	if a.askOpen.Peek() {
		t.Fatal("worklog_write opened the approval dialog in auto mode")
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "Logged task") {
		t.Fatalf("tool results = %q, want the logged entry", joined)
	}
	hits, err := store.SearchWorklog("fix the build", 0)
	if err != nil || len(hits) == 0 {
		t.Fatalf("worklog search = %v, %v; want a hit", hits, err)
	}

	events, err := session.Events(filepath.Join(a.sessionRoot(), a.cur.sid))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, ev := range events {
		seen[ev.Type] = true
	}
	for _, want := range []string{eventTurnStats, eventMemoryInjected, eventMemoryUsed} {
		if !seen[want] {
			t.Errorf("journal lacks a %s event: %v", want, seen)
		}
	}
	m := collectMetrics(a.sessionRoot(), 0)
	if m.Tasks != 1 || m.Turns != 1 {
		t.Errorf("metrics tasks=%d turns=%d, want 1/1", m.Tasks, m.Turns)
	}
	if m.TPST <= 0 || m.Tokens <= 0 {
		t.Errorf("TPST = %d tokens=%d, want > 0", m.TPST, m.Tokens)
	}
	if m.Cached <= 0 || m.CacheHit <= 0 {
		t.Errorf("cache hit = %.2f cached=%d, want > 0", m.CacheHit, m.Cached)
	}
	if m.Injected != 1 || m.Used != 1 {
		t.Errorf("retrieval injected=%d used=%d, want 1/1", m.Injected, m.Used)
	}
	if len(m.ByModel) == 0 || len(m.ByKind) == 0 {
		t.Errorf("buckets missing: %v %v", m.ByModel, m.ByKind)
	}
}

// TestCollectMetricsReadsJournals checks the metric arithmetic directly: one
// done turn and one stopped turn, one opened note of two injected, and a
// violation rate over the tasks it was given.
func TestCollectMetricsReadsJournals(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "s1")
	write := func(ev session.Event) {
		t.Helper()
		if err := session.AppendEvent(dir, ev); err != nil {
			t.Fatal(err)
		}
	}
	// A session folder is listed when it holds a meta or a transcript.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "transcript.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	done, _ := json.Marshal(turnStat{Outcome: "done", Model: "m1", Project: true, Input: 1000, Output: 200, Cached: 500})
	stopped, _ := json.Marshal(turnStat{Outcome: "stopped", Model: "m1", Project: false, Input: 400, Output: 0, Cached: 100})
	write(session.Event{Type: eventTurnStats, Text: string(done)})
	write(session.Event{Type: eventTurnStats, Text: string(stopped)})
	write(session.Event{Type: eventMemoryInjected, Text: "a\nb"})
	write(session.Event{Type: eventMemoryUsed, Text: "b"})

	m := collectMetrics(root, 2)
	if m.Turns != 2 || m.Tasks != 1 {
		t.Fatalf("turns=%d tasks=%d, want 2/1", m.Turns, m.Tasks)
	}
	if m.Tokens != 1600 || m.TPST != 1600 {
		t.Errorf("tokens=%d TPST=%d, want 1600/1600", m.Tokens, m.TPST)
	}
	if m.Cached != 600 || m.Input != 1400 || m.CacheHit <= 0.42 || m.CacheHit >= 0.43 {
		t.Errorf("cache cached=%d input=%d rate=%.3f, want 600/1400/0.428", m.Cached, m.Input, m.CacheHit)
	}
	if m.Injected != 2 || m.Used != 1 || m.Retrieval != 0.5 {
		t.Errorf("retrieval injected=%d used=%d rate=%.2f, want 2/1/0.5", m.Injected, m.Used, m.Retrieval)
	}
	if m.Violations != 2 || m.ViolationRate != 200 {
		t.Errorf("violations=%d rate=%.1f, want 2/200", m.Violations, m.ViolationRate)
	}
	if len(m.ByModel) != 1 || m.ByModel[0].Key != "m1" || m.ByModel[0].Tasks != 1 || m.ByModel[0].Tokens != 1600 {
		t.Errorf("by model = %+v, want m1 1 task 1600 tokens", m.ByModel)
	}
	if len(m.ByKind) != 2 {
		t.Errorf("by kind = %+v, want project and chat", m.ByKind)
	}
}
