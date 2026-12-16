package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/agentmode"
	"github.com/microsoft/agent-framework-go/agent/harness/filememory"
	"github.com/microsoft/agent-framework-go/agent/harness/todo"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	agentskills "github.com/microsoft/agent-framework-go/agent/skills"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/provider/otelprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/models"
	"yy/internal/prompt"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// model is the agent yy talks to: one agent, and a session per chat, so that
// opening another chat keeps the agent's memory of this one.
type model struct {
	mu       sync.Mutex
	cfg      config
	agent    *agent.Agent
	sessions map[int]*agent.Session
	// mcp is the client of the MCP servers whose tools are mounted, and
	// skills the native skills provider; both go with the agent they were
	// made for.
	mcp    *mcp.Client
	skills *agentskills.ContextProvider
	// memory is the optional file memory provider, closed with the agent.
	memory *filememory.Provider
	// compactor is the fallback summary, built with the agent's client.
	compactor *compact.Compactor
	// window is the model's context window from the price table; 0 when the
	// model is unknown.
	window int
}

// prepare returns the agent, making it on first use and after the settings
// change.
func (m *model) prepare(a *app) *agent.Agent {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.agent != nil {
		return m.agent
	}
	client := openai.NewClient(
		option.WithAPIKey(m.cfg.APIKey),
		option.WithBaseURL(m.cfg.BaseURL),
	)
	// yy's own tools, and when the config asks for them the MCP servers'
	// tools and the native skills provider.
	list := a.tools()
	var mcpClient *mcp.Client
	if m.cfg.MCP.mountTools() && len(m.cfg.MCPServers) > 0 {
		mcpClient = mcp.NewClient(m.cfg.MCPServers)
		list = append(list, a.mcpTools(mcpClient)...)
	}
	var providers []agent.ContextProvider
	var skillsProv *agentskills.ContextProvider
	if m.cfg.Skills.provider() {
		skillsProv = newSkillsProvider(a)
		providers = append(providers, skillsProv)
	}
	// The optional framework extensions: all off unless the config turns them
	// on, so a default build keeps exactly the P3 prompt and tool set.
	if m.cfg.Extensions.todo() {
		providers = append(providers, todo.New(nil))
	}
	if m.cfg.Extensions.plan() {
		providers = append(providers, agentmode.New(agentmode.Config{}))
	}
	var memory *filememory.Provider
	if m.cfg.Extensions.fileMemory() {
		if dir, err := memoryDir(); err == nil {
			if p, err := filememory.New(dir, filememory.Config{}); err == nil {
				memory = p
				providers = append(providers, p)
			}
		}
	}
	// A tool the person chose to remember in the approval dialog runs without
	// asking again for the rest of the session; the guard still refuses red
	// lines before it runs.
	extraRules := []toolapproval.AutoApprovalRule{approval.ToolAllowedRule(a.toolRemembered)}
	if m.cfg.Extensions.llmClassifier() {
		extraRules = append(extraRules, approval.ClassifierRule(a.mode, classifier(client, m.cfg.Model)))
	}
	middlewares := []agent.Middleware{
		// The guard runs before a tool: a red line is refused there
		// even if it somehow got past the approval flow.
		approval.Guard(approval.GuardConfig{OnInvoke: a.toolInvoked}),
		// The approval middleware asks the mode whether a call may run
		// on its own, and surfaces the rest to the Bridge.
		approval.ToolApproval(a.mode, extraRules...),
	}
	if m.cfg.Extensions.otel() {
		middlewares = append(middlewares, otelprovider.NewMiddleware(otelprovider.MiddlewareConfig{SourceName: "yy"}))
	}
	m.agent = openaiprovider.NewChatCompletionsAgent(client, openaiprovider.AgentConfig{
		Model: m.cfg.Model,
		Config: agent.Config{
			Name:        "yy",
			Description: "a desktop research assistant",
			// The chat's transcript is the agent's memory: the provider below
			// hands each call its history and stores what was said, so the
			// transcript file the model may edit is what gets sent next.
			HistoryProvider:                         a.history,
			RequirePerServiceCallHistoryPersistence: true,
			// A message sent while a run is in flight is queued on the
			// session and picked up by the next model call.
			EnableMessageInjection: true,
			Tools:                  list,
			ContextProviders:       providers,
			Middlewares:            middlewares,
		},
	})
	window := m.cfg.Compaction.Window
	modelWin := modelWindow(m.cfg.Model)
	if window <= 0 {
		window = modelWin
		if window <= 0 {
			window = compact.DefaultWindowTokens
		}
	}
	m.compactor = compact.New(compact.Config{
		WindowTokens:     window,
		ReserveTokens:    m.cfg.Compaction.ReserveTokens,
		KeepRecentTokens: m.cfg.Compaction.KeepRecentTokens,
	}, summarizer(client, m.cfg.Model))
	m.window = modelWin
	m.mcp = mcpClient
	m.skills = skillsProv
	m.memory = memory
	return m.agent
}

