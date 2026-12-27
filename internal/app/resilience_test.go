package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/resilience"
)

// callThroughResilience runs one tool call through the resilience middleware
// with a stub tool, so a test can script results and count executions.
func callThroughResilience(t *testing.T, a *app, br *resilience.Breaker, ctx context.Context, callID, name, args string, next func(context.Context) (any, error)) any {
	t.Helper()
	hooks := a.resilienceMiddleware(br).Hooks()
	inv := &agent.FunctionInvocationContext{
		Function: functool.MustNew(functool.Config{
			Name:        name,
			Description: "test tool",
		}, func(context.Context, struct{}) (string, error) { return "", nil }),
		CallID:    callID,
		Arguments: args,
	}
	res, err := hooks.Function(next, ctx, inv)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

// recordSleep returns a policy whose sleeps are recorded instead of waited.
// A fixed mid-scale Rand draw keeps the jitter factor at 1.0, so tests see
// the plain backoff steps; the jitter itself is tested separately.
func recordSleep(delays *[]time.Duration) resilience.Policy {
	return resilience.Policy{
		Sleep: func(_ context.Context, d time.Duration) error {
			*delays = append(*delays, d)
			return nil
		},
		Rand: func() float64 { return 0.5 },
	}
}

// openTestLedger opens a ledger in a temp folder and puts it in the context.
func openTestLedger(t *testing.T) (*resilience.Ledger, context.Context) {
	t.Helper()
	dir := t.TempDir()
	led, err := resilience.OpenLedger(filepath.Join(dir, "sideeffects.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	return led, resilience.WithLedger(context.Background(), led)
}

// TestReadOnlyRetriesTransientFailures checks a read-only call that fails
// transiently twice is retried with the 1s and 5s waits and returns the
// third attempt's result.
func TestReadOnlyRetriesTransientFailures(t *testing.T) {
	var delays []time.Duration
	a := &app{resilience: recordSleep(&delays)}
	br := resilience.NewBreaker(3, time.Minute)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		if executed < 3 {
			return "Error: read tcp: connection reset by peer", nil
		}
		return "file contents", nil
	}
	res := callThroughResilience(t, a, br, context.Background(), "c1", "read_file", `{"path":"a.txt"}`, next)
	if res != "file contents" {
		t.Fatalf("result = %v, want the third attempt's result", res)
	}
	if executed != 3 {
		t.Fatalf("executed %d times, want 3", executed)
	}
	if len(delays) != 2 || delays[0] != time.Second || delays[1] != 5*time.Second {
		t.Fatalf("delays = %v, want 1s then 5s", delays)
	}
	if open, _ := br.Open("read_file", time.Now()); open {
		t.Fatal("breaker opened after a success")
	}
}

// TestReadOnlyRetryWaitsAreJittered checks the middleware sleeps for the
// jittered wait, not the bare backoff step: a Rand draw of 0 scales the 1s
// step down to 800ms.
func TestReadOnlyRetryWaitsAreJittered(t *testing.T) {
	var delays []time.Duration
	a := &app{resilience: resilience.Policy{
		Rand: func() float64 { return 0 },
		Sleep: func(_ context.Context, d time.Duration) error {
			delays = append(delays, d)
			return nil
		},
	}}
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		if executed < 2 {
			return "Error: read tcp: connection reset by peer", nil
		}
		return "ok", nil
	}
	callThroughResilience(t, a, nil, context.Background(), "c1", "read_file", `{"path":"a.txt"}`, next)
	if len(delays) != 1 || delays[0] != 800*time.Millisecond {
		t.Fatalf("delays = %v, want one jittered wait of 800ms", delays)
	}
}

// TestReadOnlyExhaustsRetries checks a read-only call that keeps failing
// transiently is tried four times (1s/5s/30s waits), gets a harness note, is
// dead-lettered, and opens the breaker.
func TestReadOnlyExhaustsRetries(t *testing.T) {
	var delays []time.Duration
	a := &app{resilience: recordSleep(&delays)}
	br := resilience.NewBreaker(3, time.Minute)
	led, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Error: the page answered 503 Service Unavailable", nil
	}
	res := callThroughResilience(t, a, br, ctx, "c1", "fetch_url", `{"url":"http://x"}`, next)
	text, _ := res.(string)
	if executed != 4 {
		t.Fatalf("executed %d times, want 4", executed)
	}
	if len(delays) != 3 || delays[0] != time.Second || delays[1] != 5*time.Second || delays[2] != 30*time.Second {
		t.Fatalf("delays = %v, want 1s/5s/30s", delays)
	}
	if !strings.Contains(text, "was not retried further") {
		t.Fatalf("result = %q, want the harness note", text)
	}
	entries, err := led.DeadLetters()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Tool != "fetch_url" || entries[0].CallID != "c1" || !strings.Contains(entries[0].Reason, "503") {
		t.Fatalf("dead letters = %+v, want one for fetch_url", entries)
	}
	if open, _ := br.Open("fetch_url", time.Now()); !open {
		t.Fatal("breaker did not open after four transient failures")
	}
}

