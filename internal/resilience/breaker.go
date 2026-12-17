package resilience

import (
	"sync"
	"time"
)

// Breaker stops calling a tool that keeps failing transiently: after
// Threshold consecutive transient failures it opens for Cooldown, and calls
// during that time fail fast. Once the cooldown is over one trial call is
// allowed; a failure reopens it at once, a success clears it.
type Breaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	tools     map[string]*breakerState
}

type breakerState struct {
	fails     int
	openUntil time.Time
}

// NewBreaker makes a breaker; zero values use DefaultThreshold and
// DefaultCooldown.
func NewBreaker(threshold int, cooldown time.Duration) *Breaker {
	if threshold <= 0 {
		threshold = DefaultThreshold
	}
	if cooldown <= 0 {
		cooldown = DefaultCooldown
	}
	return &Breaker{threshold: threshold, cooldown: cooldown, tools: map[string]*breakerState{}}
}

// Allow reports whether a tool may be called now. When it may not, wait is
// how long is left of the cooldown.
func (b *Breaker) Allow(tool string, now time.Time) (ok bool, wait time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.tools[tool]
	if st == nil || st.openUntil.IsZero() {
		return true, 0
	}
	if now.Before(st.openUntil) {
		return false, st.openUntil.Sub(now)
	}
	// The cooldown is over: allow one trial call; one more failure reopens.
	st.openUntil = time.Time{}
	st.fails = b.threshold - 1
	if st.fails < 0 {
		st.fails = 0
	}
	return true, 0
}

// Fail records one transient failure of a tool. It reports whether this
// failure opened the breaker.
func (b *Breaker) Fail(tool string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.tools[tool]
	if st == nil {
		st = &breakerState{}
		b.tools[tool] = st
	}
	st.fails++
	if st.fails >= b.threshold {
		st.openUntil = now.Add(b.cooldown)
		return true
	}
	return false
}

// Succeed clears a tool's failure streak.
func (b *Breaker) Succeed(tool string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.tools, tool)
}

// Open reports whether a tool's breaker is open now, and for how long.
func (b *Breaker) Open(tool string, now time.Time) (open bool, wait time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.tools[tool]
	if st == nil || st.openUntil.IsZero() || !now.Before(st.openUntil) {
		return false, 0
	}
	return true, st.openUntil.Sub(now)
}
