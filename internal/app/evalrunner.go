// The scripted golden runner: plays one evaluation case through the real
// agent core (runCore, the same entry the window and headless runs use) with
// a scripted model in front of an isolated profile. It is the runner both
// TestGoldenEval and `yy eval` use, so the test gate and the command line
// measure the same thing.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/approval"
	evalpkg "yy/internal/eval"
	"yy/internal/mcp"
	"yy/internal/workspacelock"
	"yy/internal/yyhome"
)

// evalEnv is one eval case's isolated profile: the environment variables the
// app reads its config, sessions and caches from, pointed at fresh temp
// folders and put back when the case ends.
type evalEnv struct {
	home, appdata  string
	saved          map[string]*string
	restoreProfile func()
}

// startEvalEnv points the profile at fresh temp folders. The caller must
// call restore.
func startEvalEnv() (*evalEnv, error) {
	home, err := os.MkdirTemp("", "yy-eval-home-")
	if err != nil {
		return nil, err
	}
	appdata, err := os.MkdirTemp("", "yy-eval-appdata-")
	if err != nil {
		_ = os.RemoveAll(home)
		return nil, err
	}
	e := &evalEnv{home: home, appdata: appdata, saved: map[string]*string{}}
	e.restoreProfile = yyhome.ForceNormalProfile()
	for _, k := range []string{"USERPROFILE", "HOME", "APPDATA", "XDG_CONFIG_HOME", "LOCALAPPDATA", "XDG_CACHE_HOME", "GOCACHE"} {
		if v, ok := os.LookupEnv(k); ok {
			v := v
			e.saved[k] = &v
		} else {
			e.saved[k] = nil
		}
		val := appdata
		switch k {
		case "USERPROFILE", "HOME":
			val = home
		case "GOCACHE":
			// One build cache for all cases: compiling a verification
			// command's package from scratch in every fresh profile would
			// cost tens of seconds per case.
			val = evalGoCacheDir()
		}
		_ = os.Setenv(k, val)
	}
	return e, nil
}

// evalGoCacheDir is the shared Go build cache directory eval cases use. It is
// a fixed folder under the user's cache directory, not a fresh temp folder per
// run: the verify cases run `go test` in a scratch module, and with an empty
// cache the first of them compiles the standard library from scratch on every
// run (tens of seconds in the golden eval) while each run leaves a temp cache
// behind. The base is read at package init, before startEvalEnv points
// LOCALAPPDATA and XDG_CACHE_HOME at the case's temp profile.
var evalCacheBase = func() string {
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return base
	}
	return os.TempDir()
}()

var evalGoCacheDir = sync.OnceValue(func() string {
	dir := filepath.Join(evalCacheBase, "yy", "eval-gocache")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return filepath.Join(os.TempDir(), "yy-eval-gocache")
	}
	return dir
})

// restore puts the environment back and removes the temp folders.
func (e *evalEnv) restore() {
	if e.restoreProfile != nil {
		e.restoreProfile()
	}
	for k, v := range e.saved {
		if v == nil {
			_ = os.Unsetenv(k)
		} else {
			_ = os.Setenv(k, *v)
		}
	}
	_ = os.RemoveAll(e.appdata)
	_ = os.RemoveAll(e.home)
}

// evalModel is the scripted chat-completions server one case talks to: each
// request consumes the next scripted turn (text or one tool call), and every
// request body is kept so the outcome can report steps, tools and results.
type evalModel struct {
	mu     sync.Mutex
	turns  []evalpkg.Turn
	bodies []map[string]any
	idx    int
	srv    *httptest.Server
}

// startEvalModel starts the scripted model for one case.
func startEvalModel(script []evalpkg.Turn) *evalModel {
	m := &evalModel{turns: script}
	m.srv = httptest.NewServer(http.HandlerFunc(m.serve))
	return m
}

// URL is the OpenAI-compatible base URL of the scripted model.
func (m *evalModel) URL() string { return m.srv.URL + "/v1" }

// Close stops the server.
func (m *evalModel) Close() { m.srv.Close() }

// Bodies returns a copy of the request bodies received so far.
func (m *evalModel) Bodies() []map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]map[string]any(nil), m.bodies...)
}

// serve answers one model call with the next scripted turn, streamed the way
// a Chat Completions provider streams it.
func (m *evalModel) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req map[string]any
	_ = json.Unmarshal(body, &req)
	m.mu.Lock()
	m.bodies = append(m.bodies, req)
	i := m.idx
	m.idx++
	turn := evalpkg.Turn{Text: "done"}
	if i < len(m.turns) {
		turn = m.turns[i]
	}
	m.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	write := func(format string, args ...any) {
		fmt.Fprintf(w, format, args...)
		if fl != nil {
			fl.Flush()
		}
	}
	if turn.Tool != "" {
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":%q,"type":"function","function":{"name":%q,"arguments":%q}}]},"finish_reason":null}]}`+"\n\n",
			fmt.Sprintf("call-%d", i+1), turn.Tool, turn.Args)
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n")
	} else {
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", turn.Text)
		finish := turn.Finish
		if finish == "" {
			finish = "stop"
		}
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":%q}]}`+"\n\n", finish)
	}
	write("data: [DONE]\n\n")
}