// modelWindow is the model's context window from the price table, or 0 when
// the model is not listed.
func modelWindow(name string) int {
	return models.Load().ContextWindow(name)
}

// getWindow returns the model's context window.
func (m *model) getWindow() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.window
}

// memoryDir is where the file memory extension keeps its files:
// <user config dir>/yy/memory.
func memoryDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "yy", "memory"), nil
}

// getCompactor returns the fallback summary built with the agent.
func (m *model) getCompactor() *compact.Compactor {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.compactor
}

// closeResources ends what the last agent was built with: its MCP servers,
// its skills provider and its file memory provider.
func (m *model) closeResources() {
	if m.mcp != nil {
		_ = m.mcp.Close()
		m.mcp = nil
	}
	if m.skills != nil {
		_ = m.skills.Close()
		m.skills = nil
	}
	if m.memory != nil {
		_ = m.memory.Close()
		m.memory = nil
	}
	m.compactor = nil
}

// session returns the chat's session, making it on first use.
func (m *model) session(ctx context.Context, ag *agent.Agent, conv int) (*agent.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sess, ok := m.sessions[conv]; ok {
		return sess, nil
	}
	sess, err := ag.CreateSession(ctx)
	if err != nil {
		return nil, err
	}
	if m.sessions == nil {
		m.sessions = make(map[int]*agent.Session)
	}
	m.sessions[conv] = sess
	return sess, nil
}

// getSession returns the chat's session when one has been made.
func (m *model) getSession(conv int) *agent.Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[conv]
}

// rebuild forgets the agent so the next run builds it again, keeping the
// chats' sessions: a mode switch changes what the agent may do without losing
// what it remembers.
func (m *model) rebuild() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.agent = nil
	m.closeResources()
}

// forgetSessions forgets every chat's session, as a new agent wants.
func (m *model) forgetSessions() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = nil
}

// reset forgets the agent and the conversations: the next run starts anew.
func (m *model) reset(cfg config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg
	m.window = modelWindow(cfg.Model)
	m.agent = nil
	m.sessions = nil
	m.closeResources()
}

// forgetSession drops the agent's memory of one chat, so a resent message
// starts a fresh answer without the old exchange still in its context. It
// returns the dropped session, for the transcript provider to unbind.
func (m *model) forgetSession(conv int) *agent.Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess := m.sessions[conv]
	delete(m.sessions, conv)
	return sess
}

// instructions is what the agent is told to be: the runtime description, the
// four-tool description when only the basic tools are mounted, or the short
// unsafe prompt when unsafe mode is on. The transcript path is the chat's own,
// so the instructions are passed with each run.
func (a *app) instructions(transcriptPath string) string {
	if a.approval != nil && a.mode() == approval.Unsafe {
		return prompt.UnsafeInstructions(transcriptPath)
	}
	if a.toolsMinimal() {
		return prompt.BasicInstructions(transcriptPath)
	}
	return prompt.DefaultInstructions(a.cfg.Tools.web(), transcriptPath)
}