// TestReadOnlyNonTransientNotRetried checks ordinary errors and successful
// text that happens to mention "timeout" are not retried.
func TestReadOnlyNonTransientNotRetried(t *testing.T) {
	cases := []struct {
		name   string
		result string
	}{
		{"missing file", "Error: file not found: a.txt"},
		{"permission", "Error: permission denied"},
		{"not found", "Error: the page answered 404 Not Found"},
		{"success mentioning timeout", "the timeout setting is 30s"},
		{"success mentioning eof", "func main() { ... EOF ... }"},
	}
	for _, c := range cases {
		var delays []time.Duration
		a := &app{resilience: recordSleep(&delays)}
		executed := 0
		next := func(context.Context) (any, error) {
			executed++
			return c.result, nil
		}
		res := callThroughResilience(t, a, nil, context.Background(), "c1", "read_file", `{"path":"a.txt"}`, next)
		if executed != 1 || len(delays) != 0 || res != c.result {
			t.Errorf("%s: executed=%d delays=%v result=%v; want one attempt, no wait, result unchanged", c.name, executed, delays, res)
		}
	}
}

// TestSideEffectNotRetriedOnTransient checks a side-effecting call that fails
// transiently runs once, is dead-lettered, and its outcome is in the ledger.
func TestSideEffectNotRetriedOnTransient(t *testing.T) {
	var delays []time.Duration
	a := &app{resilience: recordSleep(&delays)}
	br := resilience.NewBreaker(3, time.Minute)
	led, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Error: read tcp: connection reset by peer", nil
	}
	res := callThroughResilience(t, a, br, ctx, "c1", "write_file", `{"path":"a.txt","content":"x"}`, next)
	if executed != 1 {
		t.Fatalf("side-effecting call executed %d times, want 1", executed)
	}
	if len(delays) != 0 {
		t.Fatalf("side-effecting call waited %v, want no retry", delays)
	}
	if s, _ := res.(string); !strings.Contains(s, "connection reset") {
		t.Fatalf("result = %v, want the failure text", res)
	}
	entries, _ := led.DeadLetters()
	if len(entries) != 1 || entries[0].Tool != "write_file" {
		t.Fatalf("dead letters = %+v, want one for write_file", entries)
	}
	recs := led.Records()
	if len(recs) != 1 || recs[0].Phase != resilience.PhaseOutcome || !recs[0].Failed {
		t.Fatalf("ledger records = %+v, want a failed outcome", recs)
	}
}

