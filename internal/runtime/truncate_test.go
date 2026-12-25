package runtime

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestTruncationGuardPendingAndMark checks the guard's call-id tables: a
// streamed id is pending, a final length moves it to cut, and a new response
// clears the mark but keeps the cut id for an approval round.
func TestTruncationGuardPendingAndMark(t *testing.T) {
	g := NewTruncationGuard()
	now := time.Unix(1000, 0)
	g.now = func() time.Time { return now }
	g.BeginResponse()
	g.Pending("c1")
	if g.TruncatedResponse() || g.BlockedCall("c1") {
		t.Fatal("a pending call must not be blocked before length")
	}
	g.MarkTruncated()
	g.MarkTruncated() // the finish chunk and the terminal update both say length
	if !g.TruncatedResponse() || !g.BlockedCall("c1") {
		t.Fatal("a call pending at length must be marked cut")
	}
	if got := g.TruncatedResponses(); got != 1 {
		t.Fatalf("TruncatedResponses = %d, want 1 for one response", got)
	}
	g.BeginResponse()
	if g.TruncatedResponse() {
		t.Fatal("a new response must clear the truncation mark")
	}
	if !g.BlockedCall("c1") {
		t.Fatal("an approval round invokes calls without a new response; c1 must stay cut")
	}
	if g.BlockedCall("") {
		t.Fatal("an empty call id must not match")
	}
	now = now.Add(pendingTTL + time.Second)
	if g.BlockedCall("c1") {
		t.Fatal("a cut call id must expire after its TTL")
	}
}

// TestTruncationGuardPendingCap checks the pending table keeps at most
// maxPendingCalls ids and drops the oldest first.
func TestTruncationGuardPendingCap(t *testing.T) {
	g := NewTruncationGuard()
	now := time.Unix(1000, 0)
	g.now = func() time.Time { return now }
	for i := 0; i < maxPendingCalls+20; i++ {
		now = now.Add(time.Second)
		g.Pending(fmt.Sprintf("c%d", i))
	}
	g.mu.Lock()
	n := len(g.pending)
	_, keptNewest := g.pending[fmt.Sprintf("c%d", maxPendingCalls+19)]
	_, keptOldest := g.pending["c0"]
	g.mu.Unlock()
	if n != maxPendingCalls {
		t.Fatalf("pending table holds %d ids, want %d", n, maxPendingCalls)
	}
	if !keptNewest || keptOldest {
		t.Fatalf("pending table kept newest=%v oldest=%v, want the newest ids", keptNewest, keptOldest)
	}
}

// TestTruncationGuardStopLoop checks the guard stops the tool loop only after
// maxTruncatedResponses responses were cut off.
func TestTruncationGuardStopLoop(t *testing.T) {
	g := NewTruncationGuard()
	for i := 0; i < maxTruncatedResponses; i++ {
		if g.StopLoop() {
			t.Fatalf("StopLoop true after %d truncated responses", i)
		}
		g.BeginResponse()
		g.MarkTruncated()
	}
	if !g.StopLoop() {
		t.Fatal("StopLoop false after the cap")
	}
}

// TestTruncationGuardCountersAndContext checks the counters and the context
// round trip.
func TestTruncationGuardCountersAndContext(t *testing.T) {
	g := NewTruncationGuard()
	ctx := WithTruncationGuard(context.Background(), g)
	if TruncationGuardFrom(ctx) != g {
		t.Fatal("guard not found in the context it was attached to")
	}
	if TruncationGuardFrom(context.Background()) != nil {
		t.Fatal("guard found in a context without one")
	}
	g.NoteExecuted()
	g.NoteExecuted()
	g.NoteBlocked()
	if g.Executed() != 2 || g.Blocked() != 1 {
		t.Fatalf("Executed=%d Blocked=%d, want 2/1", g.Executed(), g.Blocked())
	}
}
