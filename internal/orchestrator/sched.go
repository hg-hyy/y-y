package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Failure policies of a plan.
const (
	// PolicyContinue keeps going when a task fails: the other branches still
	// finish and the summary reports a partial result (fan-out research).
	PolicyContinue = "continue"
	// PolicyAbort stops the plan on the first failed task, cancels the rest
	// and compensates the tasks that already completed (saga).
	PolicyAbort = "abort"
)

// compensationTimeout bounds the whole unwind of a plan.
const compensationTimeout = 30 * time.Second

// Result is what an executor returns for one task attempt.
type Result struct {
	// Status is "ok", "failed" or "canceled" (empty means "ok").
	Status string
	// Output is the task's result text (the report, for a research task).
	Output string
	// Error explains a failed or canceled result.
	Error string
	// Envelope is the task's structured result envelope as JSON, when it has
	// one; the board stores it beside the output.
	Envelope json.RawMessage
	// Usage is what the attempt cost.
	Usage Usage
	// ToolCalls is how many tool calls the attempt made.
	ToolCalls int
	// Evidence lists the references the attempt read.
	Evidence []string
	// Compensate undoes this task's side effects when a saga unwinds. It is
	// registered only for a completed task and must be idempotent.
	Compensate func(context.Context) error
}

// Executor runs one task attempt. The context carries the task contract
// (TaskFrom), the current span (SpanFrom) and the trace (TraceFrom).
type Executor func(ctx context.Context, task Task) Result

// Options tune a scheduler run.
type Options struct {
	// Concurrency bounds how many tasks run at once (0: 1).
	Concurrency int
	// FailurePolicy is PolicyContinue (default) or PolicyAbort.
	FailurePolicy string
	// Now is the clock (nil: time.Now).
	Now func() time.Time
	// TraceID names the trace (empty: generated).
	TraceID string
}

// Summary is the outcome of one plan run.
type Summary struct {
	Status             string      `json:"status"`
	Tasks              []TaskEntry `json:"tasks"`
	Events             []Event     `json:"events,omitempty"`
	Usage              Usage       `json:"usage"`
	Compensated        []string    `json:"compensated,omitempty"`
	CompensationErrors []string    `json:"compensation_errors,omitempty"`
}

// Scheduler runs a validated plan over its board: it tracks dependencies,
// dispatches ready tasks up to the concurrency bound, enforces deadlines,
// retries, output schemas and the failure policy, records every state
// change on the board, and unwinds completed tasks in reverse order when a
// saga is triggered (abort policy failure or an external cancel).
type Scheduler struct {
	plan        Plan
	exec        Executor
	board       *Board
	trace       *Trace
	concurrency int
	policy      string
	now         func() time.Time

	mu             sync.Mutex
	completedOrder []string
	compensations  map[string]func(context.Context) error
	taskSpans      map[string]*Span
	results        map[string]Result
}

// NewScheduler validates the plan and prepares the board and trace.
func NewScheduler(plan Plan, exec Executor, opts Options) (*Scheduler, error) {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	board, err := NewBoard(plan, now)
	if err != nil {
		return nil, err
	}
	conc := opts.Concurrency
	if conc <= 0 {
		conc = 1
	}
	policy := opts.FailurePolicy
	if policy == "" {
		policy = PolicyContinue
	}
	if policy != PolicyContinue && policy != PolicyAbort {
		return nil, fmt.Errorf("%w: unknown failure policy %q", ErrContract, policy)
	}
	if exec == nil {
		exec = func(context.Context, Task) Result {
			return Result{Status: "failed", Error: "no executor"}
		}
	}
	return &Scheduler{
		plan:          plan,
		exec:          exec,
		board:         board,
		trace:         NewTrace(opts.TraceID, now),
		concurrency:   conc,
		policy:        policy,
		now:           now,
		compensations: map[string]func(context.Context) error{},
		taskSpans:     map[string]*Span{},
		results:       map[string]Result{},
	}, nil
}

// Board returns the shared task table the run writes.
func (s *Scheduler) Board() *Board { return s.board }

// Trace returns the run's trace.
func (s *Scheduler) Trace() *Trace { return s.trace }

// Result returns the last result recorded for a task.
func (s *Scheduler) Result(id string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.results[id]
	return r, ok
}

