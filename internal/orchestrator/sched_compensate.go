package orchestrator

import (
	"context"
)

// compensate unwinds the completed tasks in reverse completion order: each
// completed task goes Completed -> Compensating -> Compensated (or
// CompensationFailed when its compensation errors). A task without a
// compensation function is a no-op and recorded as "noop".
func (s *Scheduler) compensate(root *Span) ([]string, []string) {
	s.mu.Lock()
	order := append([]string(nil), s.completedOrder...)
	comps := make(map[string]func(context.Context) error, len(s.compensations))
	for id, fn := range s.compensations {
		comps[id] = fn
	}
	spans := make(map[string]*Span, len(s.taskSpans))
	for id, sp := range s.taskSpans {
		spans[id] = sp
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), compensationTimeout)
	defer cancel()
	var compensated, errs []string
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		e, ok := s.board.Get(id)
		if !ok || e.State != StateCompleted {
			continue
		}
		sp := s.trace.Start(root, "compensate:"+id, "compensation", e.Role, id)
		if err := s.board.Transition(id, StateCompensating, "saga unwind"); err != nil {
			s.trace.Finish(sp, "failed", map[string]string{"error": shortText(err.Error())})
			errs = append(errs, id+": "+err.Error())
			continue
		}
		fn := comps[id]
		kind := "done"
		var cerr error
		if fn != nil {
			cerr = fn(ctx)
		} else {
			kind = "noop"
		}
		if cerr != nil {
			_ = s.board.Update(id, s.version(id), func(e *TaskEntry) error {
				e.Compensation = "failed: " + cerr.Error()
				return nil
			})
			_ = s.board.Transition(id, StateCompensationFailed, cerr.Error())
			s.trace.Finish(sp, "failed", map[string]string{"error": shortText(cerr.Error())})
			errs = append(errs, id+": "+cerr.Error())
			compensated = append(compensated, id)
			continue
		}
		_ = s.board.Update(id, s.version(id), func(e *TaskEntry) error {
			e.Compensation = kind
			return nil
		})
		_ = s.board.Transition(id, StateCompensated, kind)
		s.trace.Finish(sp, "completed", map[string]string{"compensation": kind})
		compensated = append(compensated, id)
	}
	return compensated, errs
}
