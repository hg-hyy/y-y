package remote

import (
	"context"
	"encoding/json"
	"errors"
)

// toolCancel stops the turn turnID (or the chat's latest turn when only
// sessionID is given) on behalf of deviceID. Only the device that started
// the turn may stop it; stopping a turn that already ended is not an error,
// and a turn no device started (a desktop local turn) is forbidden.
func (s *Server) toolCancel(ctx context.Context, deviceID, turnID, sessionID string) (string, error) {
	if turnID == "" && sessionID == "" {
		return "", errors.New("turn_id or session_id is required")
	}
	if turnID == "" {
		latest, ok := s.hub.latestTurn(sessionID)
		if !ok {
			return `{"ok":true,"canceled":false}`, nil
		}
		turnID = latest
	}
	owner, known := s.hub.ownerOf(turnID)
	if !known {
		return "", errors.New("unknown turn")
	}
	if owner == "" || owner != deviceID {
		return "", ErrForbidden
	}
	if s.hub.isDone(turnID) {
		return `{"ok":true,"canceled":false}`, nil
	}
	// Pending approvals and questions of the turn stop being answerable
	// before the host is asked to stop: a late yy_approve or yy_answer gets
	// "not found", and an answer event (deny / canceled) closes their cards.
	s.cancelWaiters(turnID)
	canceled := false
	if s.opts.Host != nil {
		ok, err := s.opts.Host.Cancel(ctx, turnID)
		if err != nil {
			return "", err
		}
		canceled = ok
	}
	out, _ := json.Marshal(map[string]any{"ok": true, "canceled": canceled})
	return string(out), nil
}

// cancelWaiters invalidates the pending approval and question of turnID:
// they leave the waiter table so no device can answer them any more, and an
// answer event closes their cards on the clients.
func (s *Server) cancelWaiters(turnID string) {
	s.wait.mu.Lock()
	var aps []*pendingApproval
	var qs []*pendingQuestion
	for id, p := range s.wait.ap {
		if p.turn == turnID {
			delete(s.wait.ap, id)
			aps = append(aps, p)
		}
	}
	for id, q := range s.wait.qs {
		if q.turn == turnID {
			delete(s.wait.qs, id)
			qs = append(qs, q)
		}
	}
	s.wait.mu.Unlock()
	for _, p := range aps {
		s.hub.publish(p.turn, Event{Type: EventApprovalAnswer, ApprovalID: p.id, Answer: "deny", By: "canceled", At: nowRFC3339()})
		select {
		case p.ch <- approvalOutcome{allow: false, answered: false, by: "canceled"}:
		default:
		}
	}
	for _, q := range qs {
		s.hub.publish(q.turn, Event{Type: EventAskUserAnswer, AskID: q.id, Answer: "", By: "canceled", At: nowRFC3339()})
		select {
		case q.ch <- questionOutcome{answered: false}:
		default:
		}
	}
}