// toolsMinimal reports whether only the four basic tools are mounted: unsafe
// mode always mounts them, and /tools on does for the session.
func (a *app) toolsMinimal() bool {
	if a.approval != nil && a.mode() == approval.Unsafe {
		return true
	}
	return a.toolsOnly != nil && a.toolsOnly.Peek()
}

// tools are the functions the model may call. Tools that write, execute or
// reach the network are marked approval-required: the approval middleware
// decides from the mode whether they run on their own or ask the user first.
// The tools themselves do no policy checks; the guard and the approval flow
// stand in front of them.
func (a *app) tools() []tool.Tool {
	list := []tool.Tool{
		functool.MustNew(functool.Config{
			Name:        "read_file",
			Description: "Read a text file in the workspace folder, up to 8000 characters; use offset or tail for more.",
		}, func(ctx context.Context, in tools.ReadInput) (string, error) {
			return toolText(a.workspace(ctx).Read(in.Path, in.Offset, in.Tail))
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "write_file",
			Description: "Create or overwrite a text file in the workspace folder with the full content given.",
		}, func(ctx context.Context, in tools.WriteInput) (string, error) {
			return toolText(a.workspace(ctx).Write(in.Path, in.Content))
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "edit_file",
			Description: "Replace exact old_text with new_text in an existing file in the workspace folder; the old content is backed up first.",
		}, func(ctx context.Context, in tools.EditInput) (string, error) {
			return toolText(a.workspace(ctx).Edit(in.Path, in.OldText, in.NewText, in.ReplaceAll))
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "bash",
			Description: "Run a shell command in the workspace folder and return its output and exit code.",
		}, func(ctx context.Context, in tools.BashInput) (string, error) {
			return a.runBash(ctx, in)
		})),
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression with +, -, *, /, % and parentheses, and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			v, err := eval(expression)
			if err != nil {
				return toolText("", err)
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
	}
	if a.cfg.Tools.web() && !a.toolsMinimal() {
		list = append(list, tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "fetch_url",
			Description: "Read the text of a web page or a text file at an http or https address.",
			ArgName:     "url",
		}, func(ctx context.Context, url string) (string, error) {
			return toolText(fetchText(ctx, url))
		})))
	}
	if a.toolsMinimal() {
		// Basic tools only: read_file, write_file, edit_file and bash.
		return list[:4]
	}
	return list
}

// toolText turns a tool's error into an ordinary result: the framework would
// otherwise hand the model "Error: Function failed." and hide the reason the
// tool wrote for it.
func toolText(out string, err error) (string, error) {
	if err != nil {
		return "Error: " + err.Error(), nil
	}
	return out, nil
}

// workspace is the folder the turn's file and shell tools work in: the chat's
// project folder, or the home folder for a chat without one. The sandbox
// comes from the config, and unsafe mode lifts it.
func (a *app) workspace(ctx context.Context) tools.Workspace {
	root := homeDir()
	ws := tools.Workspace{}
	if rc := runFrom(ctx); rc != nil {
		ws.Session = rc.sessionID
		ws.Turn = rc.turn
		if rc.root != "" {
			root = rc.root
		}
	} else if t := turnFrom(ctx); t != nil {
		if c := a.conversationOf(t); c != nil {
			ws.Session = c.sid
			if p := a.projectByID(c.proj); p != nil && p.path != "" {
				root = p.path
			}
		}
		if t.store != nil {
			ws.Turn = t.store.MetaCopy().Turn + 1
		}
	}
	if root == "" {
		if wd, err := os.Getwd(); err == nil {
			root = wd
		}
	}
	mode := a.cfg.sandboxMode()
	if a.mode() == approval.Unsafe {
		mode = sandbox.Off
	}
	ws.Root = root
	ws.Sandbox = mode
	ws.History = tools.NewHistory(tools.DefaultHistoryDir())
	return ws
}