// TestValidationFailureIsNotDeadLettered checks an argument schema rejection
// is an ordinary error: the call is not retried and leaves no dead letter, so
// the unfinished-actions panel does not show a call that never ran, even when
// the rejected property is named "timeout".
func TestValidationFailureIsNotDeadLettered(t *testing.T) {
	const rejected = `Error: validation error: validating root: unexpected additional properties ["timeout"]`
	for _, c := range []struct{ tool, args string }{
		{"bash", `{"command":"go test ./...","timeout":30}`},
		{"read_file", `{"path":"a.txt","timeout":30}`},
	} {
		var delays []time.Duration
		a := &app{resilience: recordSleep(&delays)}
		led, ctx := openTestLedger(t)
		executed := 0
		next := func(context.Context) (any, error) {
			executed++
			return rejected, nil
		}
		res := callThroughResilience(t, a, nil, ctx, "c1", c.tool, c.args, next)
		if executed != 1 || len(delays) != 0 {
			t.Errorf("%s: executed=%d delays=%v; want one attempt and no retry", c.tool, executed, delays)
		}
		if res != rejected {
			t.Errorf("%s: result = %v, want the rejection unchanged", c.tool, res)
		}
		if entries, _ := led.DeadLetters(); len(entries) != 0 {
			t.Errorf("%s: dead letters = %+v, want none for a rejected call", c.tool, entries)
		}
	}
}

// TestSideEffectReplaySkipsSecondExecution checks a repeated call id returns
// the recorded outcome and does not run the tool again, even with different
// arguments.
func TestSideEffectReplaySkipsSecondExecution(t *testing.T) {
	a := &app{}
	led, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Wrote 5 chars to a.txt", nil
	}
	first := callThroughResilience(t, a, nil, ctx, "call-1", "write_file", `{"path":"a.txt","content":"one"}`, next)
	second := callThroughResilience(t, a, nil, ctx, "call-1", "write_file", `{"path":"b.txt","content":"two"}`, next)
	if executed != 1 {
		t.Fatalf("executed %d times, want 1 (the replay must not run the tool)", executed)
	}
	if first != second || first != "Wrote 5 chars to a.txt" {
		t.Fatalf("first = %v, second = %v; want the recorded result both times", first, second)
	}
	recs := led.Records()
	if len(recs) != 1 || recs[0].CallID != "call-1" || recs[0].Result != "Wrote 5 chars to a.txt" {
		t.Fatalf("records = %+v", recs)
	}
}

// TestSideEffectIntentOnlyRefused checks a call id that has an intent but no
// outcome (an earlier run crashed mid-call) is not run again and is kept as a
// dead letter.
func TestSideEffectIntentOnlyRefused(t *testing.T) {
	a := &app{}
	led, ctx := openTestLedger(t)
	if _, err := led.Begin("call-7", "bash", resilience.Digest(`{"command":"rm -rf build"}`), time.Now()); err != nil {
		t.Fatal(err)
	}
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "ran", nil
	}
	res := callThroughResilience(t, a, nil, ctx, "call-7", "bash", `{"command":"rm -rf build"}`, next)
	if executed != 0 {
		t.Fatalf("executed %d times, want 0 (an uncertain side effect is not repeated)", executed)
	}
	if s, _ := res.(string); !strings.Contains(s, "outcome is unknown") {
		t.Fatalf("result = %v, want the uncertain-outcome error", res)
	}
	entries, _ := led.DeadLetters()
	if len(entries) != 1 || entries[0].CallID != "call-7" || entries[0].Reason != "an earlier run started this call and its outcome is unknown" {
		t.Fatalf("dead letters = %+v", entries)
	}
}

// TestSideEffectWithoutLedgerRuns checks a call with no ledger or no call id
// runs normally.
func TestSideEffectWithoutLedgerRuns(t *testing.T) {
	a := &app{}
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "ok", nil
	}
	callThroughResilience(t, a, nil, context.Background(), "c1", "write_file", `{}`, next)
	callThroughResilience(t, a, nil, context.Background(), "", "write_file", `{}`, next)
	if executed != 2 {
		t.Fatalf("executed %d times, want 2", executed)
	}
}

