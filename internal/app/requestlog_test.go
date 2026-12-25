package app

import (
	"context"
	"iter"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// TestEndpointHost checks the host taken from a base URL for the log line.
func TestEndpointHost(t *testing.T) {
	cases := map[string]string{
		"https://api.megaseek.dev/v1":     "api.megaseek.dev",
		"https://api.deepseek.com/v1/":    "api.deepseek.com",
		"http://127.0.0.1:8080/v1":        "127.0.0.1:8080",
		"  https://api.deepseek.com/v1  ": "api.deepseek.com",
		"":                                "",
		"://bad":                          "",
	}
	for in, want := range cases {
		if got := endpointHost(in); got != want {
			t.Errorf("endpointHost(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestPrefixFingerprint checks the first-message fingerprint: stable for the
// same role and text, different when either changes, and its byte length.
func TestPrefixFingerprint(t *testing.T) {
	msg := func(role message.Role, text string) []*message.Message {
		return []*message.Message{{Role: role, Contents: []message.Content{&message.TextContent{Text: text}}}}
	}
	fp1, n1 := prefixFingerprint(msg(message.RoleSystem, "you are yy"))
	if fp1 == "" || n1 != len("you are yy") {
		t.Fatalf("fingerprint = %q len %d, want 8 hex digits and %d", fp1, n1, len("you are yy"))
	}
	if fp2, _ := prefixFingerprint(msg(message.RoleSystem, "you are yy")); fp2 != fp1 {
		t.Fatalf("same prefix gave different fingerprints: %q vs %q", fp1, fp2)
	}
	if fp3, _ := prefixFingerprint(msg(message.RoleSystem, "you are yy!")); fp3 == fp1 {
		t.Fatalf("changed text kept the fingerprint %q", fp3)
	}
	if fp4, _ := prefixFingerprint(msg(message.RoleUser, "you are yy")); fp4 == fp1 {
		t.Fatalf("changed role kept the fingerprint %q", fp4)
	}
	if fp, n := prefixFingerprint(nil); fp != "" || n != 0 {
		t.Fatalf("empty request gave %q/%d, want empty/0", fp, n)
	}
}

// TestRequestInfoMiddlewareNotesLimiter checks the provider hook records the
// endpoint host, the first-message fingerprint and the message count on the
// turn's limiter before the call goes out, and that the usage line carries
// them.
func TestRequestInfoMiddlewareNotesLimiter(t *testing.T) {
	lim := newTurnLimits(30)
	ctx := withTurnLimits(context.Background(), lim)
	msgs := []*message.Message{
		{Role: message.RoleSystem, Contents: []message.Content{&message.TextContent{Text: "system prompt"}}},
		{Role: message.RoleUser, Contents: []message.Content{&message.TextContent{Text: "hi"}}},
	}
	mw := requestInfoMiddleware("https://api.megaseek.dev/v1")
	hooks := mw.Hooks()
	next := func(ctx context.Context, msgs []*message.Message, opts ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
		return func(yield func(*agent.ResponseUpdate, error) bool) {}
	}
	for range hooks.Provider(next, ctx, msgs) {
	}
	wantFP, wantLen := prefixFingerprint(msgs)
	lim.mu.Lock()
	host, prefix, prefixLen, n := lim.reqHost, lim.reqPrefix, lim.reqPrefixLen, lim.reqMsgs
	lim.mu.Unlock()
	if host != "api.megaseek.dev" || prefix != wantFP || prefixLen != wantLen || n != 2 {
		t.Fatalf("recorded host=%q prefix=%q len=%d msgs=%d, want api.megaseek.dev/%q/%d/2", host, prefix, prefixLen, n, wantFP, wantLen)
	}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 1000, CachedInputTokenCount: 800, OutputTokenCount: 50}, 7, "deepseek-v4.1-flash")
	line := modelCallLog(1, 7, "deepseek-v4.1-flash", host, message.UsageDetails{InputTokenCount: 1000, CachedInputTokenCount: 800, OutputTokenCount: 50}, n, prefix, prefixLen)
	for _, want := range []string{"chat 7", "model deepseek-v4.1-flash", "host api.megaseek.dev", "in 1000 (cached 800) out 50", "request 2 msgs", "prefix " + wantFP} {
		if !strings.Contains(line, want) {
			t.Errorf("model call log %q missing %q", line, want)
		}
	}
	if strings.Contains(line, "system prompt") || strings.Contains(line, "hi") {
		t.Errorf("model call log holds message text: %q", line)
	}
}

// TestTurnUsageCountsCached checks the per-turn token totals the turn-done
// line reports include the cached input, and a fan-out branch's cached input
// folds into the parent.
func TestTurnUsageCountsCached(t *testing.T) {
	lim := newTurnLimits(30)
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 1000, CachedInputTokenCount: 800, OutputTokenCount: 50}, 1, "m")
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 500, CachedInputTokenCount: 100, OutputTokenCount: 20}, 1, "m")
	in, cached, out := lim.TurnUsage()
	if in != 1500 || cached != 900 || out != 70 {
		t.Fatalf("TurnUsage = %d/%d/%d, want 1500/900/70", in, cached, out)
	}
	parent := newTurnLimits(30)
	branch := newTurnLimits(30)
	branch.ObserveUsage(message.UsageDetails{InputTokenCount: 400, CachedInputTokenCount: 300, OutputTokenCount: 10}, 1, "m")
	parent.Absorb(branch, 1)
	if in, cached, out := parent.TurnUsage(); in != 400 || cached != 300 || out != 10 {
		t.Fatalf("parent after Absorb = %d/%d/%d, want 400/300/10", in, cached, out)
	}
}