// runBash runs one shell command in the workspace folder. The person's hooks
// run around it: a failing pre_bash hook refuses the command and its reason
// becomes the tool result; post_bash is best effort and never fails the turn.
func (a *app) runBash(ctx context.Context, in tools.BashInput) (string, error) {
	ws := a.workspace(ctx)
	sh, err := tools.FindShell("")
	if err != nil {
		return toolText("", err)
	}
	runner := hooks.Runner{Config: a.cfg.Hooks, Shell: sh}
	if reason, blocked := runner.PreBash(ctx, ws.Root, in.Command); blocked {
		return toolText("the command was refused by the pre_bash hook: "+reason, nil)
	}
	timeout := tools.DefaultTimeout
	if in.TimeoutS > 0 {
		timeout = time.Duration(in.TimeoutS) * time.Second
	}
	maxChars := a.cfg.outputMaxChars()
	res, err := sh.Exec(ctx, tools.ShellRun{
		Command:  in.Command,
		Dir:      ws.Root,
		Timeout:  timeout,
		MaxChars: maxChars,
	})
	if err != nil {
		return toolText("", err)
	}
	runner.Fire(ctx, hooks.EventPostBash, ws.Root,
		"YY_BASH_COMMAND="+in.Command,
		"YY_BASH_EXIT="+strconv.Itoa(res.Code))
	return tools.FormatShellResult(res, timeout, maxChars), nil
}

// compactHistory runs the fallback summary over the chat's transcript. With
// force false it only runs when the estimated context is over the window
// minus the reserve; a successful summary replaces the transcript and is
// written to transcript.json.
func (a *app) compactHistory(ctx context.Context, store *transcript.Store, force bool) (compact.Result, error) {
	comp := a.model.getCompactor()
	if comp == nil {
		return compact.Result{}, nil
	}
	items := store.ItemsCopy()
	out, res, err := comp.Compact(ctx, items, force)
	if err != nil {
		return res, err
	}
	if res.Compacted {
		store.Compact(out)
	}
	return res, nil
}

// runContext carries what a run's tools need through the context: the chat's
// session id and workspace folder, the turn number, and the hook that reports
// a tool call about to run. The window and headless runs share it.
type runContext struct {
	sessionID string
	root      string
	cwd       string
	trusted   bool
	turn      int
	onStep    func(callID, lead, strong, tail string)
}

type runKey struct{}

// runFrom returns the run context a run belongs to.
func runFrom(ctx context.Context) *runContext {
	rc, _ := ctx.Value(runKey{}).(*runContext)
	return rc
}

// turnKey carries the turn through the context, so a function middleware
// running on the agent's goroutine adds its step to the right turn.
type turnKey struct{}

// turnFrom returns the turn the run belongs to.
func turnFrom(ctx context.Context) *turn {
	t, _ := ctx.Value(turnKey{}).(*turn)
	return t
}

// toolInvoked adds the step of a call that is about to run. A call the mode
// approved on its own never showed up as a function call update, so the guard
// reports it here.
func (a *app) toolInvoked(ctx context.Context, call approval.Call) {
	lead, strong, tail := describeCall(call.Name, call.Arguments)
	if rc := runFrom(ctx); rc != nil {
		if rc.onStep != nil {
			rc.onStep(call.CallID, lead, strong, tail)
		}
		return
	}
	t := turnFrom(ctx)
	if t == nil {
		return
	}
	callID := call.CallID
	a.post(func() { a.addStep(t, callID, lead, strong, tail) })
}

// runSink receives what a run streams: its text (cumulative), a reset of the
// text, and the steps of its tool calls.
type runSink struct {
	text      func(string)
	resetText func()
	step      func(callID, lead, strong, tail string)
	endStep   func(callID string)
}