// TestBreakerFastFailsAcrossCalls checks three consecutive transient failures
// of a tool open its breaker: the next call fails fast without running, and
// after the 60s cooldown a successful trial clears it.
func TestBreakerFastFailsAcrossCalls(t *testing.T) {
	now := time.Unix(10_000, 0)
	a := &app{resilience: resilience.Policy{Now: func() time.Time { return now }}}
	br := resilience.NewBreaker(3, 60*time.Second)
	executed := 0
	fail := func(context.Context) (any, error) {
		executed++
		return "Error: i/o timeout", nil
	}
	for i := 0; i < 3; i++ {
		callThroughResilience(t, a, br, context.Background(), "c", "bash", `{"command":"x"}`, fail)
	}
	if executed != 3 {
		t.Fatalf("executed %d times, want 3", executed)
	}
	res := callThroughResilience(t, a, br, context.Background(), "c", "bash", `{"command":"x"}`, fail)
	if executed != 3 {
		t.Fatalf("open breaker executed the call: %d", executed)
	}
	if s, _ := res.(string); !strings.Contains(s, "temporarily unavailable") || !strings.Contains(s, "1m0s") {
		t.Fatalf("fast-fail result = %q, want temporarily unavailable with the wait", s)
	}
	now = now.Add(61 * time.Second)
	ok := func(context.Context) (any, error) {
		executed++
		return "ran again", nil
	}
	res = callThroughResilience(t, a, br, context.Background(), "c", "bash", `{"command":"x"}`, ok)
	if executed != 4 || res != "ran again" {
		t.Fatalf("after cooldown: executed=%d result=%v; want 4 and the result", executed, res)
	}
	if open, _ := br.Open("bash", now); open {
		t.Fatal("breaker stayed open after a successful trial")
	}
}

// TestInjectedFaultsTable runs twenty injected-fault scenarios through the
// middleware: ten transient read-only faults are retried once and recover,
// six ordinary read-only errors are not retried, and four side-effecting
// calls are never retried and are dead-lettered.
func TestInjectedFaultsTable(t *testing.T) {
	type row struct {
		name         string
		tool         string
		fault        string
		transient    bool
		sideEffect   bool
		wantExecuted int
		wantDead     int
	}
	rows := []row{
		{"read connection refused", "read_file", "Error: dial tcp 127.0.0.1:80: connectex: connection refused", false, false, 1, 0},
		{"read connection reset", "read_file", "Error: read tcp: connection reset by peer", true, false, 2, 0},
		{"read i/o timeout", "fetch_url", "Error: Get \"http://x\": i/o timeout", true, false, 2, 0},
		{"read 503", "fetch_url", "Error: the page answered 503 Service Unavailable", true, false, 2, 0},
		{"read 502", "fetch_url", "Error: the page answered 502 Bad Gateway", true, false, 2, 0},
		{"read 504", "web_search", "Error: the page answered 504 Gateway Timeout", true, false, 2, 0},
		{"read 429", "web_search", "Error: the page answered 429 Too Many Requests", true, false, 2, 0},
		{"read tls handshake", "fetch_url", "Error: net/http: TLS handshake timeout", true, false, 2, 0},
		{"read no such host", "fetch_url", "Error: lookup example.com: no such host", true, false, 2, 0},
		{"read temporary failure", "fetch_url", "Error: temporary failure in name resolution", true, false, 2, 0},
		{"read missing file", "read_file", "Error: file not found: a.txt", false, false, 1, 0},
		{"read permission denied", "read_file", "Error: permission denied", false, false, 1, 0},
		{"read 404", "fetch_url", "Error: the page answered 404 Not Found", false, false, 1, 0},
		{"read invalid argument", "rg", "Error: invalid argument: pattern is empty", false, false, 1, 0},
		{"read non-zero exit", "bash", "[exit 1]\nbuild failed", false, true, 1, 0},
		{"read syntax error", "calculate", "Error: expression has a syntax error", false, false, 1, 0},
		{"write transient", "write_file", "Error: connection reset by peer", true, true, 1, 1},
		{"edit transient", "edit_file", "Error: i/o timeout", true, true, 1, 1},
		{"bash transient", "bash", "Error: context deadline exceeded", true, true, 1, 1},
		{"ssh transient", "ssh", "Error: dial tcp: i/o timeout", true, true, 1, 1},
	}
	if len(rows) != 20 {
		t.Fatalf("table has %d rows, want 20", len(rows))
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			var delays []time.Duration
			a := &app{resilience: recordSleep(&delays)}
			br := resilience.NewBreaker(3, time.Minute)
			led, ctx := openTestLedger(t)
			executed := 0
			next := func(context.Context) (any, error) {
				executed++
				if executed == 1 {
					return r.fault, nil
				}
				return "ok", nil
			}
			res := callThroughResilience(t, a, br, ctx, "call-1", r.tool, `{"x":1}`, next)
			if executed != r.wantExecuted {
				t.Fatalf("executed %d times, want %d", executed, r.wantExecuted)
			}
			if !r.transient {
				if len(delays) != 0 {
					t.Fatalf("waited %v on a non-transient result", delays)
				}
				if res != r.fault {
					t.Fatalf("result = %v, want the fault unchanged", res)
				}
			} else if r.sideEffect {
				if len(delays) != 0 {
					t.Fatalf("side-effecting call waited %v", delays)
				}
			} else {
				if len(delays) != 1 || delays[0] != time.Second {
					t.Fatalf("delays = %v, want one 1s wait", delays)
				}
				if res != "ok" {
					t.Fatalf("result = %v, want the recovered ok", res)
				}
			}
			entries, _ := led.DeadLetters()
			if len(entries) != r.wantDead {
				t.Fatalf("dead letters = %d, want %d", len(entries), r.wantDead)
			}
		})
	}
}

