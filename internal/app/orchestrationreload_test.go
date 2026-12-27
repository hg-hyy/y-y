package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/orchestrator"
)

// TestInterruptedOrchestrationIsMarkedAndNoticedOnce checks a plan snapshot
// left marked running by a crash is marked interrupted when the chat's turns
// are rebuilt, said once in the chat, and kept for a resume.
func TestInterruptedOrchestrationIsMarkedAndNoticedOnce(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	sdir := c.store.Dir()
	outDir := filepath.Join(sdir, "orchestration")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	plan := orchestrator.Plan{Name: "fanout-turn-2", Tasks: []orchestrator.Task{
		{ID: "q1", Objective: "one"}, {ID: "q2", Objective: "two"},
	}}
	rec := orchestrationRecord{
		Plan: plan, TraceID: "trace-1", Status: orchestrationStatusRunning,
		Tasks: []orchestrator.TaskEntry{
			{TaskID: "q1", State: orchestrator.StateCompleted, Output: "kept one"},
			{TaskID: "q2", State: orchestrator.StateRunning},
		},
		At: "2026-12-27T00:00:00Z",
	}
	if err := writeOrchestrationFile(filepath.Join(outDir, runningRecordName("trace-1")), rec); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, trn := range a.turnsFromStore(c, c.store) {
		if trn.note != nil && strings.Contains(trn.note.Peek(), "fanout-turn-2") && strings.Contains(trn.note.Peek(), "1 of 2") {
			found = true
		}
	}
	if !found {
		t.Fatal("no interrupted-plan notice in the rebuilt chat")
	}
	// The record on disk is now interrupted and noticed, so reopening the
	// chat does not repeat the notice.
	got, err := loadOrchestrationRecord(filepath.Join(outDir, runningRecordName("trace-1")))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != orchestrationStatusInterrupted || !got.Noticed {
		t.Fatalf("record after reopen = status %q noticed %v", got.Status, got.Noticed)
	}
	for _, trn := range a.turnsFromStore(c, c.store) {
		if trn.note != nil && strings.Contains(trn.note.Peek(), "fanout-turn-2") {
			t.Fatalf("interrupted-plan notice repeated on the next reopen")
		}
	}
	pending := unfinishedOrchestrations(c.sid)
	if len(pending) != 1 || pending[0].TraceID != "trace-1" {
		t.Fatalf("unfinished orchestrations = %+v", pending)
	}
}

// TestResumePlanSkipsCompletedTasks checks resuming an interrupted plan runs
// only the tasks that did not finish, keeps the finished ones' results and
// writes a final record that points back at the interrupted trace.
func TestResumePlanSkipsCompletedTasks(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	sdir := c.store.Dir()
	plan := orchestrator.Plan{Name: "resume-plan", Tasks: []orchestrator.Task{
		{ID: "q1", Objective: "one"}, {ID: "q2", Objective: "two"},
	}}
	rec := orchestrationRecord{
		Plan: plan, TraceID: "trace-old", Status: orchestrationStatusInterrupted,
		Tasks: []orchestrator.TaskEntry{
			{TaskID: "q1", State: orchestrator.StateCompleted, Output: "kept one"},
			{TaskID: "q2", State: orchestrator.StateRunning},
		},
	}
	ran := map[string]int{}
	exec := func(ctx context.Context, task orchestrator.Task) orchestrator.Result {
		ran[task.ID]++
		return orchestrator.Result{Status: "ok", Output: "ran " + task.ID}
	}
	ctx := context.WithValue(context.Background(), runKey{}, &runContext{conv: c.id, sessionID: c.sid, turn: 5})
	sum, _ := a.resumePlan(ctx, rec, exec, 2, orchestrator.PolicyContinue)
	if ran["q1"] != 0 || ran["q2"] != 1 {
		t.Fatalf("resumed run executed q1=%d q2=%d, want 0 and 1", ran["q1"], ran["q2"])
	}
	if sum.Status != "ok" {
		t.Fatalf("resumed summary status = %q, want ok", sum.Status)
	}
	if got := findTask(sum.Tasks, "q1").Output; got != "kept one" {
		t.Errorf("resumed q1 output = %q, want the kept result", got)
	}
	// A final record was written and the in-flight snapshot removed.
	outDir := filepath.Join(sdir, "orchestration")
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	final, running := 0, 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "tasks-turn-") {
			final++
			data, _ := os.ReadFile(filepath.Join(outDir, e.Name()))
			var saved orchestrationRecord
			if err := json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Status != "ok" || saved.ResumedFrom != "trace-old" {
				t.Errorf("final record status=%q resumed_from=%q", saved.Status, saved.ResumedFrom)
			}
		}
		if strings.HasPrefix(e.Name(), "running-") {
			running++
		}
	}
	if final != 1 || running != 0 {
		t.Fatalf("orchestration files after resume: final=%d running=%d", final, running)
	}
}