// ask runs the agent for the turn, streaming its text and its tool calls back
// to the window, and answers any tool-approval request through the dialog.
// It runs in a goroutine.
func (a *app) ask(ctx context.Context, t *turn, prompt string) error {
	if t.store == nil {
		return fmt.Errorf("this chat has no transcript folder to keep its memory in")
	}
	sessionID := ""
	root := homeDir()
	trusted := true
	if c := a.conversationOf(t); c != nil {
		sessionID = c.sid
		if p := a.projectByID(c.proj); p != nil && p.path != "" {
			root = p.path
			trusted = p.trusted
		}
	}
	rc := &runContext{
		sessionID: sessionID,
		root:      root,
		cwd:       root,
		trusted:   trusted,
		turn:      t.store.MetaCopy().Turn + 1,
		onStep: func(callID, lead, strong, tail string) {
			a.post(func() { a.addStep(t, callID, lead, strong, tail) })
		},
	}
	ctx = context.WithValue(ctx, runKey{}, rc)
	sink := runSink{
		text: func(text string) {
			a.post(func() {
				t.text.Set(text)
				a.pinToEnd()
			})
		},
		resetText: func() { a.post(func() { t.text.Set("") }) },
		step: func(callID, lead, strong, tail string) {
			a.post(func() { a.addStep(t, callID, lead, strong, tail) })
		},
		endStep: func(callID string) {
			a.post(func() { a.endStep(t, callID) })
		},
	}
	return a.runCore(ctx, t.store, t.conv, prompt, t.began, sink, a.askApproval)
}

// runCore runs one prompt through the agent on a chat's transcript: it binds
// the history, runs the hooks, compacts when enabled, streams through sink,
// answers approval requests with ask, and ends the turn. The window and the
// headless entry both go through it.
func (a *app) runCore(ctx context.Context, store *transcript.Store, conv int, prompt string, began time.Time, sink runSink, ask func(context.Context, approval.Call) approval.Answer) error {
	if store == nil {
		return fmt.Errorf("this chat has no transcript folder to keep its memory in")
	}
	ag := a.model.prepare(a)
	sess, err := a.model.session(ctx, ag, conv)
	if err != nil {
		return err
	}
	a.history.Bind(sess, store)
	runner := hooks.Runner{Config: a.cfg.Hooks}
	root := a.workspace(ctx).Root
	if store.Empty() {
		runner.Fire(ctx, hooks.EventSessionStart, root, "YY_SESSION="+store.Dir())
	}
	// The fallback summary runs before the model call when the history has
	// outgrown the model's window; it is off unless the config enables it.
	if a.cfg.Compaction.enabled() {
		_, _ = a.compactHistory(ctx, store, false)
	}
	opts := []agent.Option{
		agent.WithSession(sess),
		agent.Stream(true),
		agent.WithInstructions(a.instructions(store.Path())),
	}
	bridge := &approval.Bridge{Mode: a.mode, Ask: ask}
	var full strings.Builder
	onUpdate := func(update *agent.ResponseUpdate) {
		for _, ct := range update.Contents {
			switch c := ct.(type) {
			case *message.TextContent:
				if c.Text == "" {
					continue
				}
				full.WriteString(c.Text)
				if sink.text != nil {
					sink.text(full.String())
				}
			case *message.FunctionCallContent:
				lead, strong, tail := describeCall(c.Name, c.Arguments)
				if sink.step != nil {
					sink.step(c.CallID, lead, strong, tail)
				}
			case *message.FunctionResultContent:
				if sink.endStep != nil {
					sink.endStep(c.CallID)
				}
			}
		}
	}
	err = bridge.Run(ctx, ag, opts, []*message.Message{message.NewText(prompt)}, onUpdate)
	if err != nil && store.PendingEdit() && ctx.Err() == nil {
		// The model edited its transcript and the API refused it: put the
		// last accepted transcript back, say so, and try the same messages
		// once more.
		reason, detail := rejectionReason(err)
		if store.Revert(reason, detail) {
			retry := store.RetryMessages()
			full.Reset()
			if sink.resetText != nil {
				sink.resetText()
			}
			err = bridge.Run(ctx, ag, opts, retry, onUpdate)
		}
	}
	if err != nil {
		store.DiscardTurn()
		return err
	}
	store.EndTurn(time.Since(began))
	turnNo := store.MetaCopy().Turn
	_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo})
	runner.Fire(ctx, hooks.EventPostTurn, root, "YY_TURN="+strconv.Itoa(turnNo))
	return nil
}

