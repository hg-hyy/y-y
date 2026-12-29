package remoteclient

import (
	"context"
	"strings"
	"sync"
	"testing"

	"yy/internal/remote"
)

func TestParseUsage(t *testing.T) {
	if got := ParseUsage(""); got != (UsageResult{}) {
		t.Fatalf("empty = %+v, want zero", got)
	}
	if got := ParseUsage("not json"); got != (UsageResult{}) {
		t.Fatalf("malformed = %+v, want zero", got)
	}
	got := ParseUsage(`{"sessions":2,"turns":5,"input_tokens":1200,"output_tokens":340,"cached_tokens":56,"reasoning_tokens":78,"cost_micros":12345,"cost_known":false,"elapsed_ms":9000,"truncated":true}`)
	want := UsageResult{
		Sessions: 2, Turns: 5, InputTokens: 1200, OutputTokens: 340, CachedTokens: 56,
		ReasoningTokens: 78, CostMicros: 12345, CostKnown: false, ElapsedMS: 9000, Truncated: true,
	}
	if got != want {
		t.Fatalf("parse = %+v, want %+v", got, want)
	}
	neg := ParseUsage(`{"sessions":-1,"turns":-2,"input_tokens":-3,"output_tokens":-4,"cached_tokens":-5,"reasoning_tokens":-6,"cost_micros":-7,"elapsed_ms":-8}`)
	if neg != (UsageResult{}) {
		t.Fatalf("negative = %+v, want zero", neg)
	}
}

func TestUsageCallPassesSession(t *testing.T) {
	s, host := startServer(t, nil)
	var mu sync.Mutex
	var gotSession string
	host.mu.Lock()
	host.usageFn = func(_ context.Context, sessionID string) (remote.UsageResult, error) {
		mu.Lock()
		gotSession = sessionID
		mu.Unlock()
		return remote.UsageResult{Sessions: 1, Turns: 2, InputTokens: 10, CostMicros: 500, CostKnown: true, ElapsedMS: 100}, nil
	}
	host.mu.Unlock()
	ctx := context.Background()
	c, err := New(Options{BaseURL: "http://" + s.Listening()})
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := s.PairingInfo()
	if _, err := c.Pair(ctx, code, "Pixel", "android"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
	got, err := c.Usage(ctx, "")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	mu.Lock()
	gotSession = strings.TrimSpace(gotSession)
	first := gotSession
	mu.Unlock()
	if first != "" {
		t.Fatalf("host got session %q, want empty", first)
	}
	if got.Sessions != 1 || got.Turns != 2 || got.InputTokens != 10 || got.CostMicros != 500 || !got.CostKnown || got.ElapsedMS != 100 {
		t.Fatalf("result = %+v", got)
	}
	if _, err := c.Usage(ctx, "s1"); err != nil {
		t.Fatalf("Usage session: %v", err)
	}
	mu.Lock()
	second := gotSession
	mu.Unlock()
	if second != "s1" {
		t.Fatalf("host got session %q, want s1", second)
	}
}
