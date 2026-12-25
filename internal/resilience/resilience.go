// Package resilience guards tool calls against transient failures and
// duplicate side effects: read-only calls are retried with backoff, a tool
// whose transient failures repeat is broken off for a cooldown, and
// side-effecting calls are written to a call-id ledger before they run so a
// repeated call id never runs them twice.
package resilience

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"time"
)

// Policy tunes retries, the breaker and the waits between attempts. The zero
// value uses DefaultBackoff, DefaultThreshold and DefaultCooldown with the
// real clock; Normalize fills the zero fields in.
type Policy struct {
	// Backoff is the base wait before each retry of a read-only call; the
	// default is 1s, 5s, 30s, so a call is tried once and retried at most
	// three times. Each actual wait is Jitter-scaled to 80%–120% of its
	// step.
	Backoff []time.Duration
	// Threshold is how many consecutive transient failures of one tool open
	// its breaker; the default is 3.
	Threshold int
	// Cooldown is how long the breaker stays open; the default is 60s.
	Cooldown time.Duration
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Sleep waits between retries; nil means a context-aware timer.
	Sleep func(context.Context, time.Duration) error
	// Rand returns a value in [0, 1) that picks the jitter of each wait; nil
	// means rand.Float64.
	Rand func() float64
	// DedupeWindow is how long an outcome of the same tool with the same
	// argument digest counts as a suspected duplicate when the call comes
	// back under a new call id; zero uses DefaultDedupeWindow, negative
	// turns the digest index off.
	DedupeWindow time.Duration
}

// Default retry, breaker and duplicate-detection settings.
const (
	DefaultThreshold    = 3
	DefaultCooldown     = 60 * time.Second
	DefaultDedupeWindow = 10 * time.Minute
)

// DefaultBackoff is the wait before the first, second and third retry.
var DefaultBackoff = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second}

// Normalize returns p with every unset field replaced by its default.
func (p Policy) Normalize() Policy {
	if len(p.Backoff) == 0 {
		p.Backoff = DefaultBackoff
	}
	if p.Threshold <= 0 {
		p.Threshold = DefaultThreshold
	}
	if p.Cooldown <= 0 {
		p.Cooldown = DefaultCooldown
	}
	if p.Now == nil {
		p.Now = time.Now
	}
	if p.Sleep == nil {
		p.Sleep = sleepCtx
	}
	if p.Rand == nil {
		p.Rand = rand.Float64
	}
	if p.DedupeWindow == 0 {
		p.DedupeWindow = DefaultDedupeWindow
	}
	return p
}

// Jitter returns a wait scaled from d by a random factor in [0.8, 1.2]: r in
// [0, 1) picks the factor. Retries from parallel sessions spread out instead
// of lining up on the same instant, and a wait never drops below 80% of the
// backoff step.
func Jitter(d time.Duration, r float64) time.Duration {
	if d <= 0 {
		return d
	}
	if r < 0 {
		r = 0
	}
	if r > 1 {
		r = 1
	}
	return time.Duration(float64(d) * (0.8 + 0.4*r))
}

// Wait returns the jittered wait before a retry whose backoff step is d,
// using the policy's Rand (rand.Float64 when unset).
func (p Policy) Wait(d time.Duration) time.Duration {
	r := p.Rand
	if r == nil {
		return Jitter(d, rand.Float64())
	}
	return Jitter(d, r())
}

// sleepCtx waits d, returning early when ctx ends.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Digest is a short stable hash of a call's arguments, so the ledger and the
// dead-letter file do not keep file contents or secrets in clear text.
func Digest(argsJSON string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(argsJSON)))
	return hex.EncodeToString(sum[:8])
}

// ReadOnly reports whether a tool call only reads, the calls that may be
// retried after a transient failure. Unknown tools (MCP tools, say) count as
// side-effecting, the safe default.
func ReadOnly(name, argsJSON string) bool {
	switch strings.TrimSpace(name) {
	case "read_file", "rg", "calculate", "now", "open_artifact", "fetch_url", "web_search",
		"browser_snapshot", "browser_screenshot", "desktop_screenshot",
		"desktop_windows", "memory_list", "memory_read", "memory_search":
		return true
	case "ssh_file":
		var in struct {
			Op string `json:"op"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &in); err != nil {
			return false
		}
		switch strings.ToLower(strings.TrimSpace(in.Op)) {
		case "", "read", "list":
			return true
		}
	}
	return false
}

// transientNeedles are the error texts that usually mean "try again later":
// network blips, timeouts and 5xx/429 answers. A refused connection is left
// out on purpose: nothing is listening there, so retrying only wastes the
// turn's time.
var transientNeedles = []string{
	"i/o timeout", "context deadline exceeded", "timed out", "timeout",
	"connection reset", "connection aborted", "connection closed",
	"broken pipe", "unexpected eof", "eof",
	"temporary failure", "temporarily unavailable", "try again",
	"rate limit", "too many requests", "429",
	"500 internal server error", "502 bad gateway", "503 service unavailable",
	"504 gateway timeout", "service unavailable", "bad gateway", "gateway timeout",
	"answered 5", "http 5", "status 5", " 500", " 502", " 503", " 504", " 429",
	"no such host", "network is unreachable", "server misbehaving",
	"tls handshake timeout", "overloaded",
}

// Transient reports whether a tool result or error text describes a failure
// worth retrying. Ordinary errors (a missing file, a bad argument, a non-zero
// exit code) are not transient.
func Transient(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	t := strings.ToLower(text)
	for _, n := range transientNeedles {
		if strings.Contains(t, n) {
			return true
		}
	}
	return false
}
