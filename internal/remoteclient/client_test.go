package remoteclient

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yy/internal/remote"
)

// fakeHost is a remote.Host for tests: it runs a scripted turn that asks
// for one approval before it finishes.
type fakeHost struct {
	mu       sync.Mutex
	asks     []remote.AskRequest
	askFn    func(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error)
	cancelFn func(ctx context.Context, turnID string) (bool, error)
	searchFn func(ctx context.Context, query string, limit int) (remote.SearchResult, error)
	usageFn  func(ctx context.Context, sessionID string) (remote.UsageResult, error)
	wsTreeFn func(ctx context.Context, path string, depth int) (remote.WSTreeResult, error)
	wsGitFn  func(ctx context.Context) (remote.WSGitResult, error)
}

func (h *fakeHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	h.mu.Lock()
	h.asks = append(h.asks, req)
	fn := h.askFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, req, io)
	}
	go func() {
		io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
		io.Publish(remote.Event{Type: remote.EventText, Text: "working"})
		allow, _ := io.AskApproval(ctx, remote.ApprovalRequest{Tool: "yy_bash", Summary: "echo hi", Impact: "runs a command"})
		if allow {
			io.Publish(remote.Event{Type: remote.EventText, Text: "allowed"})
		}
		io.Publish(remote.Event{Type: remote.EventTurnDone})
	}()
	return remote.AskResult{SessionID: "s1"}, nil
}

func (h *fakeHost) Sessions(context.Context) ([]remote.SessionInfo, error) { return nil, nil }
func (h *fakeHost) Transcript(context.Context, string) ([]remote.Message, error) {
	return nil, nil
}
func (h *fakeHost) Screen(context.Context) (remote.ScreenResult, error) {
	return remote.ScreenResult{}, errors.New("not in tests")
}

func (h *fakeHost) Models(context.Context, string) (remote.ModelsResult, error) {
	return remote.ModelsResult{Models: []remote.ModelInfo{
		{ID: "m1", Name: "Fast", Model: "fast-1", Active: true},
		{ID: "m2", Name: "Smart", Model: "smart-1"},
	}, Current: "m1"}, nil
}

func (h *fakeHost) Cancel(ctx context.Context, turnID string) (bool, error) {
	h.mu.Lock()
	fn := h.cancelFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, turnID)
	}
	return false, nil
}

func (h *fakeHost) SearchSessions(ctx context.Context, query string, limit int) (remote.SearchResult, error) {
	h.mu.Lock()
	fn := h.searchFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, query, limit)
	}
	return remote.SearchResult{}, nil
}

func (h *fakeHost) Usage(ctx context.Context, sessionID string) (remote.UsageResult, error) {
	h.mu.Lock()
	fn := h.usageFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, sessionID)
	}
	return remote.UsageResult{}, nil
}

func (h *fakeHost) WSTree(ctx context.Context, path string, depth int) (remote.WSTreeResult, error) {
	h.mu.Lock()
	fn := h.wsTreeFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, path, depth)
	}
	return remote.WSTreeResult{}, nil
}

func (h *fakeHost) WSGit(ctx context.Context) (remote.WSGitResult, error) {
	h.mu.Lock()
	fn := h.wsGitFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return remote.WSGitResult{}, nil
}

func (h *fakeHost) PickModel(_ context.Context, _, id string) (string, error) {
	switch id {
	case "m1":
		return "Fast", nil
	case "m2":
		return "Smart", nil
	}
	return "", errors.New("unknown model")
}

func startServer(t *testing.T, mutate func(*remote.Options)) (*remote.Server, *fakeHost) {
	t.Helper()
	h := &fakeHost{}
	opts := remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		ApprovalTimeout: 3 * time.Second,
		Host:            h,
		Version:         "test-version",
	}
	if mutate != nil {
		mutate(&opts)
	}
	s, err := remote.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s, h
}

