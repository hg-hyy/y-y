package remote

import (
	"context"
	"sync"
	"time"
)

// approvalOutcome is one remote vote on a pending approval.
type approvalOutcome struct {
	allow    bool
	answered bool
	by       string
}

type pendingApproval struct {
	id, turn, device string
	ch               chan approvalOutcome
}

type questionOutcome struct {
	answer   string
	answered bool
}

type pendingQuestion struct {
	id, turn, device string
	ch               chan questionOutcome
}

// waiter holds the pending approvals and questions of all turns. At most one
// of each is open per turn.
type waiter struct {
	mu sync.Mutex
	ap map[string]*pendingApproval
	qs map[string]*pendingQuestion
}

func newWaiter() *waiter {
	return &waiter{ap: map[string]*pendingApproval{}, qs: map[string]*pendingQuestion{}}
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

// AskApproval publishes approval_request and blocks until the device answers
// or ctx ends (the desktop answering first cancels ctx via CloseApproval, so
// answered is false then and the answer event was already published).
func (t *turnIO) AskApproval(ctx context.Context, req ApprovalRequest) (allow, answered bool) {
	return t.s.askApproval(ctx, t, req)
}

// CloseApproval resolves this turn's pending approval on behalf of the
// desktop dialog.
func (t *turnIO) CloseApproval(allow bool, by string) {
	t.mu.Lock()
	id := t.approvalID
	t.mu.Unlock()
	if id != "" {
		_ = t.s.resolveApproval(id, allow, by, "")
	}
}

// AskQuestion publishes ask_user_request and blocks until a device answers
// or ctx ends.
func (t *turnIO) AskQuestion(ctx context.Context, req QuestionRequest) (string, bool) {
	return t.s.askQuestion(ctx, t, req)
}

// CloseQuestion resolves this turn's pending question on behalf of the
// desktop dialog.
func (t *turnIO) CloseQuestion(answer, by string) {
	t.mu.Lock()
	id := t.askID
	t.mu.Unlock()
	if id != "" {
		_ = t.s.resolveQuestion(id, answer, by, "")
	}
}

// Timeout is the configured approval/question timeout (0 = wait forever).
func (t *turnIO) Timeout() time.Duration { return t.s.opts.ApprovalTimeout }

func (s *Server) askApproval(ctx context.Context, io *turnIO, req ApprovalRequest) (bool, bool) {
	p := &pendingApproval{id: "ap_" + randomHex(4), turn: io.turn, device: io.device, ch: make(chan approvalOutcome, 1)}
	s.wait.mu.Lock()
	s.wait.ap[p.id] = p
	s.wait.mu.Unlock()
	io.mu.Lock()
	io.approvalID = p.id
	io.mu.Unlock()
	ev := Event{Type: EventApprovalRequest, ApprovalID: p.id, Tool: req.Tool, Summary: req.Summary, Impact: req.Impact}
	expires := s.opts.ApprovalTimeout
	if expires > 0 {
		ev.ExpiresIn = int(expires / time.Second)
	}
	s.hub.publish(io.turn, ev)
	var timer <-chan time.Time
	if expires > 0 {
		tm := time.NewTimer(expires)
		defer tm.Stop()
		timer = tm.C
	}
	defer s.dropApproval(p.id)
	select {
	case out := <-p.ch:
		return out.allow, out.answered
	case <-ctx.Done():
		return false, false
	case <-timer:
		s.hub.publish(io.turn, Event{Type: EventApprovalAnswer, ApprovalID: p.id, Answer: "deny", By: "timeout", At: nowRFC3339()})
		return false, false
	}
}

func (s *Server) dropApproval(id string) {
	s.wait.mu.Lock()
	delete(s.wait.ap, id)
	s.wait.mu.Unlock()
}

// resolveApproval delivers one vote. by is the answering device's id; an
// empty by with actor "desktop" marks the desktop dialog's answer. When
// deviceID is non-empty it must match the device the approval belongs to.
func (s *Server) resolveApproval(id string, allow bool, by, deviceID string) error {
	s.wait.mu.Lock()
	p, ok := s.wait.ap[id]
	if !ok {
		s.wait.mu.Unlock()
		return ErrNotFound
	}
	if deviceID != "" && p.device != "" && p.device != deviceID {
		s.wait.mu.Unlock()
		return ErrForbidden
	}
	delete(s.wait.ap, id)
	s.wait.mu.Unlock()
	answer := "deny"
	if allow {
		answer = "allow"
	}
	who := by
	if who == "" {
		who = "device:" + deviceID
	}
	s.hub.publish(p.turn, Event{Type: EventApprovalAnswer, ApprovalID: id, Answer: answer, By: who, At: nowRFC3339()})
	select {
	case p.ch <- approvalOutcome{allow: allow, answered: true, by: who}:
	default:
	}
	return nil
}

func (s *Server) askQuestion(ctx context.Context, io *turnIO, req QuestionRequest) (string, bool) {
	p := &pendingQuestion{id: "q_" + randomHex(4), turn: io.turn, device: io.device, ch: make(chan questionOutcome, 1)}
	s.wait.mu.Lock()
	s.wait.qs[p.id] = p
	s.wait.mu.Unlock()
	io.mu.Lock()
	io.askID = p.id
	io.mu.Unlock()
	s.hub.publish(io.turn, Event{Type: EventAskUser, AskID: p.id, Question: req.Question, Options: req.Options, Multi: req.Multi})
	var timer <-chan time.Time
	if expires := s.opts.ApprovalTimeout; expires > 0 {
		tm := time.NewTimer(expires)
		defer tm.Stop()
		timer = tm.C
	}
	defer func() {
		s.wait.mu.Lock()
		delete(s.wait.qs, p.id)
		s.wait.mu.Unlock()
	}()
	select {
	case out := <-p.ch:
		return out.answer, out.answered
	case <-ctx.Done():
		return "", false
	case <-timer:
		s.hub.publish(io.turn, Event{Type: EventAskUserAnswer, AskID: p.id, Answer: "", By: "timeout", At: nowRFC3339()})
		return "", false
	}
}

func (s *Server) resolveQuestion(id, answer, by, deviceID string) error {
	s.wait.mu.Lock()
	p, ok := s.wait.qs[id]
	if !ok {
		s.wait.mu.Unlock()
		return ErrNotFound
	}
	if deviceID != "" && p.device != "" && p.device != deviceID {
		s.wait.mu.Unlock()
		return ErrForbidden
	}
	delete(s.wait.qs, id)
	s.wait.mu.Unlock()
	who := by
	if who == "" {
		who = "device:" + deviceID
	}
	s.hub.publish(p.turn, Event{Type: EventAskUserAnswer, AskID: id, Answer: answer, By: who, At: nowRFC3339()})
	select {
	case p.ch <- questionOutcome{answer: answer, answered: true}:
	default:
	}
	return nil
}

// AskApproval asks for an approval on turnID on behalf of deviceID outside a
// running turn (tests and tools): it publishes approval_request, waits for
// yy_approve or the configured timeout, and returns allow=false,
// answered=false on timeout or cancellation.
func (s *Server) AskApproval(ctx context.Context, turnID, deviceID string, req ApprovalRequest) (allow, answered bool) {
	io := &turnIO{s: s, turn: turnID, device: deviceID}
	return io.AskApproval(ctx, req)
}
