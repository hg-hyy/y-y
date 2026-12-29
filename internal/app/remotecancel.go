package app

import (
	"context"
	"errors"

	"yy/internal/remote"
)

// rememberTurn records which chat a remote turn runs in, so yy_cancel can
// find it without the phone naming the chat.
func (h *appRemoteHost) rememberTurn(turnID string, convID int) {
	if turnID == "" {
		return
	}
	h.mu.Lock()
	if h.turns == nil {
		h.turns = map[string]int{}
	}
	if len(h.turns) > 512 {
		h.turns = map[string]int{}
	}
	h.turns[turnID] = convID
	h.mu.Unlock()
}

func (h *appRemoteHost) forgetTurn(turnID string) {
	h.mu.Lock()
	delete(h.turns, turnID)
	h.mu.Unlock()
}

// Cancel stops the remote turn turnID: a queued prompt leaves the chat's
// remote slot and ends with a canceled turn_done, a running turn is stopped
// through the chat's own cancel so its goroutine ends the stream. A turn
// that already ended (or never ran here) reports false without error.
func (h *appRemoteHost) Cancel(_ context.Context, turnID string) (bool, error) {
	if turnID == "" {
		return false, errors.New("turn_id is required")
	}
	h.mu.Lock()
	convID, ok := h.turns[turnID]
	h.mu.Unlock()
	if !ok {
		return false, nil
	}
	a := h.a
	stopped := false
	a.onUI(func() {
		var c *conversation
		for _, cv := range a.convs.Peek() {
			if cv != nil && cv.id == convID {
				c = cv
				break
			}
		}
		if c == nil || c.deleted {
			return
		}
		if q := a.remoteQueued[c.id]; q != nil && q.turn == turnID {
			delete(a.remoteQueued, c.id)
			q.io.Publish(remote.Event{Type: remote.EventTurnDone, Canceled: true})
			stopped = true
			return
		}
		if a.remoteTurns[c.id] == turnID {
			a.cancelRun(c.id)
			stopped = true
		}
	})
	if stopped {
		h.forgetTurn(turnID)
	}
	return stopped, nil
}