// TestTurnLogsEndpointPrefixAndTurnCacheHit drives one turn through the app
// and reads yy.log: the model call line names the endpoint host and the
// request's first-message fingerprint, and the turn-done line reports this
// turn's own tokens with the cached share.
func TestTurnLogsEndpointPrefixAndTurnCacheHit(t *testing.T) {
	isolateProfile(t)
	if err := applog.Init(); err != nil {
		t.Skipf("applog init: %v", err)
	}
	t.Cleanup(applog.Close)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "hello", usage: &modelUsage{prompt: 1000, completion: 50, cached: 800}},
		modelTurn{text: "bye", usage: &modelUsage{prompt: 500, completion: 20, cached: 0}},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hi there")
	waitTurnDone(t, tt, a, 2)
	// A second turn with its own usage: its done line must report that turn's
	// tokens, not the chat's running total (1500 in, 850 cached).
	sendPrompt(t, tt, "again")
	waitTurnDone(t, tt, a, 4)
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want 2", fm.requests())
	}
	logDir, err := yyhome.ResolveDir("logs")
	if err != nil {
		t.Fatalf("log dir: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(logDir, applog.FileName))
	if err != nil {
		t.Fatalf("read yy.log: %v", err)
	}
	text := string(data)
	u, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"model call 1 (chat 1, model m, host " + u.Host + ")",
		"request 1 msgs, prefix ",
		"request 4 msgs, prefix ",
		"turn 1 done in ",
		"in 1000 cached 800 (80%) out 50",
		"turn 2 done in ",
		"in 500 cached 0 (0%) out 20",
		"outcome done",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("yy.log missing %q\n%s", want, text)
		}
	}
	if got := strings.Count(text, "host "+u.Host+")"); got != 2 {
		t.Errorf("model call lines naming the endpoint host = %d, want 2\n%s", got, text)
	}
	if strings.Contains(text, "in 1500") {
		t.Errorf("turn 2 done line reports the chat's running total://n%s", text)
	}
	if strings.Contains(text, "hi there") {
		t.Errorf("yy.log holds the prompt text://n%s", text)
	}
}
