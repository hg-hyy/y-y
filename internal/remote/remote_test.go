package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/seal"
)

// fakeHost is a Host for tests: it records asks and runs a scripted turn.
type fakeHost struct {
	mu        sync.Mutex
	asks      []AskRequest
	askFn     func(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error)
	sessions  []SessionInfo
	screen    ScreenResult
	screenErr error
	cancelFn  func(ctx context.Context, turnID string) (bool, error)
	searchFn  func(ctx context.Context, query string, limit int) (SearchResult, error)
	usageFn   func(ctx context.Context, sessionID string) (UsageResult, error)
	wsTreeFn  func(ctx context.Context, path string, depth int) (WSTreeResult, error)
	wsGitFn   func(ctx context.Context) (WSGitResult, error)
}

func (h *fakeHost) Ask(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error) {
	h.mu.Lock()
	h.asks = append(h.asks, req)
	fn := h.askFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, req, io)
	}
	go func() {
		io.Publish(Event{Type: EventText, Text: "hello"})
		io.Publish(Event{Type: EventTurnDone})
	}()
	return AskResult{SessionID: "s1"}, nil
}

func (h *fakeHost) Sessions(context.Context) ([]SessionInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]SessionInfo(nil), h.sessions...), nil
}

func (h *fakeHost) Transcript(context.Context, string) ([]Message, error) {
	return []Message{{Role: "user", Text: "hi"}, {Role: "assistant", Text: "hello"}}, nil
}

func (h *fakeHost) Screen(context.Context) (ScreenResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.screen, h.screenErr
}

func (h *fakeHost) Models(context.Context, string) (ModelsResult, error) {
	return ModelsResult{Models: []ModelInfo{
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

func (h *fakeHost) SearchSessions(ctx context.Context, query string, limit int) (SearchResult, error) {
	h.mu.Lock()
	fn := h.searchFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, query, limit)
	}
	return SearchResult{}, nil
}

func (h *fakeHost) Usage(ctx context.Context, sessionID string) (UsageResult, error) {
	h.mu.Lock()
	fn := h.usageFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, sessionID)
	}
	return UsageResult{}, nil
}

func (h *fakeHost) WSTree(ctx context.Context, path string, depth int) (WSTreeResult, error) {
	h.mu.Lock()
	fn := h.wsTreeFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx, path, depth)
	}
	return WSTreeResult{}, nil
}

func (h *fakeHost) WSGit(ctx context.Context) (WSGitResult, error) {
	h.mu.Lock()
	fn := h.wsGitFn
	h.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return WSGitResult{}, nil
}

func (h *fakeHost) PickModel(_ context.Context, _, id string) (string, error) {
	if id != "m1" && id != "m2" {
		return "", errors.New("unknown model")
	}
	if id == "m2" {
		return "Smart", nil
	}
	return "Fast", nil
}

type fixedClock struct{ t time.Time }

func (c *fixedClock) now() time.Time { return c.t }

// headerRT adds the device auth headers to every request.
type headerRT struct {
	base  http.RoundTripper
	devID string
	token string
	now   func() time.Time
}

var testNonce atomic.Int64

func (h *headerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	if h.token != "" {
		r.Header.Set("Authorization", "Bearer "+h.token)
		r.Header.Set("X-YY-Device", h.devID)
		r.Header.Set("X-YY-Time", itoa(h.now().Unix()))
		r.Header.Set("X-YY-Nonce", "n"+itoa(testNonce.Add(1)))
	}
	base := h.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// newTestServer starts a loopback server with a temp devices file.
func newTestServer(t *testing.T, host Host, mutate func(*Options)) (*Server, *fixedClock, *headerRT) {
	t.Helper()
	clk := &fixedClock{t: time.Unix(1700000000, 0)}
	opts := Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		ApprovalTimeout: 2 * time.Second,
		Host:            host,
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		Version:         "test",
		Now:             clk.now,
	}
	if mutate != nil {
		mutate(&opts)
	}
	s, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(s.Stop)
	rt := &headerRT{now: clk.now}
	return s, clk, rt
}

