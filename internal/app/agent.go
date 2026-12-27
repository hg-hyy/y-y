package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/agentmode"
	"github.com/microsoft/agent-framework-go/agent/harness/filememory"
	"github.com/microsoft/agent-framework-go/agent/harness/todo"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/agent/harness/toolautocall"
	agentskills "github.com/microsoft/agent-framework-go/agent/skills"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/provider/otelprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/compact"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/ossandbox"
	"yy/internal/policy"
	"yy/internal/prompt"
	"yy/internal/remote"
	"yy/internal/resilience"
	"yy/internal/runtime"
	"yy/internal/sandbox"
	"yy/internal/tools"
	"yy/internal/trace"
	"yy/internal/transcript"
)

// model is the agent yy talks to: one agent, and a session per chat, so that
// opening another chat keeps the agent's memory of this one.
type model struct {
	mu    sync.Mutex
	cfg   config
	agent *agent.Agent
	// sideAgent is the read-only agent the side chats run on, made on first
	// use and dropped with the main agent when the settings change.
	sideAgent *agent.Agent
	sessions  map[int]*agent.Session
	// mcp is the client of the MCP servers whose tools are mounted, and
	// skills the native skills provider; both go with the agent they were
	// made for.
	mcp    *mcp.Client
	skills *agentskills.ContextProvider
	// mcpTools are the MCP tools of the current agent, kept so a declared
	// compensation can call one by name without listing the servers again.
	mcpTools []tool.Tool
	// memory is the optional file memory provider, closed with the agent.
	memory *filememory.Provider
	// todo is the optional todo list provider; the todo bar reads the
	// chat's list through it. nil while the extension is off.
	todo *todo.Provider
	// compactor is the fallback summary, built with the agent's client.
	compactor *compact.Compactor
	// window is the model's context window from the price table; 0 when the
	// model is unknown. It is atomic: the UI reads it on every render and
	// clock tick, and must not wait for prepare, which holds mu while it
	// builds the agent and asks each MCP server for its tools over the
	// network.
	window atomic.Int64
	// reads keeps each chat's read set for the write-before-read rule
	// (readsets.go).
	reads readSetStore
}