// Run executes the plan to completion and returns the summary. It returns an
// error only when the plan itself is invalid; task failures are in the
// summary and on the board.
func (s *Scheduler) Run(ctx context.Context) (Summary, error) {
	if err := s.plan.Validate(); err != nil {
		return Summary{}, err
	}
	root := s.trace.Start(nil, "plan:"+s.plan.Name, "plan", "", "")
	runCtx := WithTrace(ctx, s.trace)
	runCtx = WithBoard(runCtx, s.board)
	runCtx, cancel := context.WithCancel(runCtx)
	defer cancel()

	launched := make(map[string]bool, len(s.plan.Tasks))
	completed := make(map[string]bool, len(s.plan.Tasks))
	doneCh := make(chan string, len(s.plan.Tasks))
	running := 0
	draining := false
	workerSeq := 0
	var drainOnce sync.Once
	drain := func() {
		drainOnce.Do(func() {
			draining = true
			cancel()
		})
	}

	for {
		if !draining && runCtx.Err() == nil {
			for _, t := range s.plan.Tasks {
				if launched[t.ID] || running >= s.concurrency {
					continue
				}
				if !depsCompleted(t, completed) {
					continue
				}
				launched[t.ID] = true
				running++
				workerSeq++
				worker := "worker-" + strconv.Itoa(workerSeq)
				go s.runTask(runCtx, root, t, worker, doneCh)
			}
		}
		if running == 0 {
			// Nothing is running. Any task not launched cannot start (its
			// dependency failed, or the run is draining); cancel it on the
			// board so the state machine records why.
			s.cancelUnlaunched(launched)
			break
		}
		if draining {
			id := <-doneCh
			running--
			s.noteFinished(id, completed, &drain)
			continue
		}
		select {
		case id := <-doneCh:
			running--
			s.noteFinished(id, completed, &drain)
		case <-runCtx.Done():
			drain()
			s.cancelUnlaunched(launched)
		}
	}

	summary := Summary{}
	if draining {
		summary.Compensated, summary.CompensationErrors = s.compensate(root)
	}
	summary.Tasks = s.board.Snapshot()
	summary.Events = s.board.Events()
	completedCount, failedCount := 0, 0
	allDone := len(summary.Tasks) > 0
	for _, e := range summary.Tasks {
		summary.Usage = summary.Usage.Add(e.Usage)
		switch e.State {
		case StateCompleted:
			completedCount++
		case StateFailed:
			failedCount++
			allDone = false
		default:
			allDone = false
		}
	}
	switch {
	case allDone:
		summary.Status = "ok"
	case s.policy == PolicyAbort && failedCount > 0:
		summary.Status = "failed"
	case completedCount > 0:
		summary.Status = "partial"
	case ctx.Err() != nil:
		summary.Status = "canceled"
	default:
		summary.Status = "failed"
	}
	s.trace.Finish(root, summary.Status, map[string]string{
		"tasks":     strconv.Itoa(len(s.plan.Tasks)),
		"completed": strconv.Itoa(completedCount),
	})
	return summary, nil
}

// noteFinished records one finished task in the completed set and triggers
// the abort drain when the policy says a failure stops the plan.
func (s *Scheduler) noteFinished(id string, completed map[string]bool, drain *func()) {
	e, ok := s.board.Get(id)
	if ok && e.State == StateCompleted {
		completed[id] = true
		return
	}
	if s.policy == PolicyAbort {
		(*drain)()
	}
}

// depsCompleted reports whether every dependency of t is in completed.
func depsCompleted(t Task, completed map[string]bool) bool {
	for _, dep := range t.DependsOn {
		if !completed[dep] {
			return false
		}
	}
	return true
}

// cancelUnlaunched moves every task that never started to Canceled.
func (s *Scheduler) cancelUnlaunched(launched map[string]bool) {
	for _, t := range s.plan.Tasks {
		if launched[t.ID] {
			continue
		}
		if e, ok := s.board.Get(t.ID); ok && e.State == StateCreated {
			_ = s.board.Update(t.ID, e.Version, func(e *TaskEntry) error {
				e.Error = "not started: dependency failed or run canceled"
				return nil
			})
			_ = s.board.Transition(t.ID, StateCanceled, e.Error)
		}
	}
}

// runTask runs one task through its attempts and leaves its final state on
// the board. It never panics out of the goroutine.
func (s *Scheduler) runTask(ctx context.Context, root *Span, t Task, worker string, doneCh chan<- string) {
	defer func() {
		if r := recover(); r != nil {
			_ = s.board.Transition(t.ID, StateFailed, fmt.Sprintf("panic: %v", r))
			doneCh <- t.ID
		}
	}()
	sp := s.trace.Start(root, "task:"+t.ID, "task", t.Role, t.ID)
	s.mu.Lock()
	s.taskSpans[t.ID] = sp
	s.mu.Unlock()
	attempts := 1 + t.Retries
	var res Result
	var canceled bool
	for attempt := 1; attempt <= attempts; attempt++ {
		if ctx.Err() != nil {
			canceled = true
			break
		}
		if attempt == 1 {
			_ = s.board.Transition(t.ID, StateQueued, "")
		} else {
			_ = s.board.Transition(t.ID, StateRetrying, fmt.Sprintf("attempt %d", attempt))
		}
		_ = s.board.Transition(t.ID, StateAssigned, worker)
		_ = s.board.Update(t.ID, s.version(t.ID), func(e *TaskEntry) error {
			e.Attempt = attempt
			e.Worker = worker
			return nil
		})
		tctx, tcancel := s.taskContext(ctx, t)
		tctx = WithTask(tctx, t)
		tctx = WithSpan(tctx, sp)
		_ = s.board.Transition(t.ID, StateRunning, "")
		res = safeExec(s.exec, tctx, t)
		tcancel()
		if ctx.Err() != nil {
			canceled = true
		}
		if res.Status == "" {
			res.Status = "ok"
		}
		if res.Status == "ok" {
			if err := validateOutput(t.OutputSchema, res); err != nil {
				res.Status = "failed"
				res.Error = err.Error()
			}
		}
		if res.Status == "ok" || res.Status == "canceled" || canceled {
			break
		}
		if attempt < attempts {
			s.trace.Finish(sp, "retrying", map[string]string{"attempt": strconv.Itoa(attempt), "error": shortText(res.Error)})
			sp = s.trace.Start(root, "task:"+t.ID+":attempt-"+strconv.Itoa(attempt+1), "task", t.Role, t.ID)
			s.mu.Lock()
			s.taskSpans[t.ID] = sp
			s.mu.Unlock()
		}
	}
	s.recordResult(t, res, canceled, sp)
	doneCh <- t.ID
}