// pairDevice pairs a fresh key with the server's active code and returns the
// device, its token and its private key.
func pairDevice(t *testing.T, s *Server, rt *headerRT, addr, name string) (Device, string, ed25519.PrivateKey) {
	t.Helper()
	code, _, _ := s.PairingInfo()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	payload := pairPayload(code, name, "android", pubB64)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))
	body, _ := json.Marshal(pairRequest{Code: code, Name: name, Platform: "android", PubKey: pubB64, Sig: sig})
	client := &http.Client{Transport: rt}
	res, err := client.Post("http://"+addr+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("pair status %d: %s", res.StatusCode, b)
	}
	var out pairResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	dev, ok := s.devices.get(out.DeviceID)
	if !ok {
		t.Fatalf("paired device %s not stored", out.DeviceID)
	}
	return dev, out.Token, priv
}

func TestValidateListen(t *testing.T) {
	if err := ValidateListen("127.0.0.1:8765", "", "", ""); err != nil {
		t.Errorf("loopback without TLS: %v", err)
	}
	if err := ValidateListen("[::1]:8765", "", "", ""); err != nil {
		t.Errorf("ipv6 loopback without TLS: %v", err)
	}
	if err := ValidateListen("192.168.1.3:8765", "", "", ""); !errors.Is(err, ErrTLSRequired) {
		t.Errorf("non-loopback without TLS = %v, want ErrTLSRequired", err)
	}
	if err := ValidateListen("192.168.1.3:8765", "c.pem", "k.pem", ""); err != nil {
		t.Errorf("non-loopback with cert/key: %v", err)
	}
	if err := ValidateListen("192.168.1.3:8765", "", "", t.TempDir()); err != nil {
		t.Errorf("non-loopback with AutoCertDir: %v", err)
	}
	if err := ValidateListen("nonsense", "", "", ""); !errors.Is(err, ErrBadListen) {
		t.Errorf("bad listen = %v, want ErrBadListen", err)
	}
}

func TestNonLoopbackWithoutTLSRefusesToStart(t *testing.T) {
	s, err := New(Options{Listen: "0.0.0.0:0", DevicesPath: filepath.Join(t.TempDir(), "d.json"), Host: &fakeHost{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); !errors.Is(err, ErrTLSRequired) {
		t.Fatalf("Start on 0.0.0.0 without TLS = %v, want ErrTLSRequired", err)
	}
}

func TestPairingLockRegenerateAndSingleUse(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	client := &http.Client{Transport: rt}

	code, _, url := s.PairingInfo()
	if len(code) != 6 || !strings.Contains(url, "/pair#code="+code) {
		t.Fatalf("pairing info = %q %q", code, url)
	}
	// A bad signature does not consume the code but is rejected.
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	// Five wrong codes (signed properly) lock pairing.
	wrongCode := "000000"
	if code == wrongCode {
		wrongCode = "111111"
	}
	wrongSig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, pairPayload(wrongCode, "x", "ios", pubB64)))
	for i := 0; i < 5; i++ {
		body, _ := json.Marshal(pairRequest{Code: wrongCode, Name: "x", Platform: "ios", PubKey: pubB64, Sig: wrongSig})
		res, err := client.Post("http://"+addr+"/pair", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	good := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, pairPayload(code, "phone", "ios", pubB64)))
	body, _ := json.Marshal(pairRequest{Code: code, Name: "phone", Platform: "ios", PubKey: pubB64, Sig: good})
	res, err := client.Post("http://"+addr+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == 200 {
		t.Fatalf("pairing succeeded while locked")
	}
	// Regenerating clears the lock and mints a new code.
	newCode, _ := s.RegeneratePairingCode()
	if newCode == code {
		t.Fatalf("regenerate kept the old code")
	}
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	if len(dev.Scopes) != 2 || dev.Scopes[0] != ScopeRead || dev.Scopes[1] != ScopeChat {
		t.Fatalf("new device scopes = %v, want read+chat", dev.Scopes)
	}
	if token == "" {
		t.Fatal("no token returned")
	}
	// The code is single use: replaying it fails.
	body, _ = json.Marshal(pairRequest{Code: newCode, Name: "again", Platform: "ios", PubKey: pubB64, Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, pairPayload(newCode, "again", "ios", pubB64)))})
	res, err = client.Post("http://"+addr+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == 200 {
		t.Fatal("a pairing code was accepted twice")
	}
}

