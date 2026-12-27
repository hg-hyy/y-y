package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// DefaultTimeout bounds one connect, list or call unless the server sets
	// timeout_s.
	DefaultTimeout = 30 * time.Second
	// DefaultIdleTimeout closes a persistent stdio server after this much
	// idle time unless the server sets idle_timeout_s.
	DefaultIdleTimeout = 300 * time.Second
	// maxStderr is how much of a stdio server's stderr is kept for error
	// messages.
	maxStderr = 4096
	// stderrTail is how much of it an error message shows.
	stderrTail = 2000
)

// Tool is one tool an MCP server offers.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"inputSchema,omitempty"`
}

// ToolName is the function-tool name a mounted MCP tool gets:
// mcp__<server>__<tool>.
func ToolName(server, tool string) string { return "mcp__" + server + "__" + tool }

// ParseToolName splits a mounted tool's name back into its server and tool.
func ParseToolName(name string) (server, tool string, ok bool) {
	rest, found := strings.CutPrefix(name, "mcp__")
	if !found {
		return "", "", false
	}
	server, tool, found = strings.Cut(rest, "__")
	if !found || server == "" || tool == "" {
		return "", "", false
	}
	return server, tool, true
}

// Image is a picture a tool returned in its result, kept as its raw bytes so
// yy can show it to the model instead of pasting base64 into the text.
type Image struct {
	MediaType string
	Data      []byte
}

// Result is what a tool call answered, rendered as text for the model or the
// terminal, plus the pictures the answer carried. IsError is the server saying
// the call failed, not the transport.
type Result struct {
	Text    string
	Images  []Image
	IsError bool
}

// Client talks to the configured servers. It is safe for concurrent use.
type Client struct {
	servers map[string]Server
	// Timeout overrides DefaultTimeout for every server; zero keeps the
	// default (a server's timeout_s still wins).
	Timeout time.Duration

	mu         sync.Mutex
	persistent map[string]*persistentConn
}

// NewClient makes a client for the given servers, keyed by name.
func NewClient(servers map[string]Server) *Client {
	return &Client{servers: servers}
}

