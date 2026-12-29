package remote

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestUsageToolOutputAndDesensitization(t *testing.T) {
	var mu sync.Mutex
	var gotSession string
	host := &fakeHost{}
	host.usageFn = func(_ context.Context, sessionID string) (UsageResult, error) {
		mu.Lock()
		gotSession = sessionID
		mu.Unlock()
		if sessionID == "boom" {
			return UsageResult{}, errors.New("usage timed out")
		}
		return UsageResult{
			Sessions:        3,
			Turns:           7,
			InputTokens:     1200,
			OutputTokens:    340,
			CachedTokens:    56,
			ReasoningTokens: 78,
			CostMicros:      12345,
			CostKnown:       false,
			ElapsedMS:       9000,
			Truncated:       true,
		}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	out, err := callText(t, cs, "yy_usage", map[string]any{})
	if err != nil {
		t.Fatalf("yy_usage: %v", err)
	}
	mu.Lock()
	got := gotSession
	mu.Unlock()
	if got != "" {
		t.Fatalf("host got session %q, want empty", got)
	}
	var res UsageResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result %s: %v", out, err)
	}
	if res.Sessions != 3 || res.Turns != 7 || res.InputTokens != 1200 || res.OutputTokens != 340 ||
		res.CachedTokens != 56 || res.ReasoningTokens != 78 || res.CostMicros != 12345 ||
		res.CostKnown || res.ElapsedMS != 9000 || !res.Truncated {
		t.Fatalf("result = %+v", res)
	}
	// cost_known is always on the wire so a false value is never dropped.
	if !strings.Contains(out, `"cost_known":false`) {
		t.Fatalf("result %s lacks cost_known:false", out)
	}
	// The answer never carries endpoints, keys, accounts or model config.
	low := strings.ToLower(out)
	for _, bad := range []string{"base_url", "api_key", "apikey", "endpoint", "secret", "provider", "model", "token_secret"} {
		if strings.Contains(low, bad) {
			t.Fatalf("usage JSON leaks %q: %s", bad, out)
		}
	}

	// session_id is trimmed and passed through.
	if _, err := callText(t, cs, "yy_usage", map[string]any{"session_id": "  s1  "}); err != nil {
		t.Fatalf("yy_usage session: %v", err)
	}
	mu.Lock()
	got = gotSession
	mu.Unlock()
	if got != "s1" {
		t.Fatalf("host got session %q, want s1", got)
	}

	// A host error is returned as the tool error.
	if _, err := callText(t, cs, "yy_usage", map[string]any{"session_id": "boom"}); err == nil || !strings.Contains(err.Error(), "usage timed out") {
		t.Fatalf("host error = %v, want usage timed out", err)
	}
}

func TestUsageRequiresReadScope(t *testing.T) {
	host := &fakeHost{}
	host.usageFn = func(context.Context, string) (UsageResult, error) { return UsageResult{}, nil }
	var mu sync.Mutex
	var audits []string
	s, _, rt := newTestServer(t, host, func(o *Options) {
		o.Audit = func(kind, detail string) {
			mu.Lock()
			audits = append(audits, kind+" "+detail)
			mu.Unlock()
		}
	})
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	if _, err := callText(t, cs, "yy_usage", map[string]any{}); err != nil {
		t.Fatalf("read scope call: %v", err)
	}
	if ok, err := s.SetScopes(dev.ID, []string{ScopeChat}); err != nil || !ok {
		t.Fatalf("SetScopes: %v %v", ok, err)
	}
	if _, err := callText(t, cs, "yy_usage", map[string]any{}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("chat-only call = %v, want forbidden", err)
	}
	mu.Lock()
	all := append([]string(nil), audits...)
	mu.Unlock()
	wantOK := "remote.call device " + dev.ID + " yy_usage"
	wantRefused := wantOK + " refused (scope)"
	foundOK, foundRefused := false, false
	for _, a := range all {
		if a == wantOK {
			foundOK = true
		}
		if a == wantRefused {
			foundRefused = true
		}
	}
	if !foundOK || !foundRefused {
		t.Fatalf("audits = %v, want %q and %q", all, wantOK, wantRefused)
	}
}
