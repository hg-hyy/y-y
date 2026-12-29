package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"yy/internal/transcript"
)

// TestRemoteUsageAggregatesAndFilters covers yy_usage's aggregation: only
// chats in the remote workspace count, side chats, chats outside the
// workspace and chats without tokens are left out, token classes, turns,
// elapsed time and known cost add up, an unpriced model flips cost_known and
// is not added as zero, chats older than the range limit are flagged as
// truncated, and the answer carries no endpoints, keys or model config.
func TestRemoteUsageAggregatesAndFilters(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	ws := a.defaultWorkspace()
	if ws == "" {
		t.Fatal("default workspace unavailable")
	}
	now := time.Now()
	empty := `{"items":[]}`
	writeRemoteSession(t, "s-a", "Alpha", transcript.Meta{
		Cwd: ws, Turn: 3, InputTokens: 100, OutputTokens: 50, CachedTokens: 20, ReasoningTokens: 10,
		CostKnown: true, CostMicros: 12345, ElapsedSeconds: 1.5, UpdatedAt: now,
	}, empty)
	writeRemoteSession(t, "s-b", "Beta", transcript.Meta{
		Cwd: ws, Turn: 2, InputTokens: 200, OutputTokens: 80,
		CostKnown: false, CostMicros: 999, ElapsedSeconds: 2.25, UpdatedAt: now.Add(-time.Minute),
	}, empty)
	// A known price recorded only as CostUSD falls back to micro-dollars.
	writeRemoteSession(t, "s-usd", "Gamma", transcript.Meta{
		Cwd: ws, Turn: 1, InputTokens: 10, OutputTokens: 5,
		CostKnown: true, CostUSD: 0.005, UpdatedAt: now.Add(-2 * time.Minute),
	}, empty)
	writeRemoteSession(t, "s-side", "Side", transcript.Meta{
		Cwd: ws, Side: true, Turn: 9, InputTokens: 1000, OutputTokens: 1000, CostKnown: true, CostMicros: 99999, UpdatedAt: now,
	}, empty)
	writeRemoteSession(t, "s-out", "Outside", transcript.Meta{
		Cwd: t.TempDir(), Turn: 9, InputTokens: 500, OutputTokens: 500, CostKnown: true, CostMicros: 99999, UpdatedAt: now,
	}, empty)
	writeRemoteSession(t, "s-old", "Old", transcript.Meta{
		Cwd: ws, Turn: 9, InputTokens: 50, CostKnown: true, CostMicros: 1, UpdatedAt: now.AddDate(0, 0, -remoteUsageMaxRangeDays-5),
	}, empty)
	writeRemoteSession(t, "s-zero", "Zero", transcript.Meta{Cwd: ws, Turn: 1, UpdatedAt: now}, empty)

	host := &appRemoteHost{a: a}
	before := treeSnapshot(t, a.sessionRoot())
	res, err := host.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if res.Sessions != 3 || res.Turns != 6 {
		t.Fatalf("sessions/turns = %d/%d, want 3/6", res.Sessions, res.Turns)
	}
	if res.InputTokens != 310 || res.OutputTokens != 135 || res.CachedTokens != 20 || res.ReasoningTokens != 10 {
		t.Fatalf("tokens = %+v", res)
	}
	if res.CostKnown {
		t.Fatalf("cost_known = true, want false with an unpriced chat")
	}
	if res.CostMicros != 12345+5000 {
		t.Fatalf("cost_micros = %d, want known-only %d", res.CostMicros, 12345+5000)
	}
	if res.ElapsedMS != 1500+2250 {
		t.Fatalf("elapsed_ms = %d, want %d", res.ElapsedMS, 1500+2250)
	}
	if !res.Truncated {
		t.Fatal("truncated = false, want true with an out-of-range chat")
	}
	// The answer is desensitized: no endpoint, key, account or model config.
	raw, _ := json.Marshal(res)
	low := strings.ToLower(string(raw))
	for _, bad := range []string{"base_url", "api_key", "apikey", "endpoint", "secret", "provider", "model", "title", "cwd"} {
		if strings.Contains(low, bad) {
			t.Fatalf("usage JSON leaks %q: %s", bad, raw)
		}
	}

	// One chat narrows the aggregate and ignores the range/count limits.
	one, err := host.Usage(context.Background(), "s-b")
	if err != nil {
		t.Fatalf("Usage s-b: %v", err)
	}
	if one.Sessions != 1 || one.Turns != 2 || one.InputTokens != 200 || one.OutputTokens != 80 ||
		one.CostKnown || one.CostMicros != 0 || one.ElapsedMS != 2250 || one.Truncated {
		t.Fatalf("s-b = %+v", one)
	}
	known, err := host.Usage(context.Background(), "s-a")
	if err != nil {
		t.Fatalf("Usage s-a: %v", err)
	}
	if !known.CostKnown || known.CostMicros != 12345 {
		t.Fatalf("s-a cost = %+v, want known 12345", known)
	}

	// Chats outside the remote workspace, side chats and unknown ids are not
	// served by id either.
	for _, sid := range []string{"s-out", "s-side", "missing", "../s-a"} {
		if _, err := host.Usage(context.Background(), sid); err == nil || !strings.Contains(err.Error(), "chat not found") {
			t.Fatalf("Usage %q = %v, want chat not found", sid, err)
		}
	}

	// A canceled or expired request answers an explicit error without a path.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := host.Usage(cctx, ""); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("canceled usage = %v, want usage canceled", err)
	}
	dctx, dcancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer dcancel()
	if _, err := host.Usage(dctx, ""); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expired usage = %v, want usage timed out", err)
	}

	// The aggregate is read-only: nothing under the sessions folder changes.
	after := treeSnapshot(t, a.sessionRoot())
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("usage changed the sessions folder:\nbefore %v\nafter  %v", before, after)
	}
}

// TestRemoteUsageEmptyAndSessionCap covers the empty result and the session
// count cap: a fresh profile reports no chats with a known zero cost, and
// more chats than the cap truncate with the flag.
func TestRemoteUsageEmptyAndSessionCap(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	host := &appRemoteHost{a: a}
	empty, err := host.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage empty: %v", err)
	}
	if empty.Sessions != 0 || empty.Turns != 0 || empty.InputTokens != 0 || empty.CostMicros != 0 ||
		empty.ElapsedMS != 0 || empty.Truncated || !empty.CostKnown {
		t.Fatalf("empty = %+v, want zero with known cost and no truncation", empty)
	}

	ws := a.defaultWorkspace()
	now := time.Now()
	for i := 0; i < remoteUsageMaxSessions+1; i++ {
		writeRemoteSession(t, fmt.Sprintf("cap-%03d", i), "Cap", transcript.Meta{
			Cwd: ws, Turn: 1, InputTokens: 1, CostKnown: true, CostMicros: 1,
			UpdatedAt: now.Add(-time.Duration(i) * time.Second),
		}, `{"items":[]}`)
	}
	res, err := host.Usage(context.Background(), "")
	if err != nil {
		t.Fatalf("Usage cap: %v", err)
	}
	if res.Sessions != remoteUsageMaxSessions || !res.Truncated {
		t.Fatalf("sessions = %d truncated = %v, want %d and true", res.Sessions, res.Truncated, remoteUsageMaxSessions)
	}
	if res.InputTokens != int64(remoteUsageMaxSessions) {
		t.Fatalf("input tokens = %d, want %d", res.InputTokens, remoteUsageMaxSessions)
	}
}