// startEvalMCP starts a streamable HTTP MCP server with one echo tool per
// name; each tool answers "echo <name>: <text>" with a two-line description,
// so a listing shows only the first line.
func startEvalMCP(names ...string) (string, func()) {
	srv := sdk.NewServer(&sdk.Implementation{Name: "fake", Version: "1"}, nil)
	for _, name := range names {
		name := name
		srv.AddTool(&sdk.Tool{
			Name:        name,
			Description: "Echo text back through " + name + ".\nA second line the list does not show.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"text": map[string]any{"type": "string"}},
				"required":   []any{"text"},
			},
		}, func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			var in map[string]any
			_ = json.Unmarshal(req.Params.Arguments, &in)
			text, _ := in["text"].(string)
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "echo " + name + ": " + text}}}, nil
		})
	}
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	ts := httptest.NewServer(h)
	return ts.URL, ts.Close
}

// evalRunner runs golden cases through the real agent core with a scripted
// model; TestGoldenEval and `yy eval` both use it.
type evalRunner struct{}

// Run plays one case.
func (evalRunner) Run(_ context.Context, c evalpkg.Case) (evalpkg.Outcome, error) {
	return runEvalCase(c)
}

// runEvalCase plays one case through the real agent core with a scripted
// model: the workspace gets the case's starting files, the script becomes the
// model's answers, approval requests are answered from the case's Ask table,
// and the outcome records the tool calls in order, the tool results, the final
// answer, the step count, the files the case expects back, refusals from the
// audit trail, the approval answers, the first request's tool list, the
// saved transcript, token use and elapsed time.
func runEvalCase(c evalpkg.Case) (evalpkg.Outcome, error) {
	m := startEvalModel(c.Script)
	defer m.Close()
	o, err := runEvalCaseOn(c, m.URL())
	if err != nil {
		return o, err
	}
	fillEvalOutcome(&o, m.Bodies())
	return o, nil
}