// TestMiddlewareOverhead checks the middleware adds well under 2ms at p95 to
// a read-only call that succeeds.
func TestMiddlewareOverhead(t *testing.T) {
	a := &app{}
	hooks := a.resilienceMiddleware(nil).Hooks()
	inv := &agent.FunctionInvocationContext{
		Function: functool.MustNew(functool.Config{Name: "read_file", Description: "test"}, func(context.Context, struct{}) (string, error) {
			return "", nil
		}),
		CallID:    "c",
		Arguments: `{"path":"a.txt"}`,
	}
	next := func(context.Context) (any, error) { return "ok", nil }
	ctx := context.Background()
	// Warm up.
	for i := 0; i < 20; i++ {
		_, _ = hooks.Function(next, ctx, inv)
	}
	const n = 300
	samples := make([]time.Duration, n)
	for i := 0; i < n; i++ {
		start := time.Now()
		if _, err := hooks.Function(next, ctx, inv); err != nil {
			t.Fatal(err)
		}
		samples[i] = time.Since(start)
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	p95 := samples[n*95/100]
	if p95 > 2*time.Millisecond {
		t.Fatalf("middleware p95 = %s, want under 2ms", p95)
	}
}

// TestLedgerFileInChatDir checks the real agent writes side-effect intents
// and outcomes to the chat's ledger file.
func TestLedgerFileInChatDir(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note.txt","content":"hello"}`}},
		modelTurn{text: "wrote it"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write note.txt")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2", got)
	}
	raw, err := os.ReadFile(filepath.Join(a.cur.store.Dir(), "sideeffects.jsonl"))
	if err != nil {
		t.Fatalf("ledger file missing: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, `"phase":"intent"`) || !strings.Contains(text, `"phase":"outcome"`) || !strings.Contains(text, `"call_id":"call-1"`) {
		t.Fatalf("ledger = %q, want intent and outcome for call-1", text)
	}
	if !strings.Contains(text, `"tool":"write_file"`) {
		t.Fatalf("ledger = %q, want the tool name", text)
	}
}

// TestWriteFileReplayEndToEnd runs the real agent: the same call id twice
// writes the file once, the second call is answered from the ledger.
func TestWriteFileReplayEndToEnd(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"a.txt","content":"one"}`}},
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"b.txt","content":"two"}`}},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3", got)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(data) != "one" {
		t.Fatalf("a.txt = %q, %v; want one", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("b.txt exists (%v); the repeated call id must not run the tool again", err)
	}
	results := fm.lastToolResults()
	if len(results) != 2 || results[0] != results[1] {
		t.Fatalf("tool results = %q, want the recorded result twice", results)
	}
}