// rejectionReason says why the API refused a call, in the words the revert
// note uses: the HTTP status and body when the service answered with one.
func rejectionReason(err error) (reason, detail string) {
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		return fmt.Sprintf("HTTP %d", apiErr.StatusCode), apiErr.RawJSON()
	}
	return "stream validation", err.Error()
}

// describeCall says a tool call the way a step reads: "Read example.com", with
// the argument in bold.
func describeCall(name, args string) (lead, strong, tail string) {
	if server, toolName, ok := mcp.ParseToolName(name); ok {
		return "Called ", server + " " + toolName, ""
	}
	var in struct {
		URL          string `json:"url"`
		Expression   string `json:"expression"`
		Command      string `json:"command"`
		Path         string `json:"path"`
		SkillName    string `json:"skillName"`
		ResourceName string `json:"resourceName"`
		ScriptName   string `json:"scriptName"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	switch name {
	case "bash":
		if cmd := oneLineText(in.Command, 90); cmd != "" {
			return "Ran ", cmd, ""
		}
		return "Ran", " a command", ""
	case "read_file":
		if in.Path == "" {
			return "Read", " a file", ""
		}
		return "Read ", in.Path, ""
	case "write_file":
		if in.Path == "" {
			return "Wrote", " a file", ""
		}
		return "Wrote ", in.Path, ""
	case "edit_file":
		if in.Path == "" {
			return "Edited", " a file", ""
		}
		return "Edited ", in.Path, ""
	case "fetch_url":
		host := in.URL
		if u, err := url.Parse(in.URL); err == nil {
			host = u.Host
			if p := strings.Trim(u.Path, "/"); p != "" {
				if i := strings.IndexByte(p, '/'); i > 0 {
					p = p[:i]
				}
				host += "/" + p
			}
		}
		if host == "" {
			host = "a page"
		}
		return "Read ", host, ""
	case "calculate":
		if in.Expression == "" {
			return "Calculated", " an expression", ""
		}
		return "Calculated ", in.Expression, ""
	case "load_skill":
		if in.SkillName == "" {
			return "Loaded", " a skill", ""
		}
		return "Loaded ", in.SkillName, ""
	case "read_skill_resource":
		if in.ResourceName == "" {
			return "Read", " a skill resource", ""
		}
		return "Read ", in.ResourceName, ""
	case "run_skill_script":
		if in.ScriptName == "" {
			return "Ran", " a skill script", ""
		}
		return "Ran ", in.ScriptName, ""
	case "todos_add":
		return "Added", " a todo", ""
	case "todos_complete":
		return "Completed", " a todo", ""
	case "todos_remove":
		return "Removed", " a todo", ""
	case "todos_get_remaining":
		return "Read", " the remaining todos", ""
	case "todos_get_all":
		return "Read", " the todos", ""
	case "mode_get":
		return "Read", " the agent mode", ""
	case "mode_set":
		return "Changed", " the agent mode", ""
	case "file_memory_read", "file_memory_write", "file_memory_delete",
		"file_memory_ls", "file_memory_grep", "file_memory_replace", "file_memory_replace_lines":
		return "Used", " file memory", ""
	}
	return "Called ", name, ""
}

// oneLineText squashes whitespace and cuts a long argument to max runes.
func oneLineText(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}
