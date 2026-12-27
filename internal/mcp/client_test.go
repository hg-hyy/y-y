package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// helperServer configures the test binary as a fake stdio MCP server.
func helperServer(extra map[string]string) Server {
	env := map[string]string{"YY_MCP_HELPER": "1"}
	for k, v := range extra {
		env[k] = v
	}
	return Server{Command: os.Args[0], Env: env}
}

func toolNames(tools []Tool) []string {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Name)
	}
	return names
}

func hasTool(tools []Tool, name string) bool {
	for _, t := range tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

func TestStdioListAndCall(t *testing.T) {
	t.Setenv("YY_GREETING", "hola")
	c := NewClient(map[string]Server{
		"fake": helperServer(map[string]string{"GREETING": "${YY_GREETING}"}),
	})
	defer c.Close()
	ctx := context.Background()

	tools, err := c.ListTools(ctx, "fake")
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, want := range []string{"echo", "env", "image", "fail", "slow", "crash"} {
		if !hasTool(tools, want) {
			t.Fatalf("tools = %v, missing %q", toolNames(tools), want)
		}
	}
	for _, tool := range tools {
		if tool.Name != "echo" {
			continue
		}
		if tool.Description != "Echo text back" {
			t.Errorf("echo description = %q", tool.Description)
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok || schema["type"] != "object" {
			t.Errorf("echo schema = %#v, want an object schema", tool.InputSchema)
		}
	}

	cases := []struct {
		name       string
		tool       string
		args       string
		wantText   string
		wantErrRes bool
	}{
		{"text", "echo", `{"text":"hi"}`, "echo: hi", false},
		{"empty args", "echo", ``, "echo: ", false},
		{"env expanded", "env", `{}`, "hola", false},
		{"image", "image", `{}`, "image/png", false},
		{"tool error", "fail", `{}`, "it broke", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := c.Call(ctx, "fake", tc.tool, json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			if !strings.Contains(res.Text, tc.wantText) {
				t.Fatalf("result text = %q, want it to contain %q", res.Text, tc.wantText)
			}
			if res.IsError != tc.wantErrRes {
				t.Fatalf("IsError = %v, want %v", res.IsError, tc.wantErrRes)
			}
		})
	}

	// The image bytes come back in Images with a short placeholder in the
	// text instead of base64 pasted into the model's context.
	res, err := c.Call(ctx, "fake", "image", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Text, "[image image/png, 5 bytes]") || strings.Contains(res.Text, "aGVsbG8=") {
		t.Fatalf("image result = %q, want a placeholder without base64", res.Text)
	}
	if len(res.Images) != 1 || res.Images[0].MediaType != "image/png" || string(res.Images[0].Data) != "hello" {
		t.Fatalf("image result images = %+v, want the raw png bytes", res.Images)
	}
}

func TestStdioUnknownServerAndBadArgs(t *testing.T) {
	c := NewClient(map[string]Server{"fake": helperServer(nil)})
	defer c.Close()
	if _, err := c.ListTools(context.Background(), "nope"); err == nil || !strings.Contains(err.Error(), `unknown MCP server "nope"`) {
		t.Fatalf("unknown server error = %v", err)
	}
	if _, err := c.Call(context.Background(), "fake", "echo", json.RawMessage(`{not json`)); err == nil || !strings.Contains(err.Error(), "invalid arguments") {
		t.Fatalf("bad args error = %v", err)
	}
}

func TestStdioTimeout(t *testing.T) {
	c := NewClient(map[string]Server{"fake": helperServer(nil)})
	c.Timeout = 150 * time.Millisecond
	defer c.Close()
	start := time.Now()
	_, err := c.Call(context.Background(), "fake", "slow", nil)
	if err == nil {
		t.Fatal("the slow call succeeded, want a timeout")
	}
	if !strings.Contains(err.Error(), "mcp server fake: timed out after") {
		t.Fatalf("timeout error = %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("the timeout took %s, want about 150ms", d)
	}
}

func TestStdioServerExit(t *testing.T) {
	t.Run("exits at startup", func(t *testing.T) {
		srv := helperServer(map[string]string{"YY_MCP_HELPER_MODE": "exit"})
		c := NewClient(map[string]Server{"fake": srv})
		defer c.Close()
		_, err := c.ListTools(context.Background(), "fake")
		if err == nil {
			t.Fatal("ListTools succeeded, want an error")
		}
		if !strings.Contains(err.Error(), "mcp server fake:") || !strings.Contains(err.Error(), "stderr:") || !strings.Contains(err.Error(), "fake server: boom") {
			t.Fatalf("exit error = %q, want the server name and stderr tail", err)
		}
	})
	t.Run("exits mid-call", func(t *testing.T) {
		c := NewClient(map[string]Server{"fake": helperServer(nil)})
		defer c.Close()
		_, err := c.Call(context.Background(), "fake", "crash", nil)
		if err == nil {
			t.Fatal("the crashing call succeeded, want an error")
		}
		if !strings.Contains(err.Error(), "stderr:") || !strings.Contains(err.Error(), "crashed mid-call") {
			t.Fatalf("crash error = %q, want stderr tail", err)
		}
	})
}

func TestStdioPersistentAndIdleTimeout(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pids.txt")
	srv := helperServer(map[string]string{"YY_MCP_PIDFILE": pidfile})
	srv.Persistent = true
	srv.IdleTimeoutS = 1
	c := NewClient(map[string]Server{"fake": srv})
	defer c.Close()
	ctx := context.Background()

	for range 2 {
		if _, err := c.Call(ctx, "fake", "echo", json.RawMessage(`{"text":"x"}`)); err != nil {
			t.Fatalf("persistent call: %v", err)
		}
	}
	if got := len(strings.Fields(readFile(t, pidfile))); got != 1 {
		t.Fatalf("the persistent server started %d times, want 1", got)
	}

	// After the idle timeout the process is closed, and the next call starts
	// a fresh one.
	time.Sleep(1400 * time.Millisecond)
	if _, err := c.Call(ctx, "fake", "echo", json.RawMessage(`{"text":"y"}`)); err != nil {
		t.Fatalf("call after idle: %v", err)
	}
	if got := len(strings.Fields(readFile(t, pidfile))); got != 2 {
		t.Fatalf("after the idle timeout the server started %d times, want 2", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestHTTPListAndCall(t *testing.T) {
	srv := newFakeServer()
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "secret" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer ts.Close()
	t.Setenv("YY_TOKEN", "tok")

	c := NewClient(map[string]Server{
		"web": {
			URL:     ts.URL,
			Headers: map[string]string{"X-Test": "secret", "Authorization": "Bearer ${YY_TOKEN}"},
		},
		"bad": {URL: ts.URL, Headers: map[string]string{"X-Test": "wrong"}},
	})
	defer c.Close()
	ctx := context.Background()

	tools, err := c.ListTools(ctx, "web")
	if err != nil {
		t.Fatalf("ListTools over HTTP: %v", err)
	}
	if !hasTool(tools, "echo") {
		t.Fatalf("HTTP tools = %v, want echo", toolNames(tools))
	}
	res, err := c.Call(ctx, "web", "echo", json.RawMessage(`{"text":"hi"}`))
	if err != nil {
		t.Fatalf("Call over HTTP: %v", err)
	}
	if res.Text != "echo: hi" || res.IsError {
		t.Fatalf("HTTP echo result = %+v", res)
	}
	res, err = c.Call(ctx, "web", "image", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Text, "image/png") {
		t.Fatalf("HTTP image result = %q", res.Text)
	}
	res, err = c.Call(ctx, "web", "fail", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || res.Text != "it broke" {
		t.Fatalf("HTTP error result = %+v", res)
	}

	if _, err := c.ListTools(ctx, "bad"); err == nil || !strings.Contains(err.Error(), "mcp server bad:") {
		t.Fatalf("the server without the right header should fail: %v", err)
	}
}

// TestHTTPCallSendsIdempotencyKey checks a call made with an idempotency key
// in its context sends the same key on every attempt: in the request's _meta
// for the tool, and as the Idempotency-Key header over HTTP. A call without a
// key sends neither.
func TestHTTPCallSendsIdempotencyKey(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	srv.AddTool(&mcp.Tool{
		Name:        "meta",
		Description: "Return the idempotency key from _meta",
		InputSchema: objectSchema(nil),
	}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		key, _ := req.Params.Meta["idempotency_key"].(string)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "key=" + key}}}, nil
	})
	var mu sync.Mutex
	var seen []string
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if k := r.Header.Get("Idempotency-Key"); k != "" {
			mu.Lock()
			seen = append(seen, k)
			mu.Unlock()
		}
		h.ServeHTTP(w, r)
	}))
	defer ts.Close()
	c := NewClient(map[string]Server{"web": {URL: ts.URL}})
	defer c.Close()

	key := "yy-0123456789abcdef"
	ctx := WithIdempotencyKey(context.Background(), key)
	for i := 0; i < 2; i++ {
		res, err := c.Call(ctx, "web", "meta", nil)
		if err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
		if res.Text != "key="+key {
			t.Fatalf("call %d _meta key = %q, want %q", i+1, res.Text, key)
		}
	}
	mu.Lock()
	headers := append([]string(nil), seen...)
	mu.Unlock()
	if len(headers) != 2 || headers[0] != key || headers[1] != key {
		t.Fatalf("Idempotency-Key headers = %v, want the same key on both calls", headers)
	}

	res, err := c.Call(context.Background(), "web", "meta", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "key=" {
		t.Fatalf("call without a key sent _meta key %q, want none", res.Text)
	}
	mu.Lock()
	n := len(seen)
	mu.Unlock()
	if n != 2 {
		t.Fatalf("a call without a key sent %d extra header(s)", n-2)
	}
}

func TestExpandEnv(t *testing.T) {
	t.Setenv("YY_A", "alpha")
	t.Setenv("YY_B", "beta")
	cases := []struct {
		in      string
		want    string
		wantErr string
	}{
		{in: "plain", want: "plain"},
		{in: "${YY_A}", want: "alpha"},
		{in: "${YY_A}-${YY_B}", want: "alpha-beta"},
		{in: "x${YY_A}y", want: "xalphay"},
		{in: "${YY_MISSING}", wantErr: "YY_MISSING is not set"},
		{in: "${YY_A", wantErr: "unterminated"},
		{in: "${}", wantErr: "empty"},
	}
	for _, tc := range cases {
		got, err := expandEnv(tc.in)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expandEnv(%q) error = %v, want %q", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("expandEnv(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestExpandServer(t *testing.T) {
	t.Setenv("YY_CMD", "npx")
	t.Setenv("YY_ARG", "-y")
	t.Setenv("YY_VAL", "v1")
	t.Setenv("YY_URL", "https://example.com/mcp")
	t.Setenv("YY_HDR", "secret")
	srv := Server{
		Command: "${YY_CMD}",
		Args:    []string{"${YY_ARG}", "pkg"},
		Env:     map[string]string{"K": "${YY_VAL}"},
	}
	got, err := Expand(srv)
	if err != nil {
		t.Fatal(err)
	}
	if got.Command != "npx" || got.Args[0] != "-y" || got.Env["K"] != "v1" {
		t.Fatalf("expanded = %+v", got)
	}
	httpSrv := Server{URL: "${YY_URL}", Headers: map[string]string{"X-Key": "${YY_HDR}"}}
	got, err = Expand(httpSrv)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://example.com/mcp" || got.Headers["X-Key"] != "secret" {
		t.Fatalf("expanded HTTP = %+v", got)
	}
	// The original server is untouched.
	if srv.Command != "${YY_CMD}" || httpSrv.Headers["X-Key"] != "${YY_HDR}" {
		t.Fatal("Expand modified its input")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		label   string
		name    string
		server  Server
		wantErr string
	}{
		{label: "empty name", name: "", server: Server{Command: "x"}, wantErr: "needs a name"},
		{label: "bad name", name: "bad name", server: Server{Command: "x"}, wantErr: "may use only"},
		{label: "empty", name: "srv", server: Server{}, wantErr: "needs a command"},
		{label: "both", name: "srv", server: Server{Command: "x", URL: "http://x"}, wantErr: "both a command and a url"},
		{label: "bad url", name: "srv", server: Server{URL: "ftp://x"}, wantErr: "http or https"},
		{label: "url no host", name: "srv", server: Server{URL: "http://"}, wantErr: "http or https"},
		{label: "headers on stdio", name: "srv", server: Server{Command: "x", Headers: map[string]string{"A": "b"}}, wantErr: "HTTP servers only"},
		{label: "args on http", name: "srv", server: Server{URL: "http://x", Args: []string{"a"}}, wantErr: "stdio servers only"},
		{label: "negative timeout", name: "srv", server: Server{Command: "x", TimeoutS: -1}, wantErr: "timeout_s"},
		{label: "ok stdio", name: "srv", server: Server{Command: "x", Args: []string{"a"}, Env: map[string]string{"K": "V"}, Persistent: true}},
		{label: "ok http", name: "srv", server: Server{URL: "http://127.0.0.1:8080/mcp", Headers: map[string]string{"A": "b"}}},
	}
	for _, tc := range cases {
		err := Validate(tc.name, tc.server)
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("%s: Validate = %v, want nil", tc.label, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: Validate = %v, want %q", tc.label, err, tc.wantErr)
		}
	}
}
