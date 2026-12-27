package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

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