// version returns the current version of a task entry (0 when missing).
func (s *Scheduler) version(id string) int {
	e, ok := s.board.Get(id)
	if !ok {
		return 0
	}
	return e.Version
}

// taskContext bounds one attempt by the task's deadline and budget timeout,
// whichever comes first.
func (s *Scheduler) taskContext(ctx context.Context, t Task) (context.Context, context.CancelFunc) {
	var deadline time.Time
	if !t.Deadline.IsZero() {
		deadline = t.Deadline
	}
	if timeout := t.Budget.Timeout(); timeout > 0 {
		d := s.now().Add(timeout)
		if deadline.IsZero() || d.Before(deadline) {
			deadline = d
		}
	}
	if deadline.IsZero() {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, deadline)
}

// safeExec calls the executor and turns a panic into a failed result.
func safeExec(exec Executor, ctx context.Context, t Task) (res Result) {
	defer func() {
		if r := recover(); r != nil {
			res = Result{Status: "failed", Error: fmt.Sprintf("executor panic: %v", r)}
		}
	}()
	return exec(ctx, t)
}

// recordResult writes a finished task's outcome to the board and finishes
// its span.
func (s *Scheduler) recordResult(t Task, res Result, canceled bool, sp *Span) {
	status := res.Status
	if status == "" {
		status = "ok"
	}
	if canceled {
		// The work was cut short by cancellation; whatever the executor
		// returned is not a completed task.
		status = "canceled"
		if res.Error == "" {
			res.Error = "canceled"
		}
	}
	switch status {
	case "ok":
		_ = s.board.Update(t.ID, s.version(t.ID), func(e *TaskEntry) error {
			e.Output = res.Output
			e.OutputValid = true
			e.Usage = res.Usage
			e.ToolCalls = res.ToolCalls
			e.Evidence = append([]string(nil), res.Evidence...)
			e.Envelope = append(json.RawMessage(nil), res.Envelope...)
			e.Error = ""
			return nil
		})
		_ = s.board.Transition(t.ID, StateCompleted, "")
		s.mu.Lock()
		s.completedOrder = append(s.completedOrder, t.ID)
		s.compensations[t.ID] = res.Compensate
		s.results[t.ID] = res
		s.mu.Unlock()
		s.trace.Finish(sp, "completed", spanAttrs(res))
	case "canceled":
		_ = s.board.Update(t.ID, s.version(t.ID), func(e *TaskEntry) error {
			e.Error = res.Error
			e.Usage = res.Usage
			e.ToolCalls = res.ToolCalls
			return nil
		})
		_ = s.board.Transition(t.ID, StateCanceled, res.Error)
		s.mu.Lock()
		s.results[t.ID] = res
		s.mu.Unlock()
		s.trace.Finish(sp, "canceled", spanAttrs(res))
	default:
		_ = s.board.Update(t.ID, s.version(t.ID), func(e *TaskEntry) error {
			e.Error = res.Error
			e.Usage = res.Usage
			e.ToolCalls = res.ToolCalls
			return nil
		})
		_ = s.board.Transition(t.ID, StateFailed, res.Error)
		s.mu.Lock()
		s.results[t.ID] = res
		s.mu.Unlock()
		s.trace.Finish(sp, "failed", spanAttrs(res))
	}
}

// spanAttrs summarizes a task result on its span.
func spanAttrs(res Result) map[string]string {
	attrs := map[string]string{}
	if res.ToolCalls > 0 {
		attrs["tool_calls"] = strconv.Itoa(res.ToolCalls)
	}
	if !res.Usage.IsZero() {
		attrs["input_tokens"] = strconv.FormatInt(res.Usage.InputTokens, 10)
		attrs["output_tokens"] = strconv.FormatInt(res.Usage.OutputTokens, 10)
	}
	if res.Error != "" {
		attrs["error"] = shortText(res.Error)
	}
	return attrs
}

// shortText bounds an attribute value so a span line stays small.
func shortText(s string) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 200 {
		return string([]rune(s)[:200]) + "…"
	}
	return s
}
