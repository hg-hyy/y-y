package resilience

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTransientClassification checks which tool result texts count as
// transient failures worth retrying and which do not.
func TestTransientClassification(t *testing.T) {
	yes := []string{
		"Error: read tcp: connection reset by peer",
		"Error: Get \"http://x\": i/o timeout",
		"Error: context deadline exceeded",
		"Error: the page answered 503 Service Unavailable",
		"Error: the page answered 502 Bad Gateway",
		"Error: the page answered 504 Gateway Timeout",
		"Error: the page answered 429 Too Many Requests",
		"Error: the page answered 500 Internal Server Error",
		"Error: lookup example.com: no such host",
		"Error: net/http: TLS handshake timeout",
		"Error: temporary failure in name resolution",
		"Error: service temporarily unavailable",
		"Error: unexpected EOF",
		"Error: write: broken pipe",
		"Error: server misbehaving",
		"Error: 503",
		"Error: HTTP 502",
		"Error: HTTP 429",
		"Error: status 500",
		"Error: EOF",
		"Error: rate limit exceeded",
		"Error: command timed out after 30s",
	}
	for _, text := range yes {
		if !Transient(text) {
			t.Errorf("Transient(%q) = false, want true", text)
		}
	}
	no := []string{
		"",
		"ok",
		"Error: Get \"http://127.0.0.1:1/x\": dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.",
		"Error: dial tcp 127.0.0.1:8080: connectex: connection refused",
		"Error: file not found: a.txt",
		"Error: no such file or directory",
		"Error: permission denied",
		"Error: invalid argument: path is empty",
		"Error: the page answered 404 Not Found",
		"Error: old_text not found in the file",
		"Error: exit status 1",
		"Error: expression has a syntax error",
		"Error: validation error: validating root: unexpected additional properties [\"timeout\"]",
		"Error: validation error: validating root: missing required property \"command\"",
		// A refused write whose path happens to contain a status code or a
		// marker word is still a definite refusal: the path is data, not an
		// HTTP answer or an EOF.
		"Error: write refused: path C:\\Temp\\TestWriteCorrectionNeverBypassesSandbox2429474756\\escape.txt is outside the workspace C:\\Temp\\001 (sandbox workspace_write)\nNext step: the path is outside the workspace folder: use a path inside it. Do not retry the same path.",
		"Error: write refused: path /work/429/out.txt is outside the workspace",
		"Error: write refused: path /work/503.txt is outside the workspace",
		"Error: file not found: internal/timeout.go",
		"Error: no error thereof",
		"hello world",
	}
	for _, text := range no {
		if Transient(text) {
			t.Errorf("Transient(%q) = true, want false", text)
		}
	}
}

// TestReadOnlyClassification checks which tools may be retried and which
// count as side-effecting.
func TestReadOnlyClassification(t *testing.T) {
	cases := []struct {
		name string
		args string
		want bool
	}{
		{"read_file", `{"path":"a.txt"}`, true},
		{"rg", `{"pattern":"x"}`, true},
		{"calculate", `{"expression":"1+1"}`, true},
		{"now", `{}`, true},
		{"fetch_url", `{"url":"http://example.com"}`, true},
		{"web_search", `{"query":"go"}`, true},
		{"browser_snapshot", `{}`, true},
		{"browser_screenshot", `{}`, true},
		{"desktop_screenshot", `{}`, true},
		{"desktop_windows", `{}`, true},
		{"memory_list", `{}`, true},
		{"memory_read", `{"name":"a"}`, true},
		{"memory_search", `{"query":"x"}`, true},
		{"ssh_file", `{"op":"read","path":"/etc/hosts"}`, true},
		{"ssh_file", `{"op":"list","path":"/"}`, true},
		{"ssh_file", `{"op":"","path":"/x"}`, true},
		{"ssh_file", `{"op":"write","path":"/x","content":"y"}`, false},
		{"ssh_file", `not json`, false},
		{"write_file", `{"path":"a.txt","content":"x"}`, false},
		{"edit_file", `{"path":"a.txt"}`, false},
		{"bash", `{"command":"echo hi"}`, false},
		{"ssh", `{"command":"ls"}`, false},
		{"browser_open", `{"url":"http://x"}`, false},
		{"browser_click", `{}`, false},
		{"browser_eval", `{}`, false},
		{"desktop_mouse", `{}`, false},
		{"desktop_keyboard", `{}`, false},
		{"ask_user", `{}`, false},
		{"memory_write", `{}`, false},
		{"memory_delete", `{}`, false},
		{"mcp__srv__tool", `{}`, false},
		{"unknown_tool", `{}`, false},
	}
	for _, c := range cases {
		if got := ReadOnly(c.name, c.args); got != c.want {
			t.Errorf("ReadOnly(%q, %q) = %v, want %v", c.name, c.args, got, c.want)
		}
	}
}