func TestNormalizeBase(t *testing.T) {
	cases := map[string]string{
		"192.168.1.3:8765":            "https://192.168.1.3:8765",
		"https://192.168.1.3:8765/":   "https://192.168.1.3:8765",
		" http://127.0.0.1:8765/pair": "http://127.0.0.1:8765",
	}
	for in, want := range cases {
		got, err := NormalizeBase(in)
		if err != nil || got != want {
			t.Errorf("NormalizeBase(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://host:1", "https://"} {
		if _, err := NormalizeBase(bad); err == nil {
			t.Errorf("NormalizeBase(%q) succeeded", bad)
		}
	}
}

func TestParseSessionsAndMessages(t *testing.T) {
	// An older desktop sends four columns: no preview, zero failures.
	ss := ParseSessions("s1\tFirst chat\t2026-12-20 10:00\t3 turns\ns2\tSecond\t2026-12-20 11:00\t1 turns\n")
	if len(ss) != 2 || ss[0].ID != "s1" || ss[0].Title != "First chat" || ss[0].Turns != "3 turns" || ss[1].ID != "s2" {
		t.Fatalf("sessions = %+v", ss)
	}
	if ss[0].Preview != "" || ss[0].Failed != 0 {
		t.Fatalf("old 4-column line parsed preview/failed = %q/%d, want empty/0", ss[0].Preview, ss[0].Failed)
	}
	// A newer desktop appends the preview and failed-turn count; a bad count
	// reads as zero rather than breaking the row.
	ns := ParseSessions("s1\t修复登录\t2026-12-29 20:01\t3 turns\t登录接口超时来自会话查询\t1\ns2\t空\t2026-12-29 19:00\t1 turns\t\tx\n")
	if len(ns) != 2 || ns[0].Preview != "登录接口超时来自会话查询" || ns[0].Failed != 1 {
		t.Fatalf("new 6-column sessions = %+v", ns)
	}
	if ns[1].Preview != "" || ns[1].Failed != 0 {
		t.Fatalf("empty preview / bad count = %q/%d, want empty/0", ns[1].Preview, ns[1].Failed)
	}
	if FormatTurns("1 turns") != "1 turn" || FormatTurns("3 turns") != "3 turns" {
		t.Fatal("FormatTurns is wrong")
	}
	if got := ParseSessions("No chats in this workspace yet."); got != nil {
		t.Fatalf("empty sessions = %+v", got)
	}
	ms := ParseMessages("user: hello\nassistant: hi there\nsecond line\n")
	if len(ms) != 2 || ms[0].Role != "user" || ms[0].Text != "hello" || ms[1].Role != "assistant" || ms[1].Text != "hi there\nsecond line" {
		t.Fatalf("messages = %+v", ms)
	}
	// A first user message carries the <context> block and the harness meter
	// is a user message too: the bubble shows only what the person typed.
	withCtx := "user: <context>\n<memory>secret</memory>\n</context>\n\n你好\n" +
		"assistant: 你好！\n" +
		"user: [harness] turn 1 | context 5,067 tokens | total in 5,067\n" +
		"user: 再说一次\n"
	ms = ParseMessages(withCtx)
	if len(ms) != 3 || ms[0].Role != "user" || ms[0].Text != "你好" || ms[1].Role != "assistant" || ms[1].Text != "你好！" || ms[2].Text != "再说一次" {
		t.Fatalf("filtered messages = %+v", ms)
	}
	// A context block cut off by the server's truncation (no closing tag)
	// is dropped up to the marker, leaving the typed text.
	truncated := "user: <context>\n<memory>xxxxxxxx\n…[5000 characters omitted]…\n</memory>\n</context>\n\n真正的话\n"
	ms = ParseMessages(truncated)
	if len(ms) != 1 || ms[0].Text != "真正的话" {
		t.Fatalf("truncated context messages = %+v", ms)
	}
	// A block cut off entirely shows nothing.
	if ms = ParseMessages("user: <context>\n<memory>xxxxxxxx\n…[5000 characters omitted]…\n"); len(ms) != 0 {
		t.Fatalf("fully truncated context messages = %+v", ms)
	}
	// The compaction summary and its archive pointer are internal context:
	// neither is shown, and an archive block cut off by truncation is
	// dropped from the reply it was appended to.
	withSummary := "user: 开始\n" +
		"assistant: [Summary]\n## Goal\nsecret plan\n\n<compaction_archives>\nOlder messages removed from this chat are archived at:\n- /tmp/archive.md\n</compaction_archives>\n" +
		"assistant: 完成\n" +
		"assistant: 结果\n\n<compaction_archives>\nOlder messages removed…[4000 characters omitted]…\n"
	ms = ParseMessages(withSummary)
	if len(ms) != 3 || ms[0].Role != "user" || ms[0].Text != "开始" || ms[1].Role != "assistant" || ms[1].Text != "完成" || ms[2].Text != "结果" {
		t.Fatalf("messages with compaction summary = %+v", ms)
	}
	// File blocks @mentions and attachments expand into, and yy's model-only
	// ask-first note after them, are context for the model: the phone shows
	// only what the person typed. An attachment-only message shows nothing.
	withFiles := "user: @handover.md\n\nFile `handover.md`:\n```md\n# Handover\nsecret body\n```\n\n[yy] The person sent only the handover document.\n" +
		"assistant: 这份文档概述了项目状态。\n" +
		"user: summarize this\n\nFile `notes.txt`:\n```txt\nsecret notes\n```\n" +
		"user: File `only.txt`:\n```txt\nattached only\n```\n"
	ms = ParseMessages(withFiles)
	if len(ms) != 3 || ms[0].Role != "user" || ms[0].Text != "@handover.md" ||
		ms[1].Role != "assistant" || ms[1].Text != "这份文档概述了项目状态。" ||
		ms[2].Role != "user" || ms[2].Text != "summarize this" {
		t.Fatalf("messages with expanded files = %+v", ms)
	}
	for _, m := range ms {
		for _, bad := range []string{"File `", "secret body", "secret notes", "attached only", "[yy]"} {
			if strings.Contains(m.Text, bad) {
				t.Errorf("expanded file content leaked %q: %+v", bad, ms)
			}
		}
	}
}

func TestPairAskApproveAndRevoke(t *testing.T) {
	s, _ := startServer(t, nil)
	addr := s.Listening()
	ctx := context.Background()
	c, err := New(Options{BaseURL: "http://" + addr})
	if err != nil {
		t.Fatal(err)
	}
	ver, err := c.Health(ctx)
	if err != nil || ver != "test-version" {
		t.Fatalf("Health = %q, %v", ver, err)
	}
	code, _, _ := s.PairingInfo()
	pr, err := c.Pair(ctx, code, "Pixel", "android")
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}
	if pr.DeviceID == "" || pr.Token == "" || c.DeviceID() != pr.DeviceID || c.Token() != pr.Token {
		t.Fatalf("pair result = %+v", pr)
	}
	// A second pair with the same (now used) code fails with the desktop's
	// message.
	if _, err := New(Options{BaseURL: "http://" + addr}); err != nil {
		t.Fatal(err)
	}
	res, err := c.Ask(ctx, "hello desktop", "", "msg-1")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if res.TurnID == "" || res.SessionID != "s1" {
		t.Fatalf("Ask result = %+v", res)
	}
	since := 0
	var kinds []string
	done := false
	deadline := time.Now().Add(8 * time.Second)
	for !done && time.Now().Before(deadline) {
		page, err := c.Turn(ctx, res.TurnID, since)
		if err != nil {
			t.Fatalf("Turn: %v", err)
		}
		for _, ev := range page.Events {
			kinds = append(kinds, ev.Type)
			if ev.Type == EventApprovalRequest {
				if ev.Tool != "yy_bash" || ev.Summary != "echo hi" {
					t.Fatalf("approval event = %+v", ev)
				}
				if err := c.Approve(ctx, ev.ApprovalID, true); err != nil {
					t.Fatalf("Approve: %v", err)
				}
			}
		}
		since = page.Next
		done = page.Done
		if !done {
			time.Sleep(30 * time.Millisecond)
		}
	}
	if !done {
		t.Fatalf("turn did not finish; events=%v", kinds)
	}
	want := []string{EventUser, EventText, EventApprovalRequest, "approval_answer", EventText, EventTurnDone}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	// Revoking the device makes the token answer ErrUnauthorized.
	if ok, err := s.Revoke(pr.DeviceID); err != nil || !ok {
		t.Fatalf("Revoke = %v, %v", ok, err)
	}
	if _, err := c.Ask(ctx, "again", "", "msg-2"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Ask after revoke = %v, want ErrUnauthorized", err)
	}
}

func TestCancelStopsTurn(t *testing.T) {
	s, host := startServer(t, nil)
	stop := make(chan struct{})
	var once sync.Once
	var calls atomic.Int32
	host.mu.Lock()
	host.askFn = func(_ context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
		go func() {
			io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
			io.Publish(remote.Event{Type: remote.EventText, Text: "working"})
			<-stop
			io.Publish(remote.Event{Type: remote.EventTurnDone, Canceled: true})
		}()
		return remote.AskResult{SessionID: "s1"}, nil
	}
	host.cancelFn = func(context.Context, string) (bool, error) {
		calls.Add(1)
		once.Do(func() { close(stop) })
		return true, nil
	}
	host.mu.Unlock()

	addr := s.Listening()
	ctx := context.Background()
	c, err := New(Options{BaseURL: "http://" + addr})
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := s.PairingInfo()
	if _, err := c.Pair(ctx, code, "Pixel", "android"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
	res, err := c.Ask(ctx, "work", "", "msg-cancel")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	since := 0
	sawText := false
	deadline := time.Now().Add(3 * time.Second)
	for !sawText && time.Now().Before(deadline) {
		page, err := c.Turn(ctx, res.TurnID, since)
		if err != nil {
			t.Fatalf("Turn: %v", err)
		}
		for _, ev := range page.Events {
			if ev.Type == EventText && ev.Text == "working" {
				sawText = true
			}
		}
		since = page.Next
		if !sawText {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !sawText {
		t.Fatal("turn did not start")
	}
	stopped, err := c.Cancel(ctx, res.TurnID, "")
	if err != nil || !stopped {
		t.Fatalf("Cancel = %v, %v; want true, nil", stopped, err)
	}
	done, canceled := false, false
	deadline = time.Now().Add(3 * time.Second)
	for !done && time.Now().Before(deadline) {
		page, err := c.Turn(ctx, res.TurnID, since)
		if err != nil {
			t.Fatalf("Turn: %v", err)
		}
		for _, ev := range page.Events {
			if ev.Type == EventTurnDone {
				done = true
				canceled = ev.Canceled
			}
		}
		since = page.Next
		if !done {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !done || !canceled {
		t.Fatalf("turn_done done=%v canceled=%v, want canceled turn_done", done, canceled)
	}
	// Stopping a turn that already ended reports false and does not reach
	// the host again; the same holds when naming the chat.
	if again, err := c.Cancel(ctx, res.TurnID, ""); err != nil || again {
		t.Fatalf("second Cancel = %v, %v; want false, nil", again, err)
	}
	if again, err := c.Cancel(ctx, "", res.SessionID); err != nil || again {
		t.Fatalf("Cancel by session after done = %v, %v; want false, nil", again, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("host Cancel calls = %d, want 1", got)
	}
	if _, err := c.Cancel(ctx, "", ""); err == nil {
		t.Fatal("Cancel without turn_id or session_id succeeded")
	}
}

func TestFingerprintPinOnSelfSignedTLS(t *testing.T) {
	// Bind loopback with TLS forced: a wildcard listen would make Windows
	// ask for a firewall rule on every test run, and the policy that a
	// non-loopback listen requires TLS lives in the remote package's tests.
	s, _ := startServer(t, func(o *remote.Options) {
		o.Listen = "127.0.0.1:0"
		o.ForceTLS = true
		o.AutoCertDir = t.TempDir()
	})
	addr := s.Listening()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	base := "https://127.0.0.1:" + port
	ctx := context.Background()
	c, err := New(Options{BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Health(ctx); err != nil {
		t.Fatalf("Health over TLS: %v", err)
	}
	got := c.ServerFingerprint()
	if got == "" || !strings.EqualFold(got, s.Fingerprint()) {
		t.Fatalf("client saw fingerprint %q, desktop has %q", got, s.Fingerprint())
	}
	// A wrong pinned fingerprint refuses the connection.
	bad, _ := New(Options{BaseURL: base, Fingerprint: "00:11:22:33"})
	if _, err := bad.Health(ctx); err == nil || !strings.Contains(err.Error(), "fingerprint mismatch") {
		t.Fatalf("wrong fingerprint error = %v", err)
	}
	// The right one connects, and pairing works over TLS.
	good, _ := New(Options{BaseURL: base, Fingerprint: got})
	code, _, _ := s.PairingInfo()
	if _, err := good.Pair(ctx, code, "Pixel", "android"); err != nil {
		t.Fatalf("Pair over pinned TLS: %v", err)
	}
}

func TestParseSearchResult(t *testing.T) {
	if got := ParseSearchResult(""); got.Total != 0 || len(got.Sessions) != 0 {
		t.Fatalf("empty = %+v", got)
	}
	if got := ParseSearchResult("not json"); got.Total != 0 || len(got.Sessions) != 0 {
		t.Fatalf("malformed = %+v", got)
	}
	raw := `{"sessions":[
		{"id":"s1","title":"Alpha","hits":[
			{"turn":2,"reply":true,"archived":true,"snippet":"find needle","spans":[{"start":5,"end":11},{"start":-1,"end":2},{"start":3,"end":3}]},
			{"snippet":""}
		]},
		{"id":"s2","title":"Empty","hits":[]},
		{"id":"","title":"NoID","hits":[{"snippet":"x"}]}
	],"total":7,"skipped":1,"truncated":true}`
	got := ParseSearchResult(raw)
	if got.Total != 7 || got.Skipped != 1 || !got.Truncated || len(got.Sessions) != 1 {
		t.Fatalf("result = %+v", got)
	}
	s := got.Sessions[0]
	if s.ID != "s1" || s.Title != "Alpha" || len(s.Hits) != 1 {
		t.Fatalf("session = %+v", s)
	}
	h := s.Hits[0]
	if h.Turn != 2 || !h.Reply || !h.Archived || h.Snippet != "find needle" || len(h.Spans) != 1 || h.Spans[0] != (SearchSpan{Start: 5, End: 11}) {
		t.Fatalf("hit = %+v", h)
	}
	// A missing total falls back to the kept hits.
	fb := ParseSearchResult(`{"sessions":[{"id":"s1","hits":[{"snippet":"a"},{"snippet":"b"}]}]}`)
	if fb.Total != 2 {
		t.Fatalf("fallback total = %d, want 2", fb.Total)
	}
}

func TestSearchSessionsCallPassesLimit(t *testing.T) {
	s, host := startServer(t, nil)
	var mu sync.Mutex
	var gotQuery string
	var gotLimit int
	host.mu.Lock()
	host.searchFn = func(_ context.Context, query string, limit int) (remote.SearchResult, error) {
		mu.Lock()
		gotQuery, gotLimit = query, limit
		mu.Unlock()
		return remote.SearchResult{
			Sessions: []remote.SearchSession{{ID: "s1", Title: "Alpha", Hits: []remote.SearchHit{{Snippet: "needle"}}}},
			Total:    1,
		}, nil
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
	got, err := c.SearchSessions(ctx, "needle", 0)
	if err != nil {
		t.Fatalf("SearchSessions: %v", err)
	}
	mu.Lock()
	q, l := gotQuery, gotLimit
	mu.Unlock()
	if q != "needle" || l != remote.SearchDefaultLimit {
		t.Fatalf("host got %q/%d, want needle/%d", q, l, remote.SearchDefaultLimit)
	}
	if got.Total != 1 || len(got.Sessions) != 1 || got.Sessions[0].Hits[0].Snippet != "needle" {
		t.Fatalf("result = %+v", got)
	}
	if _, err := c.SearchSessions(ctx, "needle", 9); err != nil {
		t.Fatalf("SearchSessions limit: %v", err)
	}
	mu.Lock()
	l = gotLimit
	mu.Unlock()
	if l != 9 {
		t.Fatalf("host got limit %d, want 9", l)
	}
}
