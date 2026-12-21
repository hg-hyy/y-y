package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// waitState polls the board until a task reaches the wanted state.
func waitState(t *testing.T, s *Scheduler, id string, want State) TaskEntry {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if e, ok := s.Board().Get(id); ok && e.State == want {
			return e
		}
		time.Sleep(2 * time.Millisecond)
	}
	e, _ := s.Board().Get(id)
	t.Fatalf("task %s is %s, want %s", id, e.State, want)
	return TaskEntry{}
}

func TestSchedulerRunsDAGAndAggregates(t *testing.T) {
	plan := Plan{Name: FlowGatherVerify, Tasks: []Task{
		{ID: "q1", Role: RoleResearcher, Objective: "one", OutputSchema: "research/report"},
		{ID: "q2", Role: RoleResearcher, Objective: "two", OutputSchema: "research/report"},
		{ID: "verify", Role: RoleVerifier, Objective: "check", OutputSchema: "research/report", DependsOn: []string{"q1", "q2"}},
	}}
	var mu sync.Mutex
	var order []string
	var s *Scheduler
	exec := func(ctx context.Context, task Task) Result {
		taskFromCtx, ok := TaskFrom(ctx)
		if !ok || taskFromCtx.ID != task.ID {
			t.Errorf("executor ctx task = %+v ok=%v, want %s", taskFromCtx, ok, task.ID)
		}
		if SpanFrom(ctx) == nil || TraceFrom(ctx) == nil {
			t.Errorf("executor ctx for %s has no span/trace", task.ID)
		}
		mu.Lock()
		order = append(order, task.ID)
		mu.Unlock()
		if task.ID == "verify" {
			// The dependency tracker must not start verify before both
			// research tasks are done.
			for _, dep := range []string{"q1", "q2"} {
				if e, ok := s.Board().Get(dep); !ok || e.State != StateCompleted {
					t.Errorf("verify started before %s completed: %+v", dep, e)
				}
			}
		}
		return Result{
			Status:    "ok",
			Output:    "report " + task.ID,
			Usage:     Usage{ModelCalls: 1, InputTokens: 100, OutputTokens: 10, CostMicros: 5},
			ToolCalls: 2,
			Evidence:  []string{"read_file note.txt"},
		}
	}
	var err error
	s, err = NewScheduler(plan, exec, Options{Concurrency: 2, FailurePolicy: PolicyAbort})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != "ok" {
		t.Fatalf("summary status = %s, want ok (%+v)", sum.Status, sum.Tasks)
	}
	if len(order) != 3 || order[len(order)-1] != "verify" {
		t.Errorf("execution order = %v, want verify last", order)
	}
	if sum.Usage.ModelCalls != 3 || sum.Usage.InputTokens != 300 || sum.Usage.OutputTokens != 30 || sum.Usage.CostMicros != 15 {
		t.Errorf("summary usage = %+v, want the three tasks summed", sum.Usage)
	}
	for _, e := range sum.Tasks {
		if e.State != StateCompleted || !e.OutputValid || e.Output != "report "+e.TaskID || e.ToolCalls != 2 || len(e.Evidence) != 1 {
			t.Errorf("entry %s = %+v, want completed with its output and meter", e.TaskID, e)
		}
		if e.StartedAt == "" || e.EndedAt == "" {
			t.Errorf("entry %s lacks start/end times: %+v", e.TaskID, e)
		}
	}
	// The event log records the whole path for every task.
	for _, e := range sum.Tasks {
		path := ""
		for _, ev := range sum.Events {
			if ev.TaskID == e.TaskID {
				path += string(ev.To) + " "
			}
		}
		if path != "queued assigned running completed " {
			t.Errorf("events for %s = %q, want queued -> assigned -> running -> completed", e.TaskID, path)
		}
	}

	// The trace is a tree: one plan root, one task span per task under it.
	spans := s.Trace().Spans()
	var root Span
	tasks := map[string]Span{}
	for _, sp := range spans {
		if sp.Kind == "plan" {
			root = sp
		}
		if sp.Kind == "task" {
			tasks[sp.TaskID] = sp
		}
	}
	if root.SpanID == "" || root.Status != "ok" || root.ParentID != "" {
		t.Fatalf("root span = %+v", root)
	}
	for id, sp := range tasks {
		if sp.ParentID != root.SpanID || sp.Status != "completed" || sp.TraceID != root.TraceID {
			t.Errorf("task span %s = %+v, want a completed child of the plan root", id, sp)
		}
		if sp.Attrs["tool_calls"] != "2" || sp.Attrs["input_tokens"] != "100" {
			t.Errorf("task span %s attrs = %v", id, sp.Attrs)
		}
	}
	if len(tasks) != 3 {
		t.Errorf("task spans = %d, want 3", len(tasks))
	}
	if render := s.Trace().Render(); !strings.Contains(render, "plan:"+FlowGatherVerify) || !strings.Contains(render, "  task:verify") {
		t.Errorf("render =\n%s", render)
	}
	// JSONLines is one valid JSON span per line.
	lines := strings.Split(strings.TrimSpace(string(s.Trace().JSONLines())), "\n")
	if len(lines) != len(spans) {
		t.Fatalf("jsonl lines = %d, want %d", len(lines), len(spans))
	}
	for _, line := range lines {
		var sp Span
		if err := json.Unmarshal([]byte(line), &sp); err != nil || sp.TraceID != root.TraceID || sp.SpanID == "" {
			t.Errorf("jsonl span %q: %v", line, err)
		}
	}
}