// TestDigest checks the digest is short, stable and hides the arguments.
func TestDigest(t *testing.T) {
	a := Digest(`{"path":"secret.txt","content":"hunter2"}`)
	b := Digest(` {"path":"secret.txt","content":"hunter2"} `)
	c := Digest(`{"path":"other.txt"}`)
	if a != b {
		t.Fatalf("digest changed with whitespace: %s vs %s", a, b)
	}
	if a == c {
		t.Fatalf("different arguments share digest %s", a)
	}
	if len(a) != 16 || strings.Contains(a, "secret") {
		t.Fatalf("digest = %q, want 16 hex chars", a)
	}
}

// TestIdempotencyKey checks the key derived from a call id is stable across
// retries, different for different call ids, safe in a header (short ASCII)
// and empty when there is no call id.
func TestIdempotencyKey(t *testing.T) {
	a := IdempotencyKey("call_abc123")
	if a != IdempotencyKey(" call_abc123 ") {
		t.Fatalf("key changed with surrounding space: %q", a)
	}
	if a == "" || !strings.HasPrefix(a, "yy-") {
		t.Fatalf("key = %q, want a yy- prefix", a)
	}
	if len(a) != len("yy-")+16 {
		t.Fatalf("key = %q, want yy- plus 16 hex chars", a)
	}
	if strings.ContainsAny(a, " \t\r\n:") || strings.Contains(a, "call_abc123") {
		t.Fatalf("key = %q, want a compact key that does not leak the raw call id", a)
	}
	if b := IdempotencyKey("call_def456"); b == a {
		t.Fatalf("two call ids share key %q", a)
	}
	if got := IdempotencyKey(""); got != "" {
		t.Fatalf("IdempotencyKey(\"\") = %q, want empty", got)
	}
	if got := IdempotencyKey("   "); got != "" {
		t.Fatalf("IdempotencyKey(whitespace) = %q, want empty", got)
	}
}

// TestPolicyNormalize checks the zero policy fills in the defaults.
func TestPolicyNormalize(t *testing.T) {
	p := Policy{}.Normalize()
	if len(p.Backoff) != 3 || p.Backoff[0] != time.Second || p.Backoff[1] != 5*time.Second || p.Backoff[2] != 30*time.Second {
		t.Fatalf("default backoff = %v, want 1s/5s/30s", p.Backoff)
	}
	if p.Threshold != DefaultThreshold || p.Cooldown != DefaultCooldown {
		t.Fatalf("default breaker = %d/%s, want %d/%s", p.Threshold, p.Cooldown, DefaultThreshold, DefaultCooldown)
	}
	if p.Now == nil || p.Sleep == nil || p.Rand == nil {
		t.Fatal("default clock, sleep or rand missing")
	}
	custom := Policy{Backoff: []time.Duration{time.Millisecond}, Threshold: 1, Cooldown: time.Second}
	got := custom.Normalize()
	if len(got.Backoff) != 1 || got.Threshold != 1 || got.Cooldown != time.Second {
		t.Fatalf("custom policy changed: %+v", got)
	}
}

