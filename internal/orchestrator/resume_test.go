package orchestrator

import (
	"context"
	"sync"
	"testing"
)

// TestSchedulerResumeKeepsCompletedTasks checks a resumed run starts from
// the saved board: tasks completed in the earlier run are not executed
// again (their results stay on the board), the rest run, and the progress
// callback sees the board both while it runs and once it finishes.
func TestSchedulerResumeKeepsCompletedTasks(t *testing.T) {
	plan := Plan{Name: "resume", Tasks: []Task{
		{ID: "a", Objective: "first"},
		{ID: "b", Objective: "second", DependsOn: []string{"a"}},
		{ID: "c", Objective: "third"},
	}}
	var mu sync.Mutex
	ran := map[string]int{}
	exec := func(ctx context.Context, task Task) Result {
		mu.Lock()
		ran[task.ID]++
		mu.Unlock()
		return Result{Status: "ok", Output: "done " + task.ID}
	}
	// Simulate an interrupted run: a and c completed, b never finished.
	board, err := NewBoard(plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = board.Transition("a", StateQueued, "")
	_ = board.Transition("a", StateAssigned, "")
	_ = board.Transition("a", StateRunning, "")
	_ = board.Update("a", boardVersion(t, board, "a"), func(e *TaskEntry) error {
		e.Output = "kept a"
		return nil
	})
	_ = board.Transition("a", StateCompleted, "")
	_ = board.Transition("c", StateQueued, "")
	_ = board.Transition("c", StateAssigned, "")
	_ = board.Transition("c", StateRunning, "")
	_ = board.Update("c", boardVersion(t, board, "c"), func(e *TaskEntry) error {
		e.Output = "kept c"
		return nil
	})
	_ = board.Transition("c", StateCompleted, "")
	prior := board.Snapshot()

	ran = map[string]int{}
	var snapshots [][]TaskEntry
	second, err := NewScheduler(plan, exec, Options{
		Concurrency: 1,
		Resume:      prior,
		OnProgress: func(tasks []TaskEntry, events []Event, usage Usage) {
			snapshots = append(snapshots, tasks)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := second.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ran["a"] != 0 || ran["c"] != 0 {
		t.Errorf("completed tasks ran again: a=%d c=%d", ran["a"], ran["c"])
	}
	if ran["b"] != 1 {
		t.Errorf("unfinished task b ran %d times, want 1", ran["b"])
	}
	if sum.Status != "ok" {
		t.Errorf("resumed status = %q, want ok", sum.Status)
	}
	if got := findEntry(sum.Tasks, "a").Output; got != "kept a" {
		t.Errorf("resumed task a output = %q, want the kept result", got)
	}
	if got := findEntry(sum.Tasks, "c").Output; got != "kept c" {
		t.Errorf("resumed task c output = %q, want the kept result", got)
	}
	if len(snapshots) < 2 {
		t.Fatalf("progress snapshots = %d, want at least the start and the finish", len(snapshots))
	}
	last := snapshots[len(snapshots)-1]
	if len(last) != 3 {
		t.Errorf("last snapshot has %d tasks, want 3", len(last))
	}
	seeded := false
	for _, ev := range sum.Events {
		if ev.TaskID == "a" && ev.To == StateCompleted && ev.Detail != "" {
			seeded = true
		}
	}
	if !seeded {
		t.Errorf("no resumed event recorded for task a: %+v", sum.Events)
	}
	// A prior entry for a task that is not part of this plan is ignored.
	s3, err := NewScheduler(Plan{Name: "other", Tasks: []Task{{ID: "x", Objective: "x"}}}, func(ctx context.Context, task Task) Result {
		return Result{Status: "ok", Output: "ran"}
	}, Options{Resume: []TaskEntry{{TaskID: "nope", State: StateCompleted}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s3.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e, _ := s3.Board().Get("x"); e.State != StateCompleted {
		t.Errorf("unrelated resume entry changed task x: %s", e.State)
	}
}

// boardVersion reads the current version of a task for an optimistic update.
func boardVersion(t *testing.T, b *Board, id string) int {
	t.Helper()
	e, ok := b.Get(id)
	if !ok {
		t.Fatalf("task %s not on the board", id)
	}
	return e.Version
}

// findEntry returns the summary entry of a task, or a zero entry.
func findEntry(entries []TaskEntry, id string) TaskEntry {
	for _, e := range entries {
		if e.TaskID == id {
			return e
		}
	}
	return TaskEntry{}
}