func TestDevicesFileHashedSignedAndTamperRefused(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	_, token, _ := pairDevice(t, s, rt, s.Listening(), "phone")
	raw, err := os.ReadFile(s.opts.DevicesPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), token) {
		t.Fatal("devices.json holds the plaintext token")
	}
	if !strings.Contains(string(raw), "token_hash") {
		t.Fatalf("devices.json has no token hash: %s", raw)
	}
	if !seal.VerifyFile(s.opts.DevicesPath, raw) {
		t.Fatal("devices.json is not signed")
	}
	// A tampered file is ignored and every token is refused.
	tampered := bytes.Replace(raw, []byte(`"read"`), []byte(`"write"`), 1)
	if err := os.WriteFile(s.opts.DevicesPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := New(Options{Listen: "127.0.0.1:0", DevicesPath: s.opts.DevicesPath, Host: host})
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Tampered() {
		t.Fatal("tampered devices.json was not detected")
	}
	if _, ok := s2.devices.byToken(token); ok {
		t.Fatal("a token from a tampered file was accepted")
	}
}

func TestAuthHeadersAndReplay(t *testing.T) {
	host := &fakeHost{}
	s, clk, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")

	do := func(set func(*http.Request)) int {
		req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if set != nil {
			set(req)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	auth := func(r *http.Request, nonce string, at time.Time) {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-YY-Device", dev.ID)
		r.Header.Set("X-YY-Time", itoa(at.Unix()))
		r.Header.Set("X-YY-Nonce", nonce)
	}
	now := clk.t
	if got := do(nil); got != http.StatusUnauthorized {
		t.Errorf("no auth = %d, want 401", got)
	}
	if got := do(func(r *http.Request) { auth(r, "a1", now); r.Header.Set("X-YY-Device", "dev_other") }); got != http.StatusUnauthorized {
		t.Errorf("wrong device header = %d, want 401", got)
	}
	if got := do(func(r *http.Request) { auth(r, "a2", now.Add(-5*time.Minute)) }); got != http.StatusUnauthorized {
		t.Errorf("stale timestamp = %d, want 401", got)
	}
	if got := do(func(r *http.Request) { auth(r, "a3", now) }); got == http.StatusUnauthorized {
		t.Errorf("valid auth rejected")
	}
	if got := do(func(r *http.Request) { auth(r, "a3", now) }); got != http.StatusUnauthorized {
		t.Errorf("replayed nonce = %d, want 401", got)
	}
	if got := do(func(r *http.Request) { auth(r, "a4", now); r.Header.Set("Authorization", "Bearer wrong") }); got != http.StatusUnauthorized {
		t.Errorf("bad token = %d, want 401", got)
	}
}

func TestRevokeAndScopes(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	dev, token, _ := pairDevice(t, s, rt, s.Listening(), "phone")
	if ok, err := s.SetScopes(dev.ID, []string{"read", "chat", "write"}); err != nil || !ok {
		t.Fatalf("SetScopes = %v, %v", ok, err)
	}
	got, _ := s.devices.get(dev.ID)
	if !got.HasScope(ScopeWrite) {
		t.Fatalf("scopes after SetScopes = %v", got.Scopes)
	}
	if ok, err := s.Revoke(dev.ID); err != nil || !ok {
		t.Fatalf("Revoke = %v, %v", ok, err)
	}
	if _, ok := s.devices.byToken(token); ok {
		t.Fatal("token still valid after revoke")
	}
	if ok, err := s.Revoke(dev.ID); err != nil || ok {
		t.Fatalf("second Revoke = %v, %v", ok, err)
	}
}

func TestToolScopeMapping(t *testing.T) {
	s, _ := New(Options{DevicesPath: filepath.Join(t.TempDir(), "d.json"), Host: &fakeHost{}})
	readOnly := []string{ScopeRead, ScopeChat}
	for name, want := range map[string]bool{
		"yy_read_file": true, "yy_search": true, "yy_ask": true, "yy_turn": true, "yy_approve": true,
		"yy_answer": true, "yy_cancel": true, "yy_write_file": false, "yy_edit_file": false, "yy_bash": false, "yy_screen": false,
		"yy_llm_list": true, "yy_llm_pick": true, "yy_list_sessions": true, "yy_read_session": true, "yy_search_sessions": true,
		"yy_usage": true, "yy_ws_tree": true, "yy_ws_git": true,
	} {
		if got := s.toolAllowed(readOnly, name); got != want {
			t.Errorf("read+chat allows %s = %v, want %v", name, got, want)
		}
	}
	all := []string{ScopeRead, ScopeChat, ScopeWrite, ScopeDesktop}
	for _, name := range []string{"yy_write_file", "yy_edit_file", "yy_bash", "yy_screen"} {
		if !s.toolAllowed(all, name) {
			t.Errorf("all scopes should allow %s", name)
		}
	}
}

// connect opens an MCP session to the server as dev.
func connect(t *testing.T, addr string, rt *headerRT, devID, token string) *mcp.ClientSession {
	t.Helper()
	hc := &http.Client{Transport: &headerRT{base: http.DefaultTransport, devID: devID, token: token, now: rt.now}}
	tr := &mcp.StreamableClientTransport{Endpoint: "http://" + addr + "/mcp", HTTPClient: hc}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatalf("mcp connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func toolNames(t *testing.T, cs *mcp.ClientSession) map[string]bool {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	out := map[string]bool{}
	for _, tool := range res.Tools {
		out[tool.Name] = true
	}
	return out
}

func TestMCPToolListFollowsScopes(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")

	names := toolNames(t, connect(t, addr, rt, dev.ID, token))
	for _, want := range []string{"yy_read_file", "yy_search", "yy_ask", "yy_turn", "yy_approve", "yy_answer", "yy_cancel", "yy_llm_list", "yy_llm_pick", "yy_list_sessions", "yy_read_session", "yy_search_sessions", "yy_usage", "yy_ws_tree", "yy_ws_git"} {
		if !names[want] {
			t.Errorf("read+chat device lacks %s: %v", want, names)
		}
	}
	for _, unwanted := range []string{"yy_write_file", "yy_edit_file", "yy_bash", "yy_screen"} {
		if names[unwanted] {
			t.Errorf("read+chat device sees %s: %v", unwanted, names)
		}
	}
	if ok, err := s.SetScopes(dev.ID, []string{"read", "chat", "write"}); err != nil || !ok {
		t.Fatalf("SetScopes = %v, %v", ok, err)
	}
	names = toolNames(t, connect(t, addr, rt, dev.ID, token))
	if !names["yy_write_file"] || !names["yy_bash"] {
		t.Errorf("write scope did not add write tools: %v", names)
	}
	if names["yy_screen"] {
		t.Errorf("write device sees yy_screen without desktop scope")
	}
	if ok, err := s.SetScopes(dev.ID, []string{"read", "chat", "write", "desktop"}); err != nil || !ok {
		t.Fatalf("SetScopes = %v, %v", ok, err)
	}
	names = toolNames(t, connect(t, addr, rt, dev.ID, token))
	if !names["yy_screen"] {
		t.Errorf("desktop scope did not add yy_screen: %v", names)
	}
}

// TestModelTools checks yy_llm_list and yy_llm_pick reach the host, require a
// chat scope for the pick and reject an unknown model.
func TestModelTools(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, token)
	text, err := callText(t, cs, "yy_llm_list", map[string]any{"session_id": "s1"})
	if err != nil {
		t.Fatalf("yy_llm_list: %v", err)
	}
	var list ModelsResult
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		t.Fatalf("yy_llm_list answer %q: %v", text, err)
	}
	if list.Current != "m1" || len(list.Models) != 2 || list.Models[0].ID != "m1" || !list.Models[0].Active {
		t.Fatalf("models = %+v", list)
	}
	text, err = callText(t, cs, "yy_llm_pick", map[string]any{"session_id": "s1", "model_id": "m2"})
	if err != nil {
		t.Fatalf("yy_llm_pick: %v", err)
	}
	if !strings.Contains(text, `"current":"Smart"`) {
		t.Fatalf("yy_llm_pick answer = %q", text)
	}
	if _, err := callText(t, cs, "yy_llm_pick", map[string]any{"model_id": "nope"}); err == nil {
		t.Fatal("yy_llm_pick accepted an unknown model")
	}
}

func callText(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, error) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	text := ""
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}
	if res.IsError {
		return text, errors.New(text)
	}
	return text, nil
}