// ServerNames lists the configured server names in sorted order.
func (c *Client) ServerNames() []string {
	names := make([]string, 0, len(c.servers))
	for name := range c.servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (c *Client) server(name string) (Server, error) {
	srv, ok := c.servers[name]
	if !ok {
		return Server{}, fmt.Errorf("unknown MCP server %q", name)
	}
	return srv, nil
}

func (c *Client) timeoutFor(srv Server) time.Duration {
	if srv.TimeoutS > 0 {
		return time.Duration(srv.TimeoutS) * time.Second
	}
	if c.Timeout > 0 {
		return c.Timeout
	}
	return DefaultTimeout
}

func idleTimeoutFor(srv Server) time.Duration {
	if srv.IdleTimeoutS > 0 {
		return time.Duration(srv.IdleTimeoutS) * time.Second
	}
	return DefaultIdleTimeout
}

// ListTools asks one server for its tools.
func (c *Client) ListTools(ctx context.Context, name string) ([]Tool, error) {
	srv, err := c.server(name)
	if err != nil {
		return nil, err
	}
	srv, err = Expand(srv)
	if err != nil {
		return nil, fmt.Errorf("mcp server %s: %w", name, err)
	}
	if err := Validate(name, srv); err != nil {
		return nil, err
	}
	var out []Tool
	err = c.withSession(ctx, name, srv, func(callCtx context.Context, sess *mcp.ClientSession) error {
		res, err := sess.ListTools(callCtx, nil)
		if err != nil {
			return err
		}
		for _, t := range res.Tools {
			if t == nil {
				continue
			}
			out = append(out, Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Call invokes one tool on one server. args is the JSON object the tool
// takes; empty means {}.
func (c *Client) Call(ctx context.Context, name, toolName string, args json.RawMessage) (Result, error) {
	srv, err := c.server(name)
	if err != nil {
		return Result{}, err
	}
	srv, err = Expand(srv)
	if err != nil {
		return Result{}, fmt.Errorf("mcp server %s: %w", name, err)
	}
	if err := Validate(name, srv); err != nil {
		return Result{}, err
	}
	var arguments any = map[string]any{}
	if len(bytes.TrimSpace(args)) > 0 {
		if err := json.Unmarshal(args, &arguments); err != nil {
			return Result{}, fmt.Errorf("invalid arguments for %s/%s: %v", name, toolName, err)
		}
	}
	var res *mcp.CallToolResult
	key := IdempotencyKeyFrom(ctx)
	params := &mcp.CallToolParams{Name: toolName, Arguments: arguments}
	if key != "" {
		// Servers that support idempotent calls read the key from _meta; the
		// HTTP transport also sends it as the Idempotency-Key header.
		params.Meta = mcp.Meta{"idempotency_key": key}
	}
	// The handshake is not the tool call, so it goes out without the key.
	err = c.withSession(withoutIdempotencyKey(ctx), name, srv, func(callCtx context.Context, sess *mcp.ClientSession) error {
		if key != "" {
			callCtx = WithIdempotencyKey(callCtx, key)
		}
		r, err := sess.CallTool(callCtx, params)
		if err != nil {
			return err
		}
		res = r
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return Render(res), nil
}

// Close ends every persistent stdio server.
func (c *Client) Close() error {
	c.mu.Lock()
	conns := c.persistent
	c.persistent = nil
	c.mu.Unlock()
	for name, pc := range conns {
		c.closePersistent(name, pc)
	}
	return nil
}

// withSession runs fn against a session to srv, bounded by the server's
// timeout, and turns any failure into a message that names the server, says
// when it timed out, and carries the tail of its stderr.
func (c *Client) withSession(ctx context.Context, name string, srv Server, fn func(context.Context, *mcp.ClientSession) error) error {
	timeout := c.timeoutFor(srv)
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if srv.Persistent && !srv.isHTTP() {
		return c.withPersistent(cctx, name, srv, fn)
	}
	sess, tail, err := c.connect(cctx, name, srv, false)
	if err != nil {
		return c.wrapErr(name, srv, cctx, err, tail)
	}
	err = fn(cctx, sess)
	// Close before reporting: ending the process waits for its stderr, so
	// the tail in the error message is complete.
	_ = sess.Close()
	if err != nil {
		return c.wrapErr(name, srv, cctx, err, tail)
	}
	return nil
}

func (c *Client) wrapErr(name string, srv Server, ctx context.Context, err error, tail *tailBuffer) error {
	if err == nil {
		return nil
	}
	var msg string
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		msg = fmt.Sprintf("mcp server %s: timed out after %s", name, c.timeoutFor(srv))
	} else {
		msg = fmt.Sprintf("mcp server %s: %v", name, err)
	}
	if tail != nil {
		if s := tail.String(); s != "" {
			msg += "\nstderr: " + s
		}
	}
	return errors.New(msg)
}

// connect starts the server (a process for stdio, a session for HTTP) and
// performs the MCP handshake. keep is for persistent stdio servers: their
// process is not tied to the per-call context.
func (c *Client) connect(ctx context.Context, name string, srv Server, keep bool) (*mcp.ClientSession, *tailBuffer, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "yy", Version: "1"}, nil)
	if srv.isHTTP() {
		hc := &http.Client{Transport: &headerTransport{base: http.DefaultTransport, headers: srv.Headers}}
		tr := &mcp.StreamableClientTransport{
			Endpoint:             srv.URL,
			HTTPClient:           hc,
			DisableStandaloneSSE: true,
		}
		sess, err := client.Connect(ctx, tr, nil)
		if err != nil {
			return nil, nil, err
		}
		return sess, nil, nil
	}
	var cmd *exec.Cmd
	if keep {
		cmd = exec.Command(srv.Command, srv.Args...)
	} else {
		cmd = exec.CommandContext(ctx, srv.Command, srv.Args...)
	}
	cmd.Env = mergeEnv(srv.Env)
	tail := &tailBuffer{max: maxStderr}
	cmd.Stderr = tail
	tr := &commandTransport{cmd: cmd, terminate: 2 * time.Second}
	sess, err := client.Connect(ctx, tr, nil)
	if err != nil {
		// A failed handshake closes the session, which ends the process and
		// waits for its stderr, so the tail is complete when we return.
		return nil, tail, err
	}
	return sess, tail, nil
}

// persistentConn is a stdio server kept running between calls.
type persistentConn struct {
	srv   Server
	sess  *mcp.ClientSession
	tail  *tailBuffer
	timer *time.Timer
	mu    sync.Mutex
}

func (c *Client) withPersistent(ctx context.Context, name string, srv Server, fn func(context.Context, *mcp.ClientSession) error) error {
	c.mu.Lock()
	if c.persistent == nil {
		c.persistent = map[string]*persistentConn{}
	}
	pc := c.persistent[name]
	if pc == nil {
		pc = &persistentConn{srv: srv}
		c.persistent[name] = pc
	}
	c.mu.Unlock()

	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.timer != nil {
		pc.timer.Stop()
		pc.timer = nil
	}
	defer func() {
		if pc.sess != nil {
			pc.timer = time.AfterFunc(idleTimeoutFor(srv), func() { c.closePersistent(name, pc) })
		}
	}()

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if pc.sess == nil {
			sess, tail, err := c.connect(ctx, name, srv, true)
			if err != nil {
				return c.wrapErr(name, srv, ctx, err, tail)
			}
			pc.sess, pc.tail = sess, tail
		}
		err := fn(ctx, pc.sess)
		if err == nil {
			return nil
		}
		lastErr = err
		tail := pc.tail
		// A cached session can have died between calls: close it and try
		// once more with a fresh process. A timeout or cancellation is not
		// retried.
		_ = pc.sess.Close()
		pc.sess = nil
		if ctx.Err() != nil || attempt == 1 {
			return c.wrapErr(name, srv, ctx, lastErr, tail)
		}
	}
	return c.wrapErr(name, srv, ctx, lastErr, nil)
}

func (c *Client) closePersistent(name string, pc *persistentConn) {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.timer != nil {
		pc.timer.Stop()
		pc.timer = nil
	}
	if pc.sess != nil {
		_ = pc.sess.Close()
		pc.sess = nil
	}
}

// headerTransport adds configured headers to every request of an HTTP MCP
// server.
type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h *headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := h.base
	if base == nil {
		base = http.DefaultTransport
	}
	key := IdempotencyKeyFrom(r.Context())
	if len(h.headers) == 0 && key == "" {
		return base.RoundTrip(r)
	}
	r2 := r.Clone(r.Context())
	for k, v := range h.headers {
		r2.Header.Set(k, v)
	}
	if key != "" {
		// The streamable transport builds each POST with the call's context,
		// so the key the resilience middleware attached reaches this request.
		r2.Header.Set("Idempotency-Key", key)
	}
	return base.RoundTrip(r2)
}

// tailBuffer keeps the last max bytes written to it, so a server that dies
// can say why without its output growing without bound.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.TrimSpace(string(t.buf))
	if r := []rune(s); len(r) > stderrTail {
		s = string(r[len(r)-stderrTail:])
	}
	return s
}

// Render turns a tool result into text and the pictures it carries. Text is
// kept as it is; an image's bytes go into Images with a short placeholder in
// the text, so the model can be shown the picture; audio, links and embedded
// resources are named with their type and size.
func Render(res *mcp.CallToolResult) Result {
	if res == nil {
		return Result{}
	}
	var parts []string
	var images []Image
	for _, ct := range res.Content {
		switch c := ct.(type) {
		case *mcp.TextContent:
			if c != nil {
				parts = append(parts, c.Text)
			}
		case *mcp.ImageContent:
			if c != nil {
				mime := mimeOr(c.MIMEType, "image/png")
				parts = append(parts, fmt.Sprintf("[image %s, %d bytes]", mime, len(c.Data)))
				if len(c.Data) > 0 {
					images = append(images, Image{MediaType: mime, Data: append([]byte(nil), c.Data...)})
				}
			}
		case *mcp.AudioContent:
			if c != nil {
				parts = append(parts, fmt.Sprintf("[audio %s, %d bytes] %s", mimeOr(c.MIMEType, "audio/mpeg"), len(c.Data), clipBase64(c.Data)))
			}
		case *mcp.ResourceLink:
			if c != nil {
				label := "[resource " + c.URI
				if c.Name != "" {
					label += " (" + c.Name + ")"
				}
				parts = append(parts, label+"]")
			}
		case *mcp.EmbeddedResource:
			if c != nil && c.Resource != nil {
				if c.Resource.Text != "" {
					parts = append(parts, c.Resource.Text)
				} else {
					parts = append(parts, fmt.Sprintf("[binary %s, %d bytes]", mimeOr(c.Resource.MIMEType, "application/octet-stream"), len(c.Resource.Blob)))
				}
			}
		default:
			if b, err := json.Marshal(ct); err == nil && len(b) > 0 && string(b) != "null" {
				parts = append(parts, string(b))
			}
		}
	}
	if len(parts) == 0 && res.StructuredContent != nil {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			parts = append(parts, string(b))
		}
	}
	return Result{Text: strings.TrimRight(strings.Join(parts, "\n"), "\n"), Images: images, IsError: res.IsError}
}

func mimeOr(mime, fallback string) string {
	if strings.TrimSpace(mime) == "" {
		return fallback
	}
	return mime
}

// clipBase64 shows the start of an audio payload without filling the model's
// context or the terminal with it.
func clipBase64(data []byte) string {
	const limit = 120
	s := base64.StdEncoding.EncodeToString(data)
	if len(s) > limit {
		return s[:limit] + "…"
	}
	return s
}