// TestJitter checks the jitter scales a backoff step by 0.8–1.2: the draw
// picks the factor, values outside [0, 1] are clamped, and a non-positive
// step stays zero.
func TestJitter(t *testing.T) {
	cases := []struct {
		d    time.Duration
		r    float64
		want time.Duration
	}{
		{10 * time.Second, 0, 8 * time.Second},
		{10 * time.Second, 0.5, 10 * time.Second},
		{10 * time.Second, 1, 12 * time.Second},
		{10 * time.Second, -1, 8 * time.Second},
		{10 * time.Second, 2, 12 * time.Second},
		{0, 0.5, 0},
		{-time.Second, 0.5, -time.Second},
	}
	for _, c := range cases {
		if got := Jitter(c.d, c.r); got != c.want {
			t.Errorf("Jitter(%s, %v) = %s, want %s", c.d, c.r, got, c.want)
		}
	}
}

// TestPolicyWait checks Wait scales the step with the policy's Rand, and
// falls back to a random draw inside [0.8, 1.2] when Rand is unset.
func TestPolicyWait(t *testing.T) {
	p := Policy{Rand: func() float64 { return 0 }}
	if got := p.Wait(2 * time.Second); got != 1600*time.Millisecond {
		t.Fatalf("Wait with Rand 0 = %s, want 1.6s", got)
	}
	for i := 0; i < 50; i++ {
		got := Policy{}.Wait(2 * time.Second)
		if got < 1600*time.Millisecond || got > 2400*time.Millisecond {
			t.Fatalf("default Wait = %s, want within 1.6s..2.4s", got)
		}
	}
}

// TestBreakerOpensAndRecovers checks the breaker: three failures open it for
// the cooldown, calls fail fast meanwhile, and after the cooldown one trial
// runs; a failing trial reopens it and a succeeding one clears it.
func TestBreakerOpensAndRecovers(t *testing.T) {
	b := NewBreaker(3, 60*time.Second)
	t0 := time.Unix(1000, 0)
	for i := 0; i < 2; i++ {
		if b.Fail("fetch_url", t0) {
			t.Fatalf("failure %d opened the breaker early", i+1)
		}
	}
	if ok, _ := b.Allow("fetch_url", t0); !ok {
		t.Fatal("breaker blocked before the threshold")
	}
	if !b.Fail("fetch_url", t0) {
		t.Fatal("third failure did not open the breaker")
	}
	if ok, wait := b.Allow("fetch_url", t0.Add(10*time.Second)); ok || wait != 50*time.Second {
		t.Fatalf("Allow during cooldown = %v, %s; want false, 50s", ok, wait)
	}
	if open, wait := b.Open("fetch_url", t0.Add(10*time.Second)); !open || wait != 50*time.Second {
		t.Fatalf("Open = %v, %s; want true, 50s", open, wait)
	}
	if ok, _ := b.Allow("read_file", t0); !ok {
		t.Fatal("another tool was blocked")
	}
	// Cooldown over: one trial call is allowed; failing it reopens at once.
	after := t0.Add(60 * time.Second)
	if ok, _ := b.Allow("fetch_url", after); !ok {
		t.Fatal("trial call after cooldown was blocked")
	}
	// While the trial is in flight every other caller fails fast.
	if ok, wait := b.Allow("fetch_url", after); ok || wait != 60*time.Second {
		t.Fatalf("second Allow during the trial = %v, %s; want false, 60s", ok, wait)
	}
	if ok, wait := b.Allow("fetch_url", after.Add(time.Second)); ok || wait != 59*time.Second {
		t.Fatalf("Allow during the trial = %v, %s; want false, 59s", ok, wait)
	}
	if !b.Fail("fetch_url", after) {
		t.Fatal("failing trial did not reopen the breaker")
	}
	if ok, _ := b.Allow("fetch_url", after.Add(time.Second)); ok {
		t.Fatal("breaker allowed a call right after a failed trial")
	}
	// A trial that never reports back does not block the tool forever: once
	// the probe window passes, a fresh trial is allowed.
	after2 := after.Add(60*time.Second + time.Second)
	if ok, _ := b.Allow("fetch_url", after2); !ok {
		t.Fatal("trial call after second cooldown was blocked")
	}
	if ok, _ := b.Allow("fetch_url", after2.Add(61*time.Second)); !ok {
		t.Fatal("stale trial never expired")
	}
	b.Succeed("fetch_url")
	// Second cooldown: a successful trial clears the breaker.
	later := after.Add(61 * time.Second)
	if ok, _ := b.Allow("fetch_url", later); !ok {
		t.Fatal("trial call after second cooldown was blocked")
	}
	b.Succeed("fetch_url")
	if ok, _ := b.Allow("fetch_url", later); !ok {
		t.Fatal("breaker stayed open after a success")
	}
	if b.Fail("fetch_url", later) {
		t.Fatal("one failure after success opened the breaker")
	}
}