func TestAskTurnDedupeAndApproval(t *testing.T) {
	host := &fakeHost{}
	host.askFn = func(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error) {
		go func() {
			io.Publish(Event{Type: EventText, Text: "working"})
			allow, answered := io.AskApproval(ctx, ApprovalRequest{Tool: "yy_bash", Summary: "echo hi", Impact: "runs a command"})
			if !answered || !allow {
				io.Publish(Event{Type: EventText, Text: "denied"})
			} else {
				io.Publish(Event{Type: EventText, Text: "allowed"})
			}
			io.Publish(Event{Type: EventTurnDone})
		}()
		return AskResult{SessionID: "s1"}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, token)

	text, err := callText(t, cs, "yy_ask", map[string]any{"prompt": "run it", "client_msg_id": "m1"})
	if err != nil {
		t.Fatalf("yy_ask: %v", err)
	}
	var started struct {
		TurnID    string `json:"turn_id"`
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil {
		t.Fatalf("yy_ask result: %s", text)
	}
	if started.TurnID == "" || started.SessionID != "s1" {
		t.Fatalf("yy_ask = %s", text)
	}
	// The same client_msg_id returns the same turn.
	again, err := callText(t, cs, "yy_ask", map[string]any{"prompt": "run it", "client_msg_id": "m1"})
	if err != nil || again != text {
		t.Fatalf("duplicate ask = %q, %v; want %q", again, err, text)
	}

	var approvalID string
	since := 0
	deadline := time.Now().Add(3 * time.Second)
	for approvalID == "" && time.Now().Before(deadline) {
		pageText, err := callText(t, cs, "yy_turn", map[string]any{"turn_id": started.TurnID, "since": since})
		if err != nil {
			t.Fatalf("yy_turn: %v", err)
		}
		var page TurnPage
		if err := json.Unmarshal([]byte(pageText), &page); err != nil {
			t.Fatalf("yy_turn result: %s", pageText)
		}
		for _, ev := range page.Events {
			if ev.Type == EventApprovalRequest {
				approvalID = ev.ApprovalID
			}
		}
		since = page.Next
		time.Sleep(20 * time.Millisecond)
	}
	if approvalID == "" {
		t.Fatal("no approval_request event arrived")
	}
	if _, err := callText(t, cs, "yy_approve", map[string]any{"approval_id": approvalID, "allow": true}); err != nil {
		t.Fatalf("yy_approve: %v", err)
	}
	done := false
	last := ""
	for !done && time.Now().Before(time.Now().Add(3*time.Second)) {
		pageText, err := callText(t, cs, "yy_turn", map[string]any{"turn_id": started.TurnID, "since": since})
		if err != nil {
			t.Fatalf("yy_turn: %v", err)
		}
		var page TurnPage
		_ = json.Unmarshal([]byte(pageText), &page)
		for _, ev := range page.Events {
			if ev.Type == EventText {
				last = ev.Text
			}
			if ev.Type == EventTurnDone {
				done = true
			}
		}
		since = page.Next
		if !done {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !done || last != "allowed" {
		t.Fatalf("turn ended done=%v last=%q, want allowed", done, last)
	}
}

func TestApprovalTimeoutDisconnectAndDesktop(t *testing.T) {
	host := &fakeHost{}
	s, clk, _ := newTestServer(t, host, nil)
	_ = clk
	// Timeout: short timeout server.
	s.opts.ApprovalTimeout = 60 * time.Millisecond
	io := &turnIO{s: s, turn: "t1", device: "dev_a"}
	allow, answered := io.AskApproval(context.Background(), ApprovalRequest{Tool: "desktop_mouse", Summary: "click"})
	if allow || answered {
		t.Fatalf("timeout approval = allow:%v answered:%v, want deny/no answer", allow, answered)
	}
	page, _ := s.hub.page("t1", 0)
	var req, ans bool
	for _, ev := range page.Events {
		if ev.Type == EventApprovalRequest {
			req = true
		}
		if ev.Type == EventApprovalAnswer && ev.Answer == "deny" && ev.By == "timeout" {
			ans = true
		}
	}
	if !req || !ans {
		t.Fatalf("timeout events req=%v deny=%v: %+v", req, ans, page.Events)
	}

	// Phone disconnect (ctx cancelled) is not an answer and publishes no deny.
	s.opts.ApprovalTimeout = 5 * time.Second
	io2 := &turnIO{s: s, turn: "t2", device: "dev_a"}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()
	if allow, answered := io2.AskApproval(ctx, ApprovalRequest{Tool: "yy_bash"}); allow || answered {
		t.Fatalf("cancelled approval = allow:%v answered:%v", allow, answered)
	}
	page2, _ := s.hub.page("t2", 0)
	for _, ev := range page2.Events {
		if ev.Type == EventApprovalAnswer {
			t.Fatalf("disconnect published an answer: %+v", ev)
		}
	}

	// Desktop answer resolves the pending approval and marks who answered.
	io3 := &turnIO{s: s, turn: "t3", device: "dev_a"}
	done := make(chan [2]bool, 1)
	go func() {
		allow, answered := io3.AskApproval(context.Background(), ApprovalRequest{Tool: "yy_bash"})
		done <- [2]bool{allow, answered}
	}()
	deadline := time.Now().Add(2 * time.Second)
	var apID string
	for apID == "" && time.Now().Before(deadline) {
		io3.mu.Lock()
		apID = io3.approvalID
		io3.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	if apID == "" {
		t.Fatal("approval was not registered")
	}
	// Another device may not answer it.
	if err := s.resolveApproval(apID, true, "", "dev_other"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("other device approve = %v, want ErrForbidden", err)
	}
	io3.CloseApproval(true, "desktop")
	res := <-done
	if !res[0] || !res[1] {
		t.Fatalf("desktop approval = %v, want allow+answered", res)
	}
	page3, _ := s.hub.page("t3", 0)
	found := false
	for _, ev := range page3.Events {
		if ev.Type == EventApprovalAnswer && ev.By == "desktop" && ev.Answer == "allow" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no desktop approval_answer event: %+v", page3.Events)
	}
}

func TestAskQuestionAndAnswer(t *testing.T) {
	s, _, _ := newTestServer(t, &fakeHost{}, nil)
	io := &turnIO{s: s, turn: "tq", device: "dev_a"}
	got := make(chan string, 1)
	go func() {
		answer, answered := io.AskQuestion(context.Background(), QuestionRequest{Question: "pick", Options: []string{"a", "b"}, Multi: false})
		if answered {
			got <- answer
		}
	}()
	var askID string
	deadline := time.Now().Add(2 * time.Second)
	for askID == "" && time.Now().Before(deadline) {
		io.mu.Lock()
		askID = io.askID
		io.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	if askID == "" {
		t.Fatal("question was not registered")
	}
	if err := s.resolveQuestion(askID, "b", "", "dev_a"); err != nil {
		t.Fatalf("resolveQuestion: %v", err)
	}
	if answer := <-got; answer != "b" {
		t.Fatalf("answer = %q, want b", answer)
	}
}

func TestHubTrimSetsReset(t *testing.T) {
	h := newHub()
	h.publish("t", Event{Type: EventText, Text: "a"})
	for i := 0; i < maxTurnEvents+5; i++ {
		h.publish("t", Event{Type: EventText, Text: "x"})
	}
	page, ok := h.page("t", 0)
	if !ok {
		t.Fatal("turn missing")
	}
	if !page.Reset {
		t.Fatal("a trimmed turn did not set reset")
	}
	if len(page.Events) != maxTurnEvents {
		t.Fatalf("kept %d events, want %d", len(page.Events), maxTurnEvents)
	}
	if _, ok := h.page("missing", 0); ok {
		t.Fatal("unknown turn returned a page")
	}
	// Sequence numbers are global: a fresh, untrimmed turn starts past 1
	// without anything having been dropped, so it must not report reset.
	h.publish("u", Event{Type: EventText, Text: "a"})
	h.publish("u", Event{Type: EventText, Text: "b"})
	if page, _ := h.page("u", 0); page.Reset {
		t.Fatal("an untrimmed turn read from the start reported reset")
	}
	first := h.turns["u"].events[0].Seq
	if page, _ := h.page("u", first-1); page.Reset {
		t.Fatal("a cursor right before the first event reported reset")
	}
	if page, _ := h.page("u", first-2); !page.Reset {
		t.Fatal("a cursor before the retained window did not report reset")
	}
}

func TestStaticPageCSPAndPairingInfo(t *testing.T) {
	host := &fakeHost{}
	s, _, _ := newTestServer(t, host, nil)
	addr := s.Listening()
	res, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), "app.js") || !strings.Contains(string(body), "session.js") || !strings.Contains(string(body), "markdown.js") {
		t.Fatalf("index status=%d body=%s", res.StatusCode, body)
	}
	csp := res.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("CSP = %q", csp)
	}
	if strings.Contains(string(body), "<script>") || strings.Contains(string(body), "onclick=") {
		t.Fatal("index.html carries inline script")
	}
	res, err = http.Get("http://" + addr + "/app.js")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("app.js status = %d", res.StatusCode)
	}
	res, err = http.Get("http://" + addr + "/session.js")
	if err != nil {
		t.Fatal(err)
	}
	js, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(js), "parseSessionText") {
		t.Fatalf("session.js status = %d body=%s", res.StatusCode, js)
	}
	res, err = http.Get("http://" + addr + "/markdown.js")
	if err != nil {
		t.Fatal(err)
	}
	md, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(md), "renderMarkdown") {
		t.Fatalf("markdown.js status = %d body=%s", res.StatusCode, md)
	}
	// /healthz is open and leaks nothing but ok+version.
	res, err = http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	var hz map[string]any
	_ = json.NewDecoder(res.Body).Decode(&hz)
	res.Body.Close()
	if hz["ok"] != true || hz["version"] != "test" || len(hz) != 2 {
		t.Fatalf("healthz = %v", hz)
	}
	// Pairing info carries code, fingerprint-less loopback URL and expires.
	code, expires, url := s.PairingInfo()
	if len(code) != 6 || !expires.After(time.Unix(1700000000, 0)) || !strings.Contains(url, "http://127.0.0.1:0/pair#code="+code) {
		t.Fatalf("pairing info = %q %v %q", code, expires, url)
	}
}