// prepare returns the agent, making it on first use and after the settings
// change.
func (m *model) prepare(a *app) *agent.Agent {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.agent != nil {
		return m.agent
	}
	clientOpts := []option.RequestOption{
		option.WithAPIKey(m.cfg.APIKey),
		option.WithBaseURL(m.cfg.BaseURL),
		// Transient model failures are retried: once on retry_model when it
		// is configured, otherwise on the same model. Every other request
		// keeps the main model.
		option.WithHTTPClient(modelHTTPClient(m.cfg)),
	}
	client := openai.NewClient(clientOpts...)
	// yy's own tools, and when the config asks for them the MCP servers'
	// tools and the native skills provider. Plan mode and grill mode mount
	// read-only tools only: no MCP server is started and the skills provider
	// (whose tools include run_skill_script) stays out until they are off.
	readOnly := a.readOnlyOn() && !a.toolsMinimal()
	list := a.tools()
	var mcpClient *mcp.Client
	var mcpFuncs []tool.Tool
	var deferred []tool.Tool
	if servers := enabledMCPServers(m.cfg.MCPServers); !readOnly && m.cfg.MCP.mountTools() && len(servers) > 0 {
		mcpClient = mcp.NewClient(servers)
		groups := a.mcpGroups(mcpClient)
		if len(groups) > 0 {
			// MCP tools stay out of the request's tool schemas: the model
			// unlocks one server's group at a time through request_tools.
			list = append(list, a.requestToolsTool(groups))
			deferred = a.deferredMCPTools(groups)
			for _, g := range groups {
				mcpFuncs = append(mcpFuncs, g.Tools...)
			}
		}
	}
	var providers []agent.ContextProvider
	var skillsProv *agentskills.ContextProvider
	if !readOnly && m.cfg.Skills.provider() {
		skillsProv = newSkillsProvider(a)
		providers = append(providers, skillsProv)
	}
	// The optional framework extensions: all off unless the config turns them
	// on, so a default build keeps exactly the P3 prompt and tool set.
	var todoProv *todo.Provider
	if m.cfg.Extensions.todo() {
		todoProv = todo.New(nil)
		providers = append(providers, todoProv)
	}
	if m.cfg.Extensions.plan() {
		providers = append(providers, agentmode.New(agentmode.Config{}))
	}
	var memory *filememory.Provider
	if !readOnly && !a.toolsMinimal() && m.cfg.Extensions.fileMemory() {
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
	extraRules := []toolapproval.AutoApprovalRule{approval.ToolAllowedRule(a.toolRemembered), truncatedCallRule()}
	if m.cfg.Extensions.llmClassifier() {
		extraRules = append(extraRules, approval.ClassifierRule(a.mode, classifier(client, m.cfg.Model)))
	}
	breaker := resilience.NewBreaker(resilience.DefaultThreshold, resilience.DefaultCooldown)
	middlewares := []agent.Middleware{
		// A tool call from a response cut off by the output token limit is
		// refused before anything else, so it spends no budget and leaves no
		// side-effect intent.
		a.truncationMiddleware(),
		// The per-turn budget and loop guard wrap a call before it runs, and
		// can stop the tool loop when a turn is spinning.
		a.limitsMiddleware(),
		// The guard runs before a tool: a red line is refused there
		// even if it somehow got past the approval flow.
		approval.Guard(approval.GuardConfig{
			OnInvoke:      a.toolInvoked,
			OnRefusal:     a.redlineRefused,
			OnRuleRefusal: a.ruleRefused,
			PreTool:       a.preToolHook,
			PostTool:      a.postToolHook,
		}),
		// The approval middleware asks the mode whether a call may run
		// on its own, and surfaces the rest to the Bridge.
		approval.ToolApproval(a.mode, extraRules...),
		// Inside the approval: an approved call is retried on a transient
		// failure (read-only tools) or replayed from the call-id ledger
		// (side-effecting tools) without asking the person again.
		a.resilienceMiddleware(breaker),
	}
	if m.cfg.Extensions.otel() {
		middlewares = append(middlewares, otelprovider.NewMiddleware(otelprovider.MiddlewareConfig{SourceName: "yy"}))
	}
	middlewares = append(middlewares, a.shotMiddleware(), requestInfoMiddleware(m.cfg.BaseURL))
	ac := openaiprovider.AgentConfig{
		Model: m.cfg.Model,
		Config: agent.Config{
			Name:        "yy",
			Description: "yy, a desktop coding and computer-use agent",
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
	}
	if len(deferred) > 0 {
		// Deferred MCP tools can be invoked by name once request_tools
		// unlocks their group, without being sent as tool schemas.
		ac.ToolAutoCall = &toolautocall.Config{AdditionalTools: deferred}
	}
	ac.RunOptions = append(ac.RunOptions, effortRunOptions(m.cfg, m.cfg.ReasoningEffort)...)
	m.agent = newProviderAgent(client, m.cfg, ac)
	window := m.cfg.Compaction.Window
	modelWin := m.cfg.contextWindow()
	if window <= 0 {
		window = modelWin
		if window <= 0 {
			window = compact.DefaultWindowTokens
		}
	}
	m.compactor = compact.New(compact.Config{
		WindowTokens:     window,
		ReserveTokens:    m.cfg.Compaction.reserveFor(window),
		KeepRecentTokens: m.cfg.Compaction.KeepRecentTokens,
		Tiers:            m.cfg.Compaction.tiers(),
		PrunePercent:     m.cfg.Compaction.prunePercent(),
		SummaryPercent:   m.cfg.Compaction.summaryPercent(),
		CollapsePercent:  m.cfg.Compaction.collapsePercent(),
		ProtectTurns:     m.cfg.Compaction.ProtectTurns,
	}, summarizer(client, m.cfg.Model))
	m.clampLearnedLimit()
	m.window.Store(int64(modelWin))
	m.mcp = mcpClient
	m.mcpTools = mcpFuncs
	m.skills = skillsProv
	m.memory = memory
	m.todo = todoProv
	return m.agent
}

// prepareSide returns the read-only agent the side chats run on: the main
// provider and history provider, the read-only tool set (researchTools) and
// the read-only gate, which refuses anything else without a dialog. A side
// chat never sees the main agent's tools or instructions.
func (m *model) prepareSide(a *app) *agent.Agent {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sideAgent != nil {
		return m.sideAgent
	}
	client := openai.NewClient(
		option.WithAPIKey(m.cfg.APIKey),
		option.WithBaseURL(m.cfg.BaseURL),
		option.WithHTTPClient(modelHTTPClient(m.cfg)),
	)
	ac := openaiprovider.AgentConfig{
		Model: m.cfg.Model,
		Config: agent.Config{
			Name:                                    "yy-side",
			Description:                             "a read-only side chat",
			HistoryProvider:                         a.history,
			RequirePerServiceCallHistoryPersistence: true,
			Tools:                                   a.researchToolPool(),
			Middlewares: []agent.Middleware{
				a.truncationMiddleware(),
				a.limitsMiddleware(), requestInfoMiddleware(m.cfg.BaseURL),
				approval.ToolApproval(func() approval.Mode { return approval.Auto }),
				readOnlyGate(a, sideGateWho),
			},
		},
	}
	ac.RunOptions = append(ac.RunOptions, effortRunOptions(m.cfg, m.cfg.ReasoningEffort)...)
	m.sideAgent = newProviderAgent(client, m.cfg, ac)
	return m.sideAgent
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
	m.window.Store(int64(cfg.contextWindow()))
	m.agent = nil
	m.sessions = nil
	m.closeResources()
}

// setCompaction changes when automatic compaction runs without forgetting
// the chats' sessions: the next run rebuilds the agent with the new
// threshold.
func (m *model) setCompaction(c compactionConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.Compaction = c
	m.agent = nil
	m.closeResources()
}

// setContextWindow changes the window the meter and compaction measure
// against (0 uses the model's own) without forgetting the chats' sessions:
// the next run rebuilds the compactor at the new size.
func (m *model) setContextWindow(override int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.ContextWindow = override
	m.window.Store(int64(m.cfg.contextWindow()))
	m.agent = nil
	m.closeResources()
}

// setEffort changes the reasoning effort sent with each request without
// forgetting the chats' sessions: the next run rebuilds the agent with it.
func (m *model) setEffort(effort string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.ReasoningEffort = normalizeEffort(effort)
	m.agent = nil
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
	return withPreferences(withReplyStyle(withMemoryRule(a.baseInstructions(transcriptPath), a), a.cfgCopy().replyStyle()), a.cfgCopy())
}

// withReplyStyle adds the chosen reply style as a closing line; the default
// style adds nothing, so the default prompt stays as it was.
func withReplyStyle(text, style string) string {
	note := prompt.StyleNote(style)
	if note == "" {
		return text
	}
	return text + "\n\n" + note
}

// baseInstructions is the runtime description of the current mode and tool
// surface, before the reply style is added.
func (a *app) baseInstructions(transcriptPath string) string {
	if a.approval != nil && a.mode() == approval.Unsafe {
		return prompt.UnsafeInstructions(transcriptPath)
	}
	if a.grillOn() && !a.toolsMinimal() {
		return a.withShellNote(grillInstructions + "\n\n" + prompt.DefaultInstructions(a.surfaceOptions(), transcriptPath))
	}
	if a.planOn() && !a.toolsMinimal() {
		return a.withShellNote(planInstructions + "\n\n" + prompt.DefaultInstructions(a.surfaceOptions(), transcriptPath))
	}
	if a.toolsMinimal() {
		return a.withShellNote(prompt.BasicInstructions(transcriptPath))
	}
	return a.withShellNote(prompt.DefaultInstructions(a.surfaceOptions(), transcriptPath))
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
// project folder, or the default workspace folder for a chat without one. The
// sandbox comes from the config, and unsafe mode lifts it.
func (a *app) workspace(ctx context.Context) tools.Workspace {
	root := ""
	var unavailable error
	if rc := runFrom(ctx); rc != nil {
		root = rc.root
	} else if t := turnFrom(ctx); t != nil {
		if c := a.conversationOf(t); c != nil {
			root = a.workDir(c)
		}
	}
	if root == "" {
		// Fail closed: when the default workspace cannot be made, every tool
		// reports this error instead of working in the home folder or the
		// process's current folder.
		root, unavailable = defaultWorkspaceDir()
	}
	ws := tools.Workspace{Unavailable: unavailable}
	if rc := runFrom(ctx); rc != nil {
		ws.Session = rc.sessionID
		ws.Turn = rc.turn
	} else if t := turnFrom(ctx); t != nil {
		if c := a.conversationOf(t); c != nil {
			ws.Session = c.sid
		}
		if t.store != nil {
			ws.Turn = t.store.MetaCopy().Turn + 1
		}
	}
	cfg := a.cfgCopy()
	mode := cfg.sandboxMode()
	if a.mode() == approval.Unsafe {
		mode = sandbox.Off
	}
	ws.Root = root
	ws.Sandbox = mode
	ws.History = tools.NewHistory(tools.DefaultHistoryDir())
	ws.Reads = a.defaultModel().reads.forSession(ws.Session)
	ws.ExplicitOverwrite = approval.PersonApproved(ctx)
	return ws
}

// osSandbox reports whether shell commands in this workspace run behind the
// OS-level sandbox: only in workspace_write mode, and only where the platform
// implements it (Windows low-integrity token, Linux Landlock). On a platform
// without an OS sandbox the command still runs under the path-rule guard, and
// the docs say so.
func (a *app) osSandbox(ws tools.Workspace) bool {
	return a.osSandboxMode(ws.Sandbox)
}

// osSandboxMode is osSandbox for a run that knows its sandbox mode without a
// workspace struct, as the turn core's hooks do.
func (a *app) osSandboxMode(mode sandbox.Mode) bool {
	return mode == sandbox.WorkspaceWrite && ossandbox.Supported() && !a.evalNoOSSandbox
}

// shellFinder finds the shell executable; a variable so tests can count the
// lookups.
var shellFinder = tools.FindShell

// shell returns the shell commands run in: the eval override when set, else
// the default order (the PowerShell shells, then bash). The lookup is done
// once per app: it walks PATH and probes install folders, and the context
// meter asks for the shell on every chat switch.
func (a *app) shell() (tools.Shell, error) {
	a.shellOnce.Do(func() {
		if a.evalShell != "" {
			if sh, err := shellFinder(a.evalShell); err == nil {
				a.shellSh, a.shellErr = sh, nil
				return
			}
		}
		a.shellSh, a.shellErr = shellFinder("")
	})
	return a.shellSh, a.shellErr
}

// takeSnapshot and snapshotSkipped live in workspacesnapshot.go.

// runBash runs one shell command in the workspace folder. The person's hooks
// run around it: a failing pre_bash hook refuses the command and its reason
// becomes the tool result; post_bash is best effort and never fails the turn.
// With bash.cwd_tracking on, a plain `cd` inside the workspace carries over to
// the next command of the turn; a cd that leaves the workspace refuses the
// command.
func (a *app) runBash(ctx context.Context, in tools.BashInput) (string, error) {
	ws := a.workspace(ctx)
	if ws.Unavailable != nil {
		return toolText("", ws.Unavailable)
	}
	sh, err := a.shell()
	if err != nil {
		return toolText("", err)
	}
	rc := runFrom(ctx)
	dir := ws.Root
	nextCwd := ""
	cfg := a.cfgCopy()
	tracking := cfg.Bash.cwdTracking() && rc != nil
	if tracking {
		dir = rc.currentCwd(ws.Root)
		if !pathWithinRoot(ws.Root, dir) {
			dir = ws.Root
			rc.setCwd(dir)
		}
		next, changed, refused := bashCwdAfter(dir, ws.Root, in.Command)
		if refused != "" {
			return toolText("the command was not run: "+refused, nil)
		}
		if changed {
			nextCwd = next
		}
	}
	runner := hooks.Runner{Config: cfg.Hooks, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: cfg.shellNetworkBlocked()}
	if reason, blocked := runner.PreBash(ctx, dir, in.Command); blocked {
		return toolText("the command was refused by the pre_bash hook: "+reason, nil)
	}
	// A plain delete command over workspace paths moves them to .yy/trash
	// instead of erasing them. Approval and the sandbox have already run on
	// the original command; anything the trash does not fully understand is
	// left to the shell below.
	if msg, moved := trashMoveCommand(ws.Root, dir, in.Command); moved {
		runner.Fire(ctx, hooks.EventPostBash, dir,
			"YY_BASH_COMMAND="+in.Command,
			"YY_BASH_EXIT=0")
		return msg, nil
	}
	timeout := tools.TimeoutFromSeconds(in.TimeoutS)
	maxChars := cfg.outputMaxChars()
	res, err := sh.Exec(ctx, tools.ShellRun{
		Command:      in.Command,
		Dir:          dir,
		Timeout:      timeout,
		MaxChars:     maxChars,
		BlockProgram: programBlocker(),
		Sandbox:      a.osSandbox(ws),
		BlockNetwork: cfg.shellNetworkBlocked(),
	})
	if err != nil {
		return toolText("", err)
	}
	if tracking && nextCwd != "" && res.Code == 0 {
		rc.setCwd(nextCwd)
	}
	a.auditBlockedPrograms(ctx, "bash", res.Blocked)
	runner.Fire(ctx, hooks.EventPostBash, dir,
		"YY_BASH_COMMAND="+in.Command,
		"YY_BASH_EXIT="+strconv.Itoa(res.Code))
	full := tools.ShellOutput(res, timeout)
	out := tools.TruncateTail(full, maxChars)
	out = noteFlakyBash(rc, dir, in.Command, res, out)
	return a.saveLongOutput(ctx, "bash", full, out, maxChars), nil
}

// runContext carries what a run's tools need through the context: the chat's
// session id and workspace folder, the turn number, and the hook that reports
// a tool call about to run. The window and headless runs share it.
type runContext struct {
	// conv is the chat's id, for log lines that name it.
	conv      int
	sessionID string
	root      string
	cwd       string
	// cwdMu guards cwd, which the bash tool updates when cwd tracking is on.
	cwdMu sync.Mutex
	// project is the chat's project folder, "" when it has none. It stays
	// the project folder in a git worktree, so the worktree shares the
	// project's long-term memory.
	project string
	trusted bool
	turn    int
	onStep  func(callID, lead, strong, tail string)
	// onArtifact reports a file a tool wrote or edited, so the window can
	// show it in the chat. Headless runs leave it nil.
	onArtifact func(tool, path, content, result, root string)
	// onShot reports a screenshot a tool took, so the window can show it
	// under the reply. Headless runs leave it nil.
	onShot func(sh *shot)
	// onNote adds a line under a call's step, as ask_user does with the
	// person's answer. Headless runs leave it nil.
	onNote func(callID, note string)
	// onLimits receives the turn's guard for the meter; headless runs leave it nil.
	onLimits func(*turnLimits)
	// bashExits remembers each bash command's last exit code for this run.
	bashExits bashExitTracker
	// writeFails counts the failed write_file and edit_file calls of this
	// turn per failure class, so the self-correction hint is given once.
	writeFails writeFails
	// owner is the reader's message the run answers, when there is one: the
	// snapshot taken for the turn is recorded on it for a later rewind.
	owner  *turn
	prompt string // this run's prompt text, for the memory provenance check
}

type runKey struct{}

// runFrom returns the run context a run belongs to.
func runFrom(ctx context.Context) *runContext {
	rc, _ := ctx.Value(runKey{}).(*runContext)
	return rc
}

// currentCwd returns the working directory the next bash command runs in:
// the tracked directory while cwd tracking is on, else the workspace root.
func (rc *runContext) currentCwd(root string) string {
	rc.cwdMu.Lock()
	defer rc.cwdMu.Unlock()
	if rc.cwd == "" {
		return root
	}
	return rc.cwd
}

// setCwd records the working directory the next bash command runs in.
func (rc *runContext) setCwd(dir string) {
	rc.cwdMu.Lock()
	defer rc.cwdMu.Unlock()
	rc.cwd = dir
}

// turnKey carries the turn through the context, so a function middleware
// running on the agent's goroutine adds its step to the right turn.
type turnKey struct{}

// turnFrom returns the turn the run belongs to.
func turnFrom(ctx context.Context) *turn {
	t, _ := ctx.Value(turnKey{}).(*turn)
	return t
}

// redlineRefused writes a red-line refusal to the audit trail with the rule's
// code, whether the approval bridge or the function guard refused the call.
func (a *app) redlineRefused(ctx context.Context, call approval.Call, p *policy.Prohibition) {
	code := ""
	if p != nil {
		code = p.Code
	}
	a.auditEvent(ctx, audit.TypeRedline, call.Name, "refused", code)
}

// toolInvoked adds the step of a call that is about to run. A call the mode
// approved on its own never showed up as a function call update, so the guard
// reports it here.
func (a *app) toolInvoked(ctx context.Context, call approval.Call) {
	a.auditEvent(ctx, audit.TypeTool, call.Name, "invoked", call.Label())
	if tr := trace.From(ctx); tr != nil {
		tr.StartKeyed(call.CallID, call.Name, trace.KindTool, map[string]string{"tool": call.Name})
	}
	lead, strong, tail := describeCall(call.Name, call.Arguments)
	// A call the mode let run on its own is logged as such: the dialog's
	// own answer was logged when it came, so that one is skipped.
	if !a.takeDialogCall(call.CallID) {
		label := call.Label()
		a.post(func() {
			a.recordApproval(approvalRecord{
				Time:     time.Now(),
				Tool:     call.Name,
				Label:    label,
				Mode:     a.mode().Title(),
				Decision: approvalDecisionAllowed,
				Auto:     true,
			})
		})
	}
	if rc := runFrom(ctx); rc != nil {
		if rc.onStep != nil {
			rc.onStep(call.CallID, lead, strong, tail)
		}
		// Unsafe runs a dangerous command without asking. Say so under the
		// step, so the chat still shows that one went through unchecked.
		if rc.onNote != nil && a.mode() == approval.Unsafe && policy.IsDangerous(call.Name, call.Arguments) {
			rc.onNote(call.CallID, tr("Unsafe mode ran this dangerous command without asking.", "无限制模式已直接执行这条危险命令，未询问。"))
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

// reportArtifact tells the window a tool wrote or edited a file, so the file
// shows in the chat as an artifact card.
func (a *app) reportArtifact(ctx context.Context, tool, path, content, result, root string) {
	rc := runFrom(ctx)
	if rc == nil || rc.onArtifact == nil {
		return
	}
	rc.onArtifact(tool, path, content, result, root)
}

// ask runs the agent for the turn, streaming its text and its tool calls back
// to the window, and answers any tool-approval request through the dialog.
// It runs in a goroutine.
func (a *app) ask(ctx context.Context, t *turn, prompt string, atts []*attachment) error {
	if t.store == nil {
		return fmt.Errorf("this chat has no transcript folder to keep its memory in")
	}
	sessionID := ""
	root := defaultWorkspace()
	project := ""
	trusted := true
	if c := a.conversationOf(t); c != nil {
		sessionID = c.sid
		f := a.folderFor(c)
		if f.cwd != "" {
			root = f.cwd
		}
		project = f.project
		trusted = f.trusted
	}
	auto := newAutoWorklog(t, prompt, trusted, root)
	// A remote turn also streams its text, tool calls, artifacts and status
	// to the phone.
	io := remote.TurnIOFrom(ctx)
	thinking := false
	rc := &runContext{
		conv:      t.conv,
		sessionID: sessionID,
		root:      root,
		cwd:       root,
		project:   project,
		trusted:   trusted,
		turn:      t.store.MetaCopy().Turn + 1,
		prompt:    prompt,
		owner:     t.owner,
		onStep: func(callID, lead, strong, tail string) {
			a.post(func() { a.addStep(t, callID, lead, strong, tail) })
		},
		onNote: func(callID, note string) {
			a.post(func() { a.setStepNote(t, callID, note) })
		},
		onLimits: t.setLimiter,
		onShot: func(sh *shot) {
			a.post(func() { a.addTurnShot(t, sh) })
		},
		onArtifact: func(tool, path, content, result, root string) {
			auto.addFile(path)
			a.post(func() {
				art := buildArtifact(tool, path, content, result, root)
				if art == nil {
					return
				}
				a.ids++
				art.id = a.ids
				a.addArtifact(t, art)
				if io != nil {
					io.Publish(remote.Event{
						Type: remote.EventArtifact, Tool: tool, Path: art.path, Name: art.name,
						Action: art.action, Size: art.size, Preview: clipRunes(art.preview, 400),
					})
				}
				if a.cur != nil && a.cur.id == t.conv {
					a.refreshDiff()
				}
			})
		},
	}
	ctx = context.WithValue(ctx, runKey{}, rc)
	sink := runSink{
		text: func(text string) {
			auto.setText(text)
			if io != nil {
				io.Publish(remote.Event{Type: remote.EventText, Text: text})
			}
			a.post(func() {
				if t.firstText.IsZero() && text != "" {
					t.firstText = time.Now()
				}
				t.text.Set(text)
				a.pinToEnd()
			})
		},
		resetText: func() {
			auto.setText("")
			if io != nil {
				io.Publish(remote.Event{Type: remote.EventTextReset})
			}
			a.post(func() { t.text.Set("") })
		},
		step: func(callID, lead, strong, tail string) {
			if io != nil {
				io.Publish(remote.Event{Type: remote.EventToolCall, CallID: callID, Lead: lead, Strong: strong, Tail: tail})
			}
			a.post(func() { a.addStep(t, callID, lead, strong, tail) })
		},
		endStep: func(callID string) {
			if io != nil {
				io.Publish(remote.Event{Type: remote.EventToolEnd, CallID: callID})
			}
			a.post(func() { a.endStep(t, callID); a.refreshTodos() })
		},
		think: func(full string) {
			if io != nil && !thinking && strings.TrimSpace(full) != "" {
				thinking = true
				io.Publish(remote.Event{Type: remote.EventStatus, Phase: "thinking", Text: "yy 正在思考…"})
			}
			a.post(func() { a.setStepThink(t, full) })
		},
		resetThink: func() {
			thinking = false
			a.post(func() { a.resetStepThink(t) })
		},
		stepCall: func(callID, name, args string) {
			auto.addCall(name)
			a.post(func() { a.setStepCall(t, callID, name, args) })
		},
		stepResult: func(callID, result string) {
			if io != nil {
				io.Publish(remote.Event{Type: remote.EventToolResult, CallID: callID, Text: clipRunes(result, 300)})
			}
			a.post(func() { a.setStepResult(t, callID, result); a.refreshTodos() })
		},
		note: func(res compact.Result) {
			a.post(func() {
				if t.note != nil {
					t.note.Set(compactedNote(res))
				}
			})
		},
		outcome: func(o turnOutcome) {
			note, answerless := outcomeNotice(o)
			if note == "" {
				return
			}
			a.post(func() {
				if t.note != nil {
					t.note.Set(note)
				}
				if t.outcome != nil && answerless {
					t.outcome.Set(string(o))
				}
			})
		},
	}
	before := t.store.MetaCopy()
	err := a.runCore(ctx, t.store, t.conv, prompt, atts, t.began, sink, a.approvalApprover(t))
	t.auto = auto.finish(err)
	// What the turn spent is the meta's delta across the run: every call it
	// made, retries and continuations included.
	t.usage = usageSince(before, t.store.MetaCopy(), time.Since(t.began))
	if lim := t.lim.Load(); lim != nil {
		t.usage.ModelMS, t.usage.ToolMS = lim.Durations()
	}
	return err
}

// runCore runs one prompt through the agent core on a chat's transcript: the
// window and the headless entry both go through it. The core itself lives in
// the runtime kernel; this wires what the app owns (the model and its
// session, the chat's workspace and hooks, compaction, the turn's guard and
// its stats) into its callbacks.
func (a *app) runCore(ctx context.Context, store *transcript.Store, conv int, prompt string, atts []*attachment, began time.Time, sink runSink, ask func(context.Context, approval.Call) approval.Reply) error {
	rc := runFrom(ctx)
	project := ""
	hasRunContext := rc != nil
	if rc != nil {
		project = rc.project
	}
	convC := a.conversationByID(conv)
	cfg := a.chatConfig(convC)
	md := a.chatModel(convC)
	// A side chat runs read-only on its own agent: no compaction, no
	// snapshots, the side prompt and a five-minute wall clock.
	sideConv := convC
	isSide := sideConv != nil && sideConv.side
	compactionOn := cfg.Compaction.enabled() && !isSide
	wallClock := cfg.Tools.maxTurn()
	if isSide {
		wallClock = sideWallClock
	}
	instr := a.instructions
	if isSide {
		instr = func(string) string { return a.sidePrompt(sideConv) }
	}
	var snapshot func(context.Context, string)
	if !isSide {
		snapshot = a.takeSnapshot
	}
	// A long turn checks the history before each model call as well, so a
	// turn whose tool results outgrow the window is compacted mid-turn
	// rather than sending the whole growth on every remaining call.
	if compactionOn {
		ctx = withMidTurnCompact(ctx, a.midTurnCompactor(conv, sideConv, sink))
	}
	// With the opt-in on, the chat's session folder rides the context so the
	// model transport records each request and response beside its transcript.
	if store != nil && cfg.recordModelTraces() {
		ctx = withModelTraceTurn(ctx, store.Dir(), store.MetaCopy().Turn+1)
	}
	core := &runtime.Core{
		Model:         cfg.Model,
		CompactionOn:  compactionOn,
		CostCapMicros: cfg.Cost.maxPerTurnMicros(),
		WallClock:     wallClock,
		Prepare: func(ctx context.Context) (*agent.Agent, *agent.Session, error) {
			var ag *agent.Agent
			if isSide {
				ag = md.prepareSide(a)
			} else {
				ag = md.prepare(a)
			}
			sess, err := md.session(ctx, ag, conv)
			if err != nil {
				return nil, nil, err
			}
			a.history.Bind(sess, store)
			return ag, sess, nil
		},
		Workspace: func(ctx context.Context) (string, sandbox.Mode) {
			ws := a.workspace(ctx)
			return ws.Root, ws.Sandbox
		},
		Hooks: func(ctx context.Context, _ string, mode sandbox.Mode) hooks.Runner {
			c := a.cfgCopy()
			return hooks.Runner{Config: c.Hooks, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
				Sandbox: a.osSandboxMode(mode), BlockNetwork: c.shellNetworkBlocked()}
		},
		TakeSnapshot: snapshot,
		Compact: func(ctx context.Context, store *transcript.Store, force bool) (compact.Result, error) {
			return a.compactHistory(ctx, a.conversationByID(conv), store, force, compactTriggerName(force))
		},
		CompactFailed: a.compactFailedToast,
		LearnLimit:    md.learnLimit,
		Compacted: func(conv int, res compact.Result) {
			// The note sits above the reply of the chat it belongs to; the
			// toast says the same thing once for whoever is looking.
			if sink.note != nil {
				sink.note(res)
			}
			if a.c != nil {
				a.post(func() {
					if a.c != nil {
						a.c.Toast(compactedNote(res))
					}
				})
			}
		},
		Instructions:   instr,
		Mode:           a.mode,
		OnRedline:      a.redlineRefused,
		OnRuleRefusal:  a.ruleRefused,
		RecordStats:    a.outcomeRecorder(sink),
		ResetToolGroup: a.resetToolGroup,
		Project:        project,
		HasRunContext:  hasRunContext,
		Limits: func(ctx context.Context) (context.Context, runtime.TurnLimits) {
			lim := newTurnLimits(a.cfgCopy().Tools.maxCalls())
			if rc := runFrom(ctx); rc != nil && rc.onLimits != nil {
				rc.onLimits(lim)
			}
			return withCompensations(withTurnLimits(ctx, lim), newCompState()), lim
		},
		UserMessage: func(p string, withAtts bool) *message.Message {
			if !withAtts {
				return userMessage(p, nil)
			}
			return userMessage(p, atts)
		},
		Describe: describeCall,
		Approver: desktopFocusAsk(ask),
		Recover:  a.recoverNote,
		ExportTrace: func(ctx context.Context, spans []trace.Span) {
			if !cfg.Extensions.otel() {
				return
			}
			if err := trace.ExportOTel(ctx, spans); err != nil {
				applog.Printf("otel export failed: %v", err)
			}
		},
		Plan: func(context.Context) string {
			if a.planMode != nil && a.planMode.Peek() {
				return "read-only plan mode"
			}
			return ""
		},
	}
	return core.Run(ctx, store, conv, prompt, began, sink)
}
