package compact

import (
	"path/filepath"
	"testing"
)

// TestParseRejectedLimit checks the provider wordings map to the window to
// plan against: the explicit maximum when named, else 85% of the refused
// request size; a refusal without a plausible number teaches nothing.
func TestParseRejectedLimit(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
		ok   bool
	}{
		{"openai maximum", "This model's maximum context length is 128000 tokens. However, you requested 140000 tokens (120000 in the messages, 20000 in the completion).", 128000, true},
		{"deepseek maximum", "This model's maximum context length is 65536 tokens. However, you requested 70000 tokens.", 65536, true},
		{"anthropic maximum", "prompt is too long: 215000 tokens > 200000 maximum", 200000, true},
		{"context window of", "the request exceeds the context window of 64000 tokens", 64000, true},
		{"rejected input size", "input is 130000 tokens which exceeds the limit", 110500, true},
		{"chinese size", "上下文约 131000 tokens，已超过上限", 111350, true},
		{"code only", "context_length_exceeded", 0, false},
		{"implausible", "maximum context length is 10 tokens", 0, false},
		{"empty", "", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseRejectedLimit(tc.text)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: ParseRejectedLimit = (%d, %v), want (%d, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// TestLimitStorePersistsAndKeepsTighter checks a learned bound survives a
// restart, a looser one never replaces it, and a tighter one does.
func TestLimitStorePersistsAndKeepsTighter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "context-limits.json")
	s := NewLimitStore(path)
	if got := s.Get("api.example.com/m"); got != 0 {
		t.Fatalf("empty store returned %d, want 0", got)
	}
	if got := s.Record("api.example.com/m", 50000); got != 50000 {
		t.Fatalf("first record = %d, want 50000", got)
	}
	if got := s.Record("api.example.com/m", 90000); got != 50000 {
		t.Fatalf("looser record = %d, want the tighter 50000", got)
	}
	if got := s.Record("api.example.com/m", 30000); got != 30000 {
		t.Fatalf("tighter record = %d, want 30000", got)
	}
	if got := s.Record("api.example.com/m", 10); got != 0 {
		t.Fatalf("implausible record = %d, want 0 (not stored)", got)
	}
	again := NewLimitStore(path)
	if got := again.Get("api.example.com/m"); got != 30000 {
		t.Fatalf("reloaded store = %d, want 30000", got)
	}
	if got := again.Get("other.example.com/m"); got != 0 {
		t.Fatalf("another endpoint = %d, want 0", got)
	}
}

// TestLimitKey checks the key names the endpoint and the model, so a refusal
// from one provider does not clamp the same model id elsewhere.
func TestLimitKey(t *testing.T) {
	if got := LimitKey("m", "https://api.example.com/v1"); got != "api.example.com/m" {
		t.Fatalf("LimitKey = %q, want api.example.com/m", got)
	}
	if got := LimitKey("m", ""); got != "m" {
		t.Fatalf("LimitKey without base URL = %q, want m", got)
	}
	if got := LimitKey("", "https://api.example.com"); got != "" {
		t.Fatalf("LimitKey without model = %q, want empty", got)
	}
}

// TestCompactorClampWindow checks a learned bound lowers the window the
// thresholds measure against, only a tighter bound is kept, and a reserve
// larger than the learned window shrinks to a quarter of it instead of
// leaving no room to compact.
func TestCompactorClampWindow(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 100000, ReserveTokens: 1000}, sum)
	if got := c.Limit(); got != 99000 {
		t.Fatalf("Limit = %d, want 99000", got)
	}
	c.ClampWindow(20000)
	if got := c.Limit(); got != 19000 {
		t.Fatalf("Limit after clamp = %d, want 19000", got)
	}
	c.ClampWindow(50000)
	if got := c.Limit(); got != 19000 {
		t.Fatalf("a looser clamp changed Limit to %d, want 19000", got)
	}
	// A reserve larger than the learned window would leave nothing to
	// compact: it shrinks to a quarter of the window.
	wide := New(Config{WindowTokens: 128000, ReserveTokens: 32000}, sum)
	wide.ClampWindow(3400)
	if got := wide.Limit(); got != 2550 {
		t.Fatalf("Limit with a learned small window = %d, want 2550 (3400 - 850)", got)
	}
	// The learned bound is shared by copies (withObserved).
	cp := wide.withObserved(0)
	if cp.Limit() != wide.Limit() {
		t.Fatalf("copy Limit = %d, want %d", cp.Limit(), wide.Limit())
	}
}