func TestSelfSignedCert(t *testing.T) {
	dir := t.TempDir()
	cert, fp, err := ensureSelfSigned(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cert.Certificate) == 0 || !strings.Contains(fp, ":") {
		t.Fatalf("cert/fp = %v %q", len(cert.Certificate), fp)
	}
	_, fp2, err := ensureSelfSigned(dir)
	if err != nil || fp2 != fp {
		t.Fatalf("second call changed fingerprint: %q vs %q (%v)", fp2, fp, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tls.key")); err != nil {
		t.Fatalf("tls.key missing: %v", err)
	}
}

// TestRepairSameKeyUpdatesDevice checks that pairing again with the same
// phone key (the phone keeps its key) updates the existing device entry —
// same id, scopes kept, old token rotated out — instead of adding a second
// card.
func TestRepairSameKeyUpdatesDevice(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	client := &http.Client{Transport: rt}
	pairAgain := func(name string) (pairResponse, int) {
		code, _, _ := s.PairingInfo()
		payload := pairPayload(code, name, "android", pubB64)
		body, _ := json.Marshal(pairRequest{
			Code: code, Name: name, Platform: "android", PubKey: pubB64,
			Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload)),
		})
		res, err := client.Post("http://"+addr+"/pair", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("pair: %v", err)
		}
		defer res.Body.Close()
		var out pairResponse
		if res.StatusCode == 200 {
			if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
		}
		return out, res.StatusCode
	}
	first, status := pairAgain("我的手机")
	if status != 200 || first.DeviceID == "" {
		t.Fatalf("first pairing = %d %+v", status, first)
	}
	if ok, err := s.SetScopes(first.DeviceID, []string{ScopeRead, ScopeChat, ScopeWrite}); err != nil || !ok {
		t.Fatalf("SetScopes = %v, %v", ok, err)
	}
	second, status := pairAgain("我的手机（新）")
	if status != 200 || second.DeviceID != first.DeviceID {
		t.Fatalf("second pairing = %d %+v, want the same device %s", status, second, first.DeviceID)
	}
	if len(s.Devices()) != 1 {
		t.Fatalf("devices after re-pair = %d, want 1", len(s.Devices()))
	}
	dev, ok := s.devices.get(first.DeviceID)
	if !ok || dev.Name != "我的手机（新）" || !HasScope(dev.Scopes, ScopeWrite) {
		t.Fatalf("updated device = %+v, want the new name and kept write scope", dev)
	}
	if _, ok := s.devices.byToken(first.Token); ok {
		t.Fatal("the old token still works after re-pairing")
	}
	if _, ok := s.devices.byToken(second.Token); !ok {
		t.Fatal("the new token does not work")
	}
}