// TestBreakerSuccessResetsStreak checks a success clears consecutive
// failures.
func TestBreakerSuccessResetsStreak(t *testing.T) {
	b := NewBreaker(3, time.Minute)
	now := time.Unix(2000, 0)
	b.Fail("rg", now)
	b.Fail("rg", now)
	b.Succeed("rg")
	if b.Fail("rg", now) {
		t.Fatal("breaker opened after a success reset the streak")
	}
	if open, _ := b.Open("rg", now); open {
		t.Fatal("breaker is open")
	}
}

// TestLedgerReplayAndReload checks the ledger writes intent then outcome,
// returns the outcome on a repeated call id, and reloads both from disk.
func TestLedgerReplayAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sideeffects.jsonl")
	l, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(3000, 0)
	prior, err := l.Begin("call-1", "write_file", Digest(`{"path":"a.txt"}`), now)
	if err != nil || prior != nil {
		t.Fatalf("first Begin = %+v, %v; want nil, nil", prior, err)
	}
	if err := l.Complete("call-1", "Wrote a.txt", false, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	prior, err = l.Begin("call-1", "write_file", Digest(`{"path":"b.txt"}`), now.Add(2*time.Second))
	if err != nil || prior == nil || prior.Phase != PhaseOutcome || prior.Result != "Wrote a.txt" {
		t.Fatalf("replayed Begin = %+v, %v; want the recorded outcome", prior, err)
	}
	recs := l.Records()
	if len(recs) != 1 || recs[0].Phase != PhaseOutcome || recs[0].Result != "Wrote a.txt" {
		t.Fatalf("records = %+v, want one outcome", recs)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen from disk: the outcome is still there and replays.
	l2, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	prior, err = l2.Begin("call-1", "write_file", "", now)
	if err != nil || prior == nil || prior.Phase != PhaseOutcome || prior.Result != "Wrote a.txt" {
		t.Fatalf("reloaded Begin = %+v, %v; want the recorded outcome", prior, err)
	}
	if n := len(l2.Records()); n != 1 {
		t.Fatalf("reloaded records = %d, want 1", n)
	}
}

// TestLedgerIntentOnlyIsUncertain checks an intent with no outcome stays an
// intent after reload, so the call is reported as uncertain and not re-run.
func TestLedgerIntentOnlyIsUncertain(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sideeffects.jsonl")
	l, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Begin("call-x", "bash", Digest(`{"command":"rm -rf build"}`), time.Unix(4000, 0)); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l2, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	prior, err := l2.Begin("call-x", "bash", "", time.Unix(4001, 0))
	if err != nil || prior == nil || prior.Phase != PhaseIntent {
		t.Fatalf("reloaded Begin = %+v, %v; want the intent", prior, err)
	}
	if err := l2.Complete("missing-call", "x", false, time.Unix(4002, 0)); err == nil {
		t.Fatal("Complete without an intent succeeded")
	}
}

// TestLedgerDeadLetters checks dead letters append to their own file and can
// be read back.
func TestLedgerDeadLetters(t *testing.T) {
	dir := t.TempDir()
	l, err := OpenLedger(filepath.Join(dir, "sideeffects.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	e := Entry{At: time.Unix(5000, 0), CallID: "call-9", Tool: "bash", Reason: "outcome unknown"}
	if err := l.DeadLetter(e); err != nil {
		t.Fatal(err)
	}
	if err := l.DeadLetter(Entry{At: time.Unix(5001, 0), CallID: "call-10", Tool: "fetch_url", Reason: "retries exhausted"}); err != nil {
		t.Fatal(err)
	}
	got, err := l.DeadLetters()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].CallID != "call-9" || got[1].Tool != "fetch_url" {
		t.Fatalf("dead letters = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "deadletter.jsonl")); err != nil {
		t.Fatalf("dead-letter file missing: %v", err)
	}
}

// TestLedgerCorruptLinesSkipped checks a damaged ledger line does not stop
// the rest of the file loading.
func TestLedgerCorruptLinesSkipped(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sideeffects.jsonl")
	raw := "not json\n" +
		`{"call_id":"c1","tool":"write_file","phase":"intent","at":"2026-01-01T00:00:00Z"}` + "\n" +
		`{"call_id":"c1","tool":"write_file","phase":"outcome","result":"done","at":"2026-01-01T00:00:01Z"}` + "\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	prior, err := l.Begin("c1", "write_file", "", time.Now())
	if err != nil || prior == nil || prior.Result != "done" {
		t.Fatalf("Begin = %+v, %v; want outcome done", prior, err)
	}
}

// TestLedgerInContext checks the context carries the run's ledger.
func TestLedgerInContext(t *testing.T) {
	if LedgerFrom(context.Background()) != nil {
		t.Fatal("background context has a ledger")
	}
	l := &Ledger{}
	ctx := WithLedger(context.Background(), l)
	if LedgerFrom(ctx) != l {
		t.Fatal("ledger not found in context")
	}
}

// TestLedgerDigestIndex checks the digest index: an outcome is found by tool
// and argument digest under a new call id inside the window, survives a
// reload, ignores definite failures and expires after the window.
func TestLedgerDigestIndex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sideeffects.jsonl")
	l, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(6000, 0)
	d := Digest(`{"path":"a.txt","content":"x"}`)
	if _, err := l.Begin("c1", "write_file", d, now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("c1", "Wrote a.txt", false, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Begin("c2", "bash", Digest(`{"command":"false"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("c2", "Error: permission denied", true, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if dup := l.Duplicate("write_file", d, now.Add(time.Minute), 10*time.Minute); dup == nil || dup.CallID != "c1" || dup.Result != "Wrote a.txt" {
		t.Fatalf("Duplicate = %+v, want c1's outcome", dup)
	}
	if dup := l.Duplicate("write_file", d, now.Add(11*time.Minute), 10*time.Minute); dup != nil {
		t.Fatalf("Duplicate past the window = %+v, want nil", dup)
	}
	if dup := l.Duplicate("bash", Digest(`{"command":"false"}`), now.Add(time.Minute), 10*time.Minute); dup != nil {
		t.Fatalf("Duplicate of a definite failure = %+v, want nil", dup)
	}
	if dup := l.Duplicate("write_file", d, now.Add(time.Minute), 0); dup != nil {
		t.Fatalf("Duplicate with the window off = %+v, want nil", dup)
	}
	// Two calls can finish in the same clock tick: an edit recorded after a
	// bash call still counts as a write since that earlier call.
	d3 := Digest(`{"command":"go test ./..."}`)
	if _, err := l.Begin("c3", "bash", d3, now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("c3", "ok", false, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	dup3 := l.Duplicate("bash", d3, now.Add(time.Minute), 10*time.Minute)
	if _, err := l.Begin("c4", "edit_file", Digest(`{"path":"a.go"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("c4", "Edited a.go", false, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if dup3 == nil || !l.WrittenSince(dup3) {
		t.Fatalf("WrittenSince(same-tick dup) = %v, want true (dup=%+v)", l.WrittenSince(dup3), dup3)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l2, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	if dup := l2.Duplicate("write_file", d, now.Add(time.Minute), 10*time.Minute); dup == nil || dup.CallID != "c1" {
		t.Fatalf("reloaded Duplicate = %+v, want c1's outcome", dup)
	}
	if p := l2.Prior("missing"); p != nil {
		t.Fatalf("Prior(missing) = %+v, want nil", p)
	}
}

// TestWrittenSinceBashRewrite checks that command outcomes after a duplicate
// invalidate the stale replay even when the command failed (a failing bash
// may already have written part of a file before exiting non-zero), while
// read-only tools in between leave the recorded write reusable.
func TestWrittenSinceBashRewrite(t *testing.T) {
	l, err := OpenLedger(filepath.Join(t.TempDir(), "sideeffects.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	now := time.Unix(7000, 0)
	d := Digest(`{"path":"a.txt","content":"x"}`)
	if _, err := l.Begin("w1", "write_file", d, now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("w1", "Wrote a.txt", false, now); err != nil {
		t.Fatal(err)
	}
	dup := l.Duplicate("write_file", d, now, 10*time.Minute)
	if dup == nil {
		t.Fatal("no duplicate outcome recorded")
	}
	if l.WrittenSince(dup) {
		t.Fatal("WrittenSince with nothing after the duplicate = true")
	}
	// A read-only tool outcome in between must not invalidate the replay.
	if _, err := l.Begin("r1", "read_file", Digest(`{"path":"other.txt"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("r1", "contents", false, now); err != nil {
		t.Fatal(err)
	}
	if l.WrittenSince(dup) {
		t.Fatal("read-only read_file outcome invalidated the duplicate replay")
	}
	if _, err := l.Begin("b1", "bash", Digest(`{"command":"echo two > a.txt; exit 1"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := l.Complete("b1", "Error: exit status 1", true, now); err != nil {
		t.Fatal(err)
	}
	if !l.WrittenSince(dup) {
		t.Fatal("failed bash did not invalidate the duplicate: a partial write may already have landed")
	}
}

// TestWrittenSinceOtherWriters checks bash_async, run_skill_script and edit_file
// outcomes also invalidate earlier write_file replays regardless of Failed.
func TestWrittenSinceOtherWriters(t *testing.T) {
	for _, tool := range []string{"bash_async", "run_skill_script", "edit_file"} {
		for _, failed := range []bool{false, true} {
			l, err := OpenLedger(filepath.Join(t.TempDir(), "sideeffects.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			now := time.Unix(7100, 0)
			d := Digest(`{"path":"a.txt","content":"x"}`)
			_, _ = l.Begin("w1", "write_file", d, now)
			_ = l.Complete("w1", "ok", false, now)
			dup := l.Duplicate("write_file", d, now, 10*time.Minute)
			_, _ = l.Begin("c2", tool, Digest(`{"command":"write"}`), now)
			_ = l.Complete("c2", "out", failed, now)
			if !l.WrittenSince(dup) {
				t.Fatalf("%s (failed=%v) after duplicate: WrittenSince = false, want true", tool, failed)
			}
			_ = l.Close()
		}
	}
}

// TestLedgerConfirmDuplicate checks the confirmation protocol: the first hit
// returns false (refuse and ask), the next call with the same tool and
// digest returns true (confirmed), and the one after asks again.
func TestLedgerConfirmDuplicate(t *testing.T) {
	l, err := OpenLedger(filepath.Join(t.TempDir(), "sideeffects.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if l.ConfirmDuplicate("bash", "abc") {
		t.Fatal("first ConfirmDuplicate = true, want false (ask for confirmation)")
	}
	if !l.ConfirmDuplicate("bash", "abc") {
		t.Fatal("second ConfirmDuplicate = false, want true (confirmed)")
	}
	if l.ConfirmDuplicate("bash", "abc") {
		t.Fatal("third ConfirmDuplicate = true, want false (a fresh duplicate asks again)")
	}
	if l.ConfirmDuplicate("bash", "other") {
		t.Fatal("ConfirmDuplicate for another digest = true, want false")
	}
}