func TestSchedulerConcurrencyBound(t *testing.T) {
	const n = 5
	tasks := make([]Task, 0, n)
	for i := 0; i < n; i++ {
		tasks = append(tasks, Task{ID: "t" + string(rune('a'+i)), Objective: "x"})
	}
	plan := Plan{Name: "parallel", Tasks: tasks}
	started := make(chan string, n)
	release := make(chan struct{})
	var mu sync.Mutex
	active, maxActive := 0, 0
	exec := func(ctx context.Context, task Task) Result {
		mu.Lock()
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		started <- task.ID
		<-release
		mu.Lock()
		active--
		mu.Unlock()
		return Result{Status: "ok", Output: task.ID}
	}
	s, err := NewScheduler(plan, exec, Options{Concurrency: 2})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan Summary, 1)
	go func() {
		sum, _ := s.Run(context.Background())
		done <- sum
	}()
	// Only two tasks may start while the others are not released.
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("two tasks did not start")
		}
	}
	select {
	case id := <-started:
		t.Fatalf("task %s started while the concurrency bound of 2 was full", id)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	sum := <-done
	if sum.Status != "ok" {
		t.Fatalf("summary status = %s", sum.Status)
	}
	if maxActive != 2 {
		t.Errorf("max concurrent tasks = %d, want 2", maxActive)
	}
}

