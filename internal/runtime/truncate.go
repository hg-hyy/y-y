package runtime

import (
	"context"
	"sync"
	"time"
)

// TruncatedToolReceipt is the fixed result a tool call receives when the
// model's response was cut off by the output token limit (finish=length):
// the arguments may be incomplete, so the call is not run and the model is
// told to split the work and send it again.
const TruncatedToolReceipt = "[truncated] code=OutputTruncated retryable=yes: the response hit the output token limit, so this call was not run; split the work into smaller calls and send them again."

const (
	// maxPendingCalls caps the pending table of streamed call ids.
	maxPendingCalls = 64
	// pendingTTL is how long a pending or marked call id is kept.
	pendingTTL = 2 * time.Minute
	// maxTruncatedResponses is how many length-cut responses one turn
	// tolerates before the refused calls stop the tool loop.
	maxTruncatedResponses = 3
)

// TruncationGuard is one turn's record of output-limit truncation: the call
// ids streamed in a response, the ones marked by a final finish=length, and
// how many tool calls really ran. The provider hook fills the pending table
// and marks a truncated response; the function hook refuses the marked calls
// with TruncatedToolReceipt; the core reads Executed to decide whether a
// cut-off turn is continued.
type TruncationGuard struct {
	mu        sync.Mutex
	truncated bool                 // the current response ended with length
	counted   bool                 // this response already counted as truncated
	responses int                  // truncated responses seen this turn
	executed  int                  // tool calls that reached the tool pipeline
	blocked   int                  // calls refused for truncation
	pending   map[string]time.Time // call ids streamed in the current response
	cut       map[string]time.Time // call ids of a truncated response
	now       func() time.Time
}

// NewTruncationGuard returns an empty guard for one turn.
func NewTruncationGuard() *TruncationGuard {
	return &TruncationGuard{
		pending: map[string]time.Time{},
		cut:     map[string]time.Time{},
		now:     time.Now,
	}
}

// truncationKey carries the turn's truncation guard through the run context.
type truncationKey struct{}

// WithTruncationGuard attaches the turn's guard to the run context.
func WithTruncationGuard(ctx context.Context, g *TruncationGuard) context.Context {
	return context.WithValue(ctx, truncationKey{}, g)
}

// TruncationGuardFrom returns the turn's guard, nil outside a core turn.
func TruncationGuardFrom(ctx context.Context) *TruncationGuard {
	g, _ := ctx.Value(truncationKey{}).(*TruncationGuard)
	return g
}

func (g *TruncationGuard) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

// pruneLocked drops the expired call ids from both tables.
func (g *TruncationGuard) pruneLocked(now time.Time) {
	for id, exp := range g.pending {
		if !now.Before(exp) {
			delete(g.pending, id)
		}
	}
	for id, exp := range g.cut {
		if !now.Before(exp) {
			delete(g.cut, id)
		}
	}
}

// BeginResponse starts a new provider response: the truncation mark and the
// pending table are cleared, while call ids already marked stay refused until
// their TTL (an approval round invokes the calls without a new response).
func (g *TruncationGuard) BeginResponse() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneLocked(g.clock())
	g.truncated = false
	g.counted = false
	g.pending = map[string]time.Time{}
}

// Pending records a call id streamed in the current response, keeping at
// most maxPendingCalls entries.
func (g *TruncationGuard) Pending(callID string) {
	if callID == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.clock()
	g.pruneLocked(now)
	if _, ok := g.pending[callID]; !ok && len(g.pending) >= maxPendingCalls {
		oldest, exp := "", time.Time{}
		for id, e := range g.pending {
			if oldest == "" || e.Before(exp) {
				oldest, exp = id, e
			}
		}
		delete(g.pending, oldest)
	}
	g.pending[callID] = now.Add(pendingTTL)
}

// MarkTruncated records that the response hit the output token limit: every
// call id pending for it is marked cut, so its calls are refused.
func (g *TruncationGuard) MarkTruncated() {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.clock()
	g.truncated = true
	if !g.counted {
		g.counted = true
		g.responses++
	}
	for id := range g.pending {
		g.cut[id] = now.Add(pendingTTL)
		delete(g.pending, id)
	}
}

// TruncatedResponse reports whether the latest provider response ended with
// finish=length.
func (g *TruncationGuard) TruncatedResponse() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.truncated
}

// BlockedCall reports whether callID arrived in a response marked truncated.
func (g *TruncationGuard) BlockedCall(callID string) bool {
	if callID == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneLocked(g.clock())
	_, ok := g.cut[callID]
	return ok
}

// NoteBlocked counts a call refused for truncation.
func (g *TruncationGuard) NoteBlocked() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.blocked++
}

// NoteExecuted counts a tool call that reached the tool pipeline.
func (g *TruncationGuard) NoteExecuted() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.executed++
}

// Executed returns how many tool calls reached the tool pipeline this turn.
func (g *TruncationGuard) Executed() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.executed
}

// Blocked returns how many calls were refused for truncation this turn.
func (g *TruncationGuard) Blocked() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.blocked
}

// TruncatedResponses returns how many responses ended with length this turn.
func (g *TruncationGuard) TruncatedResponses() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.responses
}

// StopLoop reports whether this turn has seen enough truncated responses
// that the refused calls should end the tool loop instead of asking the model
// again.
func (g *TruncationGuard) StopLoop() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.responses >= maxTruncatedResponses
}