// TestFetchURLRetriesTransientHTTPFailureEndToEnd runs the real agent against
// a server that answers 503 twice and then 200: fetch_url is retried and the
// model gets the page text.
func TestFetchURLRetriesTransientHTTPFailureEndToEnd(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	var hits int
	srvHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		hits++
		if hits <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("busy"))
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("hello from the page"))
	}))
	t.Cleanup(srvHTTP.Close)
	srv := srvHTTP.URL
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"` + srv + `"}`}},
		modelTurn{text: "read it"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	a.resilience.Sleep = func(context.Context, time.Duration) error { return nil }
	sendPrompt(t, tt, "fetch the page")
	waitTurnDone(t, tt, a, 2)
	if hits != 3 {
		t.Fatalf("server hits = %d, want 3 (two 503s and one success)", hits)
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "hello from the page") {
		t.Fatalf("tool result = %q, want the page text", joined)
	}
}

// TestSideEffectDigestReplaysWriteFile checks a write_file repeated with the
// same arguments under a new call id is answered from the ledger's digest
// index: the tool runs once and both calls get the recorded result.
func TestSideEffectDigestReplaysWriteFile(t *testing.T) {
	a := &app{}
	led, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Wrote 3 chars to a.txt", nil
	}
	first := callThroughResilience(t, a, nil, ctx, "call-1", "write_file", `{"path":"a.txt","content":"one"}`, next)
	second := callThroughResilience(t, a, nil, ctx, "call-2", "write_file", `{"path":"a.txt","content":"one"}`, next)
	if executed != 1 {
		t.Fatalf("executed %d times, want 1 (a duplicate write_file must replay)", executed)
	}
	if first != second || first != "Wrote 3 chars to a.txt" {
		t.Fatalf("first = %v, second = %v; want the recorded result both times", first, second)
	}
	if n := len(led.Records()); n != 1 {
		t.Fatalf("ledger records = %d, want 1 (the replay writes no new record)", n)
	}
}

// TestSideEffectDigestNeedsConfirmForBash checks a bash call repeated with
// the same arguments under a new call id is refused once as a suspected
// duplicate, and runs only when the model issues it again to confirm.
func TestSideEffectDigestNeedsConfirmForBash(t *testing.T) {
	a := &app{}
	led, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "ran", nil
	}
	args := `{"command":"rm -rf build"}`
	callThroughResilience(t, a, nil, ctx, "c1", "bash", args, next)
	dup := callThroughResilience(t, a, nil, ctx, "c2", "bash", args, next)
	if executed != 1 {
		t.Fatalf("executed %d times, want 1 (the duplicate must not run before confirmation)", executed)
	}
	if s, _ := dup.(string); !strings.Contains(s, "suspected duplicate side effect") {
		t.Fatalf("duplicate result = %q, want the suspected-duplicate refusal", s)
	}
	third := callThroughResilience(t, a, nil, ctx, "c3", "bash", args, next)
	if executed != 2 || third != "ran" {
		t.Fatalf("after confirmation: executed=%d result=%v; want 2 and ran", executed, third)
	}
	if n := len(led.Records()); n != 2 {
		t.Fatalf("ledger records = %d, want 2 (first run and the confirmed repeat)", n)
	}
}

// TestSideEffectDigestWindowExpires checks the digest index only catches a
// repeat inside the configured window.
func TestSideEffectDigestWindowExpires(t *testing.T) {
	now := time.Unix(100_000, 0)
	a := &app{resilience: resilience.Policy{Now: func() time.Time { return now }}}
	_, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "ran", nil
	}
	args := `{"path":"a.txt","content":"one"}`
	callThroughResilience(t, a, nil, ctx, "c1", "write_file", args, next)
	now = now.Add(resilience.DefaultDedupeWindow + time.Second)
	callThroughResilience(t, a, nil, ctx, "c2", "write_file", args, next)
	if executed != 2 {
		t.Fatalf("executed %d times, want 2 (the window had expired)", executed)
	}
}

// TestSideEffectEmptyCallIDDeduped checks a provider that gives no call id
// still gets ledger protection: a repeated write_file replays the outcome.
func TestSideEffectEmptyCallIDDeduped(t *testing.T) {
	a := &app{}
	led, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Wrote 3 chars to a.txt", nil
	}
	args := `{"path":"a.txt","content":"one"}`
	first := callThroughResilience(t, a, nil, ctx, "", "write_file", args, next)
	second := callThroughResilience(t, a, nil, ctx, "", "write_file", args, next)
	if executed != 1 || first != second {
		t.Fatalf("executed=%d first=%v second=%v; want one run and the recorded result twice", executed, first, second)
	}
	recs := led.Records()
	if len(recs) != 1 || !strings.HasPrefix(recs[0].CallID, "auto-") {
		t.Fatalf("records = %+v, want one auto- record", recs)
	}
}

// TestSideEffectDefiniteFailureNotDuplicate checks a call that failed
// definitely (not transiently) is not treated as a duplicate, so a fixed
// retry runs; a transient failure is uncertain and does block a repeat.
func TestSideEffectDefiniteFailureNotDuplicate(t *testing.T) {
	a := &app{}
	_, ctx := openTestLedger(t)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Error: permission denied", nil
	}
	args := `{"command":"rm -rf build"}`
	callThroughResilience(t, a, nil, ctx, "c1", "bash", args, next)
	callThroughResilience(t, a, nil, ctx, "c2", "bash", args, next)
	if executed != 2 {
		t.Fatalf("executed %d times, want 2 (a definite failure is not a duplicate)", executed)
	}
	a2 := &app{}
	_, ctx2 := openTestLedger(t)
	uncertain := 0
	nextTransient := func(context.Context) (any, error) {
		uncertain++
		return "Error: i/o timeout", nil
	}
	callThroughResilience(t, a2, nil, ctx2, "c1", "bash", args, nextTransient)
	res := callThroughResilience(t, a2, nil, ctx2, "c2", "bash", args, nextTransient)
	if uncertain != 1 {
		t.Fatalf("executed %d times, want 1 (a transient failure may have taken effect)", uncertain)
	}
	if s, _ := res.(string); !strings.Contains(s, "suspected duplicate side effect") {
		t.Fatalf("result = %q, want the suspected-duplicate refusal", s)
	}
}

// TestSideEffectRepeatAfterEditRuns checks the edit-then-rerun loop: the
// same bash call repeated after a successful edit_file (or write_file) runs
// again instead of being refused as a suspected duplicate, while a repeat
// with nothing written in between is still refused once.
func TestSideEffectRepeatAfterEditRuns(t *testing.T) {
	a := &app{}
	_, ctx := openTestLedger(t)
	bashRuns := 0
	bash := func(context.Context) (any, error) { bashRuns++; return "test output", nil }
	edit := func(context.Context) (any, error) { return "Edited a.go", nil }
	callThroughResilience(t, a, nil, ctx, "c1", "bash", `{"command":"go test ./..."}`, bash)
	callThroughResilience(t, a, nil, ctx, "c2", "edit_file", `{"path":"a.go","old_text":"a","new_text":"b"}`, edit)
	callThroughResilience(t, a, nil, ctx, "c3", "bash", `{"command":"go test ./..."}`, bash)
	if bashRuns != 2 {
		t.Fatalf("bash ran %d times, want 2 (the repeat after an edit is a new action)", bashRuns)
	}
	// With nothing written in between the repeat is still refused once.
	dup := callThroughResilience(t, a, nil, ctx, "c4", "bash", `{"command":"go test ./..."}`, bash)
	if bashRuns != 2 {
		t.Fatalf("bash ran %d times after a bare repeat, want 2", bashRuns)
	}
	if s, _ := dup.(string); !strings.Contains(s, "suspected duplicate side effect") {
		t.Fatalf("bare repeat = %q, want the suspected-duplicate refusal", s)
	}
}