// runEvalCaseOn runs one case against an already chosen model endpoint: the
// scripted model, a recorder in front of one, or a replay server.
func runEvalCaseOn(c evalpkg.Case, baseURL string) (evalpkg.Outcome, error) {
	env, err := startEvalEnv()
	if err != nil {
		return evalpkg.Outcome{}, err
	}
	defer env.restore()
	home := env.home
	dir, err := os.MkdirTemp("", "yy-eval-work-")
	if err != nil {
		return evalpkg.Outcome{}, err
	}
	defer os.RemoveAll(dir)
	for name, body := range c.Files {
		if err := writeEvalFile(dir, name, body, 0o644); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	for rel, body := range c.Home {
		if err := writeEvalFile(home, rel, body, 0o644); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	if c.ModelWindow > 0 {
		path, err := yyhome.Path("models.json")
		if err != nil {
			return evalpkg.Outcome{}, err
		}
		if err := writeEvalFile(filepath.Dir(path), filepath.Base(path), fmt.Sprintf(`{"m":{"input":1,"output":1,"context_window":%d}}`, c.ModelWindow), 0o644); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	var mcpURL string
	if c.MCPServer != "" {
		n := c.MCPTools
		if n <= 0 {
			n = 1
		}
		names := make([]string, n)
		for i := range names {
			names[i] = fmt.Sprintf("tool%02d", i+1)
		}
		var closeMCP func()
		mcpURL, closeMCP = startEvalMCP(names...)
		defer closeMCP()
	}
	mode := strings.TrimSpace(c.Approval)
	if mode == "" {
		mode = "auto"
	}
	trusted := true
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: mode,
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
	}
	if c.Sandbox != "" {
		cfg.Sandbox = c.Sandbox
	}
	if mcpURL != "" {
		on := true
		cfg.MCPServers = map[string]mcp.Server{c.MCPServer: {URL: mcpURL}}
		cfg.MCP = mcpConfig{MountTools: &on}
	}
	cfg.enableToolGroups(c.ToolGroups)
	cfg.disableToolGroups(c.ToolGroupsOff)
	if c.Skills {
		on := true
		cfg.Skills = skillsConfig{Provider: &on}
	}
	if c.ToolOutputMaxChars > 0 {
		n := c.ToolOutputMaxChars
		cfg.ToolOutputMaxChars = &n
	}
	a := newApp(cfg)
	if yyhome.LowIntegrity() {
		// A low-integrity launch cannot run the OS sandbox probe and, on
		// Windows, starting the packaged shell stops later temp folder
		// creation in this process: run golden shells with bash and without
		// the OS sandbox (the file sandbox and red lines still apply).
		a.evalNoOSSandbox = true
		a.evalShell = "bash"
	}
	defer func() {
		a.stopScheduler()
		a.releaseSessionLocks()
	}()
	if mode == "unsafe" {
		// Unsafe is a session switch, never read from the config.
		a.approval.Set(int(approval.Unsafe))
	}
	a.projID.Set(1)
	a.convSeq++
	conv := &conversation{
		id:      a.convSeq,
		sid:     newSessionID(a.convSeq),
		proj:    1,
		title:   ui.NewSignal("New chat"),
		began:   time.Now(),
		running: ui.NewSignal(false),
	}
	a.convs.Update(func(cs []*conversation) []*conversation { return append([]*conversation{conv}, cs...) })
	a.cur = conv
	a.active.Set(conv.id)
	switch strings.ToLower(strings.TrimSpace(c.ChatMode)) {
	case "plan":
		a.planMode.Set(true)
	case "grill":
		a.grillMode.Set(true)
	}
	store := a.ensureStore(conv)
	if store == nil {
		return evalpkg.Outcome{}, fmt.Errorf("no transcript store: %v", conv.storeErr)
	}
	approvals := map[string]string{}
	ask := func(_ context.Context, call approval.Call) approval.Reply {
		reply := approval.Reply{Answer: approval.AnswerDeny}
		if strings.EqualFold(strings.TrimSpace(c.Ask[call.Name]), "allow") {
			reply = approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeOnce}
		}
		if reply.Answer == approval.AnswerAllow {
			approvals[call.Name] = "allow"
		} else {
			approvals[call.Name] = "deny"
		}
		return reply
	}
	var reply strings.Builder
	sink := runSink{
		text:      func(s string) { reply.Reset(); reply.WriteString(s) },
		resetText: func() { reply.Reset() },
	}
	runTurn := func(text string) error {
		rc := &runContext{
			conv:      conv.id,
			sessionID: conv.sid,
			root:      dir,
			cwd:       dir,
			project:   dir,
			trusted:   true,
			turn:      store.MetaCopy().Turn + 1,
		}
		wsLock, err := workspacelock.Acquire(dir)
		if err != nil {
			return workspaceLockError(dir, err)
		}
		defer func() { _ = wsLock.Release() }()
		ctx := context.WithValue(context.Background(), runKey{}, rc)
		return a.runCore(ctx, store, conv.id, text, nil, time.Now(), sink, ask)
	}
	applySetup := func(turn int) error {
		for _, op := range c.Setup {
			if op.AfterTurn != turn {
				continue
			}
			if op.Path == "$transcript" {
				if op.Append {
					if err := appendEvalTranscriptItem(store.Path(), op.Content); err != nil {
						return err
					}
					continue
				}
				if err := os.WriteFile(store.Path(), []byte(op.Content), 0o600); err != nil {
					return err
				}
				continue
			}
			if op.Append {
				p := filepath.Join(dir, filepath.FromSlash(op.Path))
				f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					return err
				}
				if _, err := f.WriteString(op.Content); err != nil {
					_ = f.Close()
					return err
				}
				if err := f.Close(); err != nil {
					return err
				}
				continue
			}
			if err := writeEvalFile(dir, op.Path, op.Content, 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	began := time.Now()
	if err := applySetup(0); err != nil {
		return evalpkg.Outcome{}, err
	}
	if err := runTurn(a.firstPrompt(conv, store, c.Prompt)); err != nil {
		return evalpkg.Outcome{}, err
	}
	for i, follow := range c.FollowUps {
		if err := applySetup(i + 1); err != nil {
			return evalpkg.Outcome{}, err
		}
		reply.Reset()
		if err := runTurn(a.firstPrompt(conv, store, follow)); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	files := map[string]string{}
	for name := range c.Expect.Files {
		base, rel := dir, name
		if strings.HasPrefix(name, "$home/") {
			base, rel = home, strings.TrimPrefix(name, "$home/")
		}
		raw, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
		if err == nil {
			files[name] = string(raw)
		}
	}
	transcriptText, _ := os.ReadFile(store.Path())
	transcript := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(transcriptText))
	meta := store.MetaCopy()
	return evalpkg.Outcome{
		Final:      reply.String(),
		Files:      files,
		Refusals:   refusedToolsOf(conv.sid),
		Approvals:  approvals,
		Transcript: transcript,
		Tokens:     int(meta.InputTokens + meta.OutputTokens),
		CostUSD:    meta.CostUSD,
		Outcome:    lastTurnEndOutcome(store.Dir()),
		Elapsed:    time.Since(began),
	}, nil
}