func TestSchedulerPartialOnFailureContinue(t *testing.T) {
	plan := Plan{Name: "fan", Tasks: []Task{
		{ID: "q1", Objective: "one"},
		{ID: "q2", Objective: "two"},
		{ID: "q3", Objective: "three"},
	}}
	exec := func(ctx context.Context, task Task) Result {
		if task.ID == "q2" {
			return Result{Status: "failed", Error: "model exploded"}
		}
		return Result{Status: "ok", Output: "report " + task.ID, Usage: Usage{ModelCalls: 1, InputTokens: 10}}
	}
	s, err := NewScheduler(plan, exec, Options{Concurrency: 3, FailurePolicy: PolicyContinue})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != "partial" {
		t.Fatalf("summary status = %s, want partial", sum.Status)
	}
	if len(sum.Compensated) != 0 {
		t.Errorf("continue policy compensated %v, want none", sum.Compensated)
	}
	if e, _ := s.Board().Get("q2"); e.State != StateFailed || e.Error != "model exploded" {
		t.Errorf("q2 = %+v, want failed with the error", e)
	}
	if e, _ := s.Board().Get("q1"); e.State != StateCompleted {
		t.Errorf("q1 = %+v, want completed", e)
	}
	if sum.Usage.ModelCalls != 2 || sum.Usage.InputTokens != 20 {
		t.Errorf("summary usage = %+v, want the two ok tasks summed", sum.Usage)
	}
	// A task depending on the failed one never starts and is canceled.
	plan2 := Plan{Name: "chain", Tasks: []Task{
		{ID: "a", Objective: "x"},
		{ID: "b", Objective: "y", DependsOn: []string{"a"}},
	}}
	s2, err := NewScheduler(plan2, func(ctx context.Context, task Task) Result {
		return Result{Status: "failed", Error: "nope"}
	}, Options{Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	sum2, _ := s2.Run(context.Background())
	if sum2.Status != "failed" {
		t.Errorf("chain status = %s, want failed", sum2.Status)
	}
	if e, _ := s2.Board().Get("b"); e.State != StateCanceled || !strings.Contains(e.Error, "not started") {
		t.Errorf("b = %+v, want canceled without starting", e)
	}
}

func TestSchedulerRetries(t *testing.T) {
	plan := Plan{Name: "retry", Tasks: []Task{{ID: "q1", Objective: "x", Retries: 2}}}
	var mu sync.Mutex
	attempts := 0
	exec := func(ctx context.Context, task Task) Result {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n < 3 {
			return Result{Status: "failed", Error: "transient"}
		}
		return Result{Status: "ok", Output: "third time"}
	}
	s, err := NewScheduler(plan, exec, Options{Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != "ok" {
		t.Fatalf("summary = %+v, want ok after two retries", sum)
	}
	e, _ := s.Board().Get("q1")
	if e.State != StateCompleted || e.Attempt != 3 || e.Output != "third time" {
		t.Errorf("entry = %+v, want completed on attempt 3", e)
	}
	retries := 0
	for _, ev := range sum.Events {
		if ev.To == StateRetrying {
			retries++
		}
	}
	if retries != 2 {
		t.Errorf("retrying transitions = %d, want 2", retries)
	}
	// Every attempt has its own span; the first two are marked retrying.
	var retrySpans, okSpans int
	for _, sp := range s.Trace().Spans() {
		if sp.Kind != "task" {
			continue
		}
		if sp.Status == "retrying" {
			retrySpans++
		}
		if sp.Status == "completed" {
			okSpans++
		}
	}
	if retrySpans != 2 || okSpans != 1 {
		t.Errorf("task spans: retrying=%d completed=%d, want 2 and 1", retrySpans, okSpans)
	}

	// Exhausted retries end Failed with the attempt count.
	s2, _ := NewScheduler(Plan{Name: "retry", Tasks: []Task{{ID: "q1", Objective: "x", Retries: 1}}}, func(ctx context.Context, task Task) Result {
		return Result{Status: "failed", Error: "always"}
	}, Options{Concurrency: 1})
	sum2, _ := s2.Run(context.Background())
	if sum2.Status != "failed" {
		t.Errorf("exhausted retries status = %s, want failed", sum2.Status)
	}
	if e, _ := s2.Board().Get("q1"); e.State != StateFailed || e.Attempt != 2 {
		t.Errorf("entry = %+v, want failed on attempt 2", e)
	}
}

func TestSchedulerTimeoutAndDeadline(t *testing.T) {
	// Budget timeout: the task's context expires and the attempt is cut off.
	plan := Plan{Name: "timeout", Tasks: []Task{{ID: "q1", Objective: "slow", Budget: Budget{TimeoutMS: 30}}}}
	s, err := NewScheduler(plan, func(ctx context.Context, task Task) Result {
		<-ctx.Done()
		return Result{Status: "failed", Error: ctx.Err().Error()}
	}, Options{Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	sum, _ := s.Run(context.Background())
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout took %s, want it bounded", time.Since(start))
	}
	if e, _ := s.Board().Get("q1"); e.State != StateFailed || !strings.Contains(e.Error, "deadline exceeded") {
		t.Errorf("q1 = %+v, want failed with deadline exceeded", e)
	}
	if sum.Status != "failed" {
		t.Errorf("status = %s, want failed", sum.Status)
	}

	// Contract deadline: the same bound from an absolute instant.
	plan2 := Plan{Name: "deadline", Tasks: []Task{{ID: "q1", Objective: "slow", Deadline: time.Now().Add(30 * time.Millisecond)}}}
	s2, _ := NewScheduler(plan2, func(ctx context.Context, task Task) Result {
		<-ctx.Done()
		return Result{Status: "failed", Error: ctx.Err().Error()}
	}, Options{Concurrency: 1})
	start = time.Now()
	_, _ = s2.Run(context.Background())
	if time.Since(start) > 2*time.Second {
		t.Fatalf("deadline took %s, want it bounded", time.Since(start))
	}
	if e, _ := s2.Board().Get("q1"); e.State != StateFailed {
		t.Errorf("q1 = %+v, want failed at the deadline", e)
	}
}

func TestSchedulerOutputSchema(t *testing.T) {
	plan := Plan{Name: "schema", Tasks: []Task{
		{ID: "empty", Objective: "x", OutputSchema: "research/report"},
		{ID: "good", Objective: "y", OutputSchema: "research/report"},
	}}
	s, err := NewScheduler(plan, func(ctx context.Context, task Task) Result {
		if task.ID == "empty" {
			return Result{Status: "ok", Output: "   "}
		}
		return Result{Status: "ok", Output: "a report"}
	}, Options{Concurrency: 2})
	if err != nil {
		t.Fatal(err)
	}
	sum, _ := s.Run(context.Background())
	if sum.Status != "partial" {
		t.Errorf("status = %s, want partial", sum.Status)
	}
	if e, _ := s.Board().Get("empty"); e.State != StateFailed || !strings.Contains(e.Error, "does not match schema research/report") || e.OutputValid {
		t.Errorf("empty = %+v, want failed by the schema check", e)
	}
	if e, _ := s.Board().Get("good"); e.State != StateCompleted || !e.OutputValid {
		t.Errorf("good = %+v, want completed with a valid output", e)
	}
}

func TestSchedulerAbortCompensatesInReverseOrder(t *testing.T) {
	plan := Plan{Name: FlowGatherVerify, Tasks: []Task{
		{ID: "q1", Objective: "one"},
		{ID: "q2", Objective: "two"},
		{ID: "verify", Objective: "check", DependsOn: []string{"q1", "q2"}},
	}}
	gate1, gate2, verifyGate := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var compOrder []string
	exec := func(ctx context.Context, task Task) Result {
		switch task.ID {
		case "q1":
			<-gate1
			return Result{Status: "ok", Output: "r1", Compensate: func(context.Context) error {
				mu.Lock()
				compOrder = append(compOrder, "q1")
				mu.Unlock()
				return nil
			}}
		case "q2":
			<-gate2
			return Result{Status: "ok", Output: "r2", Compensate: func(context.Context) error {
				mu.Lock()
				compOrder = append(compOrder, "q2")
				mu.Unlock()
				return nil
			}}
		default:
			<-verifyGate
			return Result{Status: "failed", Error: "verifier failed"}
		}
	}
	s, err := NewScheduler(plan, exec, Options{Concurrency: 2, FailurePolicy: PolicyAbort})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan Summary, 1)
	go func() {
		sum, _ := s.Run(context.Background())
		done <- sum
	}()
	// Complete q1 first, then q2, so the reverse unwind must be q2 then q1.
	close(gate1)
	waitState(t, s, "q1", StateCompleted)
	close(gate2)
	waitState(t, s, "q2", StateCompleted)
	close(verifyGate)
	sum := <-done

	if sum.Status != "failed" {
		t.Errorf("status = %s, want failed", sum.Status)
	}
	if strings.Join(compOrder, ",") != "q2,q1" {
		t.Errorf("compensation ran %v, want reverse completion order q2,q1", compOrder)
	}
	if strings.Join(sum.Compensated, ",") != "q2,q1" {
		t.Errorf("summary compensated = %v, want q2,q1", sum.Compensated)
	}
	for _, id := range []string{"q1", "q2"} {
		e, _ := s.Board().Get(id)
		if e.State != StateCompensated || e.Compensation != "done" || e.EndedAt == "" {
			t.Errorf("%s = %+v, want compensated (done)", id, e)
		}
	}
	if e, _ := s.Board().Get("verify"); e.State != StateFailed {
		t.Errorf("verify = %+v, want failed", e)
	}
	// Compensation steps are spans of their own under the plan root.
	var compSpans []Span
	for _, sp := range s.Trace().Spans() {
		if sp.Kind == "compensation" {
			compSpans = append(compSpans, sp)
		}
	}
	if len(compSpans) != 2 || compSpans[0].TaskID != "q2" || compSpans[1].TaskID != "q1" {
		t.Errorf("compensation spans = %+v, want q2 then q1", compSpans)
	}
	for _, sp := range compSpans {
		if sp.ParentID == "" || sp.Status != "completed" {
			t.Errorf("compensation span = %+v, want a completed child span", sp)
		}
	}
}

func TestSchedulerCompensationError(t *testing.T) {
	plan := Plan{Name: "saga", Tasks: []Task{
		{ID: "a", Objective: "x"},
		{ID: "b", Objective: "y", DependsOn: []string{"a"}},
	}}
	exec := func(ctx context.Context, task Task) Result {
		if task.ID == "a" {
			return Result{Status: "ok", Output: "done", Compensate: func(context.Context) error {
				return errors.New("rollback refused")
			}}
		}
		return Result{Status: "failed", Error: "boom"}
	}
	s, err := NewScheduler(plan, exec, Options{Concurrency: 1, FailurePolicy: PolicyAbort})
	if err != nil {
		t.Fatal(err)
	}
	sum, _ := s.Run(context.Background())
	e, _ := s.Board().Get("a")
	if e.State != StateCompensationFailed || !strings.Contains(e.Compensation, "rollback refused") {
		t.Errorf("a = %+v, want compensation_failed with the error", e)
	}
	if len(sum.CompensationErrors) != 1 || !strings.Contains(sum.CompensationErrors[0], "rollback refused") {
		t.Errorf("compensation errors = %v", sum.CompensationErrors)
	}
	if strings.Join(sum.Compensated, ",") != "a" {
		t.Errorf("compensated = %v, want a attempted", sum.Compensated)
	}
}

func TestSchedulerExternalCancelCompensates(t *testing.T) {
	plan := Plan{Name: "cancel", Tasks: []Task{
		{ID: "q1", Objective: "fast"},
		{ID: "q2", Objective: "slow"},
	}}
	startedQ2 := make(chan struct{})
	exec := func(ctx context.Context, task Task) Result {
		if task.ID == "q1" {
			return Result{Status: "ok", Output: "done"}
		}
		close(startedQ2)
		<-ctx.Done()
		return Result{Status: "failed", Error: ctx.Err().Error()}
	}
	s, err := NewScheduler(plan, exec, Options{Concurrency: 2, FailurePolicy: PolicyContinue})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan Summary, 1)
	go func() {
		sum, _ := s.Run(ctx)
		done <- sum
	}()
	waitState(t, s, "q1", StateCompleted)
	select {
	case <-startedQ2:
	case <-time.After(time.Second):
		t.Fatal("q2 never started")
	}
	cancel()
	sum := <-done
	if sum.Status != "canceled" {
		t.Errorf("status = %s, want canceled", sum.Status)
	}
	if e, _ := s.Board().Get("q2"); e.State != StateCanceled {
		t.Errorf("q2 = %+v, want canceled", e)
	}
	e, _ := s.Board().Get("q1")
	if e.State != StateCompensated || e.Compensation != "noop" {
		t.Errorf("q1 = %+v, want compensated with a noop (no compensation registered)", e)
	}
	if strings.Join(sum.Compensated, ",") != "q1" {
		t.Errorf("compensated = %v, want q1", sum.Compensated)
	}
}

func TestSchedulerInvalidPlanAndPanic(t *testing.T) {
	cycle := Plan{Name: "cycle", Tasks: []Task{
		{ID: "a", Objective: "x", DependsOn: []string{"b"}},
		{ID: "b", Objective: "y", DependsOn: []string{"a"}},
	}}
	if _, err := NewScheduler(cycle, nil, Options{}); err == nil || !strings.Contains(err.Error(), "dependency cycle") {
		t.Errorf("cycle plan: err = %v", err)
	}
	if _, err := NewScheduler(Plan{Name: "p", Tasks: []Task{{ID: "a", Objective: "x"}}}, nil, Options{FailurePolicy: "chaos"}); err == nil {
		t.Errorf("unknown policy accepted: %v", err)
	}
	s, err := NewScheduler(Plan{Name: "panic", Tasks: []Task{{ID: "a", Objective: "x"}}}, func(ctx context.Context, task Task) Result {
		panic("boom")
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != "failed" {
		t.Errorf("status = %s, want failed", sum.Status)
	}
	if e, _ := s.Board().Get("a"); e.State != StateFailed || !strings.Contains(e.Error, "executor panic: boom") {
		t.Errorf("entry = %+v, want failed with the panic", e)
	}
}
