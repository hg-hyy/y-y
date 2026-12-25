package approval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"time"
)

// GrantTTL is how long the person's answer stays valid for the call it was
// given for. The approved call normally runs at once; the window only bounds
// how long an approval could be replayed before it expires.
var GrantTTL = 2 * time.Minute

// grantPendingTTL bounds how long a surfaced call may wait for the person's
// answer before its slot is forgotten. It is longer than the dialog timeout,
// so a pending slot is never dropped while the dialog is still open.
const grantPendingTTL = 15 * time.Minute

// Reasons a surfaced call is refused before it runs.
var (
	ErrGrantPending  = errors.New("the call is still waiting for the person's answer")
	ErrGrantDenied   = errors.New("the person did not allow this call")
	ErrGrantExpired  = errors.New("the approval for this call expired before the call ran")
	ErrGrantMismatch = errors.New("the approval was given for a different call: the tool or its arguments changed")
	ErrGrantUsed     = errors.New("the approval for this call was already used once")
)

type grantState int

const (
	grantPending grantState = iota
	grantApproved
	grantDenied
	grantExpired
	grantUsed
)

// grantEntry is the approval state of one call the dialog asked about.
type grantEntry struct {
	tool    string
	hash    string
	state   grantState
	created time.Time
	expires time.Time
}

// Grants keeps the approval state of the calls surfaced to the person in one
// turn. A call the dialog asked about may only run with an approval given for
// that exact call (tool and arguments), before it expires and at most once.
// Calls the mode or a remembered rule allowed on its own have no entry and
// pass straight through.
type Grants struct {
	mu      sync.Mutex
	entries map[string]*grantEntry
	now     func() time.Time
}

// NewGrants returns an empty approval table for one turn.
func NewGrants() *Grants {
	return &Grants{entries: map[string]*grantEntry{}, now: time.Now}
}

// WithGrants returns ctx carrying the turn's approval grants. The approval
// bridge records each dialog answer in them and the guard consumes them
// before a surfaced tool runs.
func WithGrants(ctx context.Context, g *Grants) context.Context {
	if g == nil {
		return ctx
	}
	return context.WithValue(ctx, grantsKey{}, g)
}

// GrantsFrom returns the approval grants carried by ctx, or nil.
func GrantsFrom(ctx context.Context) *Grants {
	g, _ := ctx.Value(grantsKey{}).(*Grants)
	return g
}

type grantsKey struct{}

func (g *Grants) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

func (g *Grants) pruneLocked(now time.Time) {
	for id, e := range g.entries {
		if e.state == grantPending {
			if now.Sub(e.created) > grantPendingTTL {
				delete(g.entries, id)
			}
			continue
		}
		// Keep tombstones for one more validity window so a replay is
		// reported as expired or used instead of looking like a call that
		// never needed approval.
		if !e.expires.IsZero() && now.Sub(e.expires) > GrantTTL {
			delete(g.entries, id)
		}
	}
}

// ArgsHash returns the SHA-256 hex digest that binds an approval to one call:
// the tool name and its arguments. JSON arguments are re-encoded with sorted
// keys and no insignificant whitespace, so the same call hashes the same
// however the model formatted it; arguments that are not one JSON value are
// hashed as written.
func ArgsHash(name, argsJSON string) string {
	h := sha256.New()
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write([]byte(canonicalArgs(argsJSON)))
	return hex.EncodeToString(h.Sum(nil))
}

func canonicalArgs(argsJSON string) string {
	dec := json.NewDecoder(strings.NewReader(argsJSON))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return argsJSON
	}
	var tail any
	if err := dec.Decode(&tail); err != io.EOF {
		return argsJSON
	}
	b, err := json.Marshal(v)
	if err != nil {
		return argsJSON
	}
	return string(b)
}

// Begin records a call that is being put to the person and returns the
// call's argument hash, which the approval log records. A new call with the
// same ID replaces any earlier entry.
func (g *Grants) Begin(call Call) string {
	hash := ArgsHash(call.Name, call.Arguments)
	if g == nil {
		return hash
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.entries == nil {
		g.entries = map[string]*grantEntry{}
	}
	now := g.clock()
	g.pruneLocked(now)
	g.entries[call.CallID] = &grantEntry{tool: call.Name, hash: hash, state: grantPending, created: now}
	return hash
}

// Approve marks the call allowed and starts its short validity window. It
// reports false when the call was never put to the person with these exact
// arguments, so the bridge can fail closed instead of approving an unbound
// call.
func (g *Grants) Approve(call Call) bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	e, ok := g.entries[call.CallID]
	if !ok || e.state != grantPending {
		return false
	}
	if e.tool != call.Name || e.hash != ArgsHash(call.Name, call.Arguments) {
		return false
	}
	e.state = grantApproved
	e.expires = g.clock().Add(GrantTTL)
	return true
}

// Release records that the person did not allow the call (denied, dismissed
// or expired), so a later attempt to run it is refused rather than treated
// as a call that never needed approval.
func (g *Grants) Release(call Call) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if e, ok := g.entries[call.CallID]; ok && e.state == grantPending {
		e.state = grantDenied
		e.expires = g.clock().Add(GrantTTL)
	}
}

// ConsumeApproved verifies the approval for call and uses it up, reporting
// whether the person explicitly approved this call in the dialog. A call
// with no entry was not surfaced to the person (the mode or a rule allowed
// it): it passes and reports false. An entry must be approved, for this
// exact tool and arguments, not expired and not used before; any mismatch
// burns the entry so it cannot be probed or replayed.
func (g *Grants) ConsumeApproved(call Call) (bool, error) {
	if g == nil {
		return false, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.clock()
	g.pruneLocked(now)
	e, ok := g.entries[call.CallID]
	if !ok {
		return false, nil
	}
	switch e.state {
	case grantPending:
		return false, ErrGrantPending
	case grantDenied:
		return false, ErrGrantDenied
	case grantExpired:
		return false, ErrGrantExpired
	case grantUsed:
		return false, ErrGrantUsed
	}
	if !now.Before(e.expires) {
		e.state = grantExpired
		return false, ErrGrantExpired
	}
	if e.tool != call.Name || e.hash != ArgsHash(call.Name, call.Arguments) {
		e.state = grantDenied
		return false, ErrGrantMismatch
	}
	e.state = grantUsed
	return true, nil
}

// Consume verifies the approval for call and uses it up. A call with no
// entry was not surfaced to the person (the mode or a rule allowed it) and
// passes. An entry must be approved, for this exact tool and arguments, not
// expired and not used before; any mismatch burns the entry so it cannot be
// probed or replayed.
func (g *Grants) Consume(call Call) error {
	_, err := g.ConsumeApproved(call)
	return err
}

// personApprovalKey carries whether the person explicitly approved the call
// running under ctx in the approval dialog.
type personApprovalKey struct{}

// WithPersonApproval returns ctx marking whether the person explicitly
// approved the call in the dialog (the dialog asked about this exact call
// and they allowed it).
func WithPersonApproval(ctx context.Context, approved bool) context.Context {
	return context.WithValue(ctx, personApprovalKey{}, approved)
}

// PersonApproved reports whether the person explicitly approved the call
// running under ctx in the dialog. A call the mode or a remembered rule
// allowed on its own reports false.
func PersonApproved(ctx context.Context) bool {
	ok, _ := ctx.Value(personApprovalKey{}).(bool)
	return ok
}
