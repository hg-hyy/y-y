package app

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/microsoft/agent-framework-go/agent/harness/toolautocall"
	agentskills "github.com/microsoft/agent-framework-go/agent/skills"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/provider/otelprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/compact"
	"yy/internal/desktop"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/models"
	"yy/internal/ossandbox"
	"yy/internal/policy"
	"yy/internal/prompt"
	"yy/internal/resilience"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
	"yy/internal/yyhome"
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
	// tools and the native skills provider. Plan mode and grill mode mount
	// read-only tools only: no MCP server is started and the skills provider
	// (whose tools include run_skill_script) stays out until they are off.
	readOnly := a.readOnlyOn() && !a.toolsMinimal()
	list := a.tools()
	var mcpClient *mcp.Client
	var deferred []tool.Tool
	if !readOnly && m.cfg.MCP.mountTools() && len(m.cfg.MCPServers) > 0 {
		mcpClient = mcp.NewClient(m.cfg.MCPServers)
		groups := a.mcpGroups(mcpClient)
		if len(groups) > 0 {
			// MCP tools stay out of the request's tool schemas: the model
			// unlocks one server's group at a time through request_tools.
			list = append(list, a.requestToolsTool(groups))
			deferred = a.deferredMCPTools(groups)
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
	if m.cfg.Extensions.todo() {
		providers = append(providers, todo.New(nil))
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
	extraRules := []toolapproval.AutoApprovalRule{approval.ToolAllowedRule(a.toolRemembered)}
	if m.cfg.Extensions.llmClassifier() {
		extraRules = append(extraRules, approval.ClassifierRule(a.mode, classifier(client, m.cfg.Model)))
	}
	breaker := resilience.NewBreaker(resilience.DefaultThreshold, resilience.DefaultCooldown)
	middlewares := []agent.Middleware{
		// The per-turn budget and loop guard wrap a call before it runs, and
		// can stop the tool loop when a turn is spinning.
		a.limitsMiddleware(),
		// The guard runs before a tool: a red line is refused there
		// even if it somehow got past the approval flow.
		approval.Guard(approval.GuardConfig{
			OnInvoke:      a.toolInvoked,
			OnRefusal:     a.redlineRefused,
			OnRuleRefusal: a.ruleRefused,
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
	middlewares = append(middlewares, a.shotMiddleware())
	ac := openaiprovider.AgentConfig{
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
	}
	if len(deferred) > 0 {
		// Deferred MCP tools can be invoked by name once request_tools
		// unlocks their group, without being sent as tool schemas.
		ac.ToolAutoCall = &toolautocall.Config{AdditionalTools: deferred}
	}
	m.agent = newProviderAgent(client, m.cfg, ac)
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
		ReserveTokens:    m.cfg.Compaction.reserveFor(window),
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
// %USERPROFILE%\.yy\memory.
func memoryDir() (string, error) {
	return yyhome.ResolveDir("memory")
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
	if a.grillOn() && !a.toolsMinimal() {
		return grillInstructions + "\n\n" + prompt.DefaultInstructions(a.cfg.Tools.web(), desktop.Supported(), a.cfg.Memory.enabled(), a.requestToolsOn(), transcriptPath)
	}
	if a.planOn() && !a.toolsMinimal() {
		return planInstructions + "\n\n" + prompt.DefaultInstructions(a.cfg.Tools.web(), desktop.Supported(), a.cfg.Memory.enabled(), a.requestToolsOn(), transcriptPath)
	}
	if a.toolsMinimal() {
		return prompt.BasicInstructions(transcriptPath)
	}
	return prompt.DefaultInstructions(a.cfg.Tools.web(), desktop.Supported(), a.cfg.Memory.enabled(), a.requestToolsOn(), transcriptPath)
}

// requestToolsOn reports whether request_tools is mounted with the MCP
// servers' tools: plan and grill mode start no MCP server, and without a
// configured, mounted server there is nothing to request.
func (a *app) requestToolsOn() bool {
	return !a.readOnlyOn() && a.cfg.MCP.mountTools() && len(a.cfg.MCPServers) > 0
}

// planOn reports whether the session-only read-only plan mode is on.
func (a *app) planOn() bool {
	return a.planMode != nil && a.planMode.Peek()
}

// planTools are the read-only tools plan mode mounts.
func (a *app) planTools() []tool.Tool {
	list := []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "read_file",
			Description: "Read a text file in the workspace, up to 8000 chars; use offset or tail.",
		}, func(ctx context.Context, in tools.ReadInput) (string, error) {
			return toolText(a.workspace(ctx).Read(in.Path, in.Offset, in.Tail))
		})),
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			v, err := eval(expression)
			if err != nil {
				return toolText("", err)
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "rg",
			Description: "Search the workspace with ripgrep (file:line:text).",
		}, func(ctx context.Context, in tools.RGInput) (string, error) {
			return toolText(a.workspace(ctx).Search(ctx, in))
		})),
	}
	if a.cfg.Tools.web() {
		list = append(list,
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "fetch_url",
				Description: "Read the text of an http/https page or text file.",
				ArgName:     "url",
			}, func(ctx context.Context, url string) (string, error) {
				return toolText(fetchText(ctx, url))
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "web_search",
				Description: "Search the web; return titles, URLs and snippets.",
			}, func(ctx context.Context, in tools.SearchInput) (string, error) {
				return toolText(webSearch(ctx, in.Query, in.MaxResults))
			})),
		)
	}
	list = append(list, functool.MustNew(functool.Config{
		Name:        "now",
		Description: "Return the current local date, time and UTC offset.",
	}, func(ctx context.Context, _ struct{}) (string, error) {
		return nowText(time.Now()), nil
	}), functool.MustNew(functool.Config{
		Name:        "ask_user",
		Description: "Ask the user; options become buttons and they can type their own answer.",
	}, func(ctx context.Context, in tools.AskUserInput) (string, error) {
		return a.askUser(ctx, in)
	}))
	if a.cfg.Memory.enabled() {
		list = append(list, a.memoryReadTools()...)
		list = append(list, a.worklogReadTools()...)
	}
	return list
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
	if a.readOnlyOn() && !a.toolsMinimal() {
		return a.planTools()
	}
	list := []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "read_file",
			Description: "Read a text file in the workspace, up to 8000 chars; use offset or tail.",
		}, func(ctx context.Context, in tools.ReadInput) (string, error) {
			return toolText(a.workspace(ctx).Read(in.Path, in.Offset, in.Tail))
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "write_file",
			Description: "Create or overwrite a workspace text file with the given content.",
		}, func(ctx context.Context, in tools.WriteInput) (string, error) {
			ws := a.workspace(ctx)
			out, err := ws.Write(in.Path, in.Content)
			if err == nil {
				a.auditEvent(ctx, audit.TypeFile, "write_file", "write", in.Path)
				a.reportArtifact(ctx, "write_file", in.Path, in.Content, out, ws.Root)
			}
			return toolText(out, err)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "edit_file",
			Description: "Replace exact old_text with new_text in a workspace file (backup first).",
		}, func(ctx context.Context, in tools.EditInput) (string, error) {
			ws := a.workspace(ctx)
			out, err := ws.Edit(in.Path, in.OldText, in.NewText, in.ReplaceAll)
			if err == nil {
				a.auditEvent(ctx, audit.TypeFile, "edit_file", "edit", in.Path)
				a.reportArtifact(ctx, "edit_file", in.Path, "", out, ws.Root)
			}
			return toolText(out, err)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "bash",
			Description: "Run a shell command in the workspace; return output and exit code.",
		}, func(ctx context.Context, in tools.BashInput) (string, error) {
			return a.runBash(ctx, in)
		})),
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			v, err := eval(expression)
			if err != nil {
				return toolText("", err)
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "rg",
			Description: "Search the workspace with ripgrep (file:line:text).",
		}, func(ctx context.Context, in tools.RGInput) (string, error) {
			return toolText(a.workspace(ctx).Search(ctx, in))
		})),
	}
	if a.cfg.Tools.web() && !a.toolsMinimal() {
		list = append(list,
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "fetch_url",
				Description: "Read the text of an http/https page or text file.",
				ArgName:     "url",
			}, func(ctx context.Context, url string) (string, error) {
				return toolText(fetchText(ctx, url))
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "web_search",
				Description: "Search the web; return titles, URLs and snippets.",
			}, func(ctx context.Context, in tools.SearchInput) (string, error) {
				return toolText(webSearch(ctx, in.Query, in.MaxResults))
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_open",
				Description: "Open a URL or local HTML file in the right-panel browser and wait.",
			}, func(ctx context.Context, in tools.BrowserOpenInput) (string, error) {
				return a.browserOpen(ctx, in)
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_snapshot",
				Description: "Read the right-panel page: title, URL, text, numbered elements.",
			}, func(ctx context.Context, in tools.BrowserSnapshotInput) (string, error) {
				return a.browserSnapshot(ctx, in)
			})),
			browserScreenshotTool(a),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_click",
				Description: "Click an element by snapshot ref or CSS selector.",
			}, func(ctx context.Context, in tools.BrowserClickInput) (string, error) {
				return a.browserClick(ctx, in)
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_type",
				Description: "Type text into a page input; optionally press Enter.",
			}, func(ctx context.Context, in tools.BrowserTypeInput) (string, error) {
				return a.browserType(ctx, in)
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_eval",
				Description: "Run JavaScript in the right-panel page and return its result.",
			}, func(ctx context.Context, in tools.BrowserEvalInput) (string, error) {
				return a.browserEval(ctx, in)
			})),
		)
	}
	if a.toolsMinimal() {
		// Basic tools only: read_file, write_file, edit_file and bash.
		return list[:4]
	}
	if desktop.Supported() {
		list = append(list, desktopTools(a)...)
	}
	list = append(list, runScriptTool(a))
	if a.cfg.Memory.enabled() {
		list = append(list, a.memoryTools()...)
		list = append(list, a.worklogTools()...)
	}
	list = append(list,
		functool.MustNew(functool.Config{
			Name:        "now",
			Description: "Return the current local date, time and UTC offset.",
		}, func(ctx context.Context, _ struct{}) (string, error) {
			return nowText(time.Now()), nil
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "ssh",
			Description: "Run a shell command on a remote host over SSH (host key checked).",
		}, func(ctx context.Context, in tools.SSHInput) (string, error) {
			return a.runSSH(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "ssh_file",
			Description: "Read, write or list a remote path over SFTP (op: read/write/list).",
		}, func(ctx context.Context, in tools.SSHFileInput) (string, error) {
			return toolText(tools.RunSSHFile(ctx, in))
		})),
		functool.MustNew(functool.Config{
			Name:        "ask_user",
			Description: "Ask the user; options become buttons and they can type their own answer.",
		}, func(ctx context.Context, in tools.AskUserInput) (string, error) {
			return a.askUser(ctx, in)
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "skill_install",
			Description: "Install a skill from SKILL.md text into the user's skills folder.",
		}, func(ctx context.Context, in tools.SkillInstallInput) (string, error) {
			return a.skillInstall(in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "mcp_add",
			Description: "Add a stdio or HTTP MCP server to config.json (replaces same name).",
		}, func(ctx context.Context, in tools.MCPAddInput) (string, error) {
			return a.mcpAdd(in)
		})),
		a.researchTool(),
	)
	list = append(list, a.asyncTools()...)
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
// project folder, or the default workspace folder for a chat without one. The
// sandbox comes from the config, and unsafe mode lifts it.
func (a *app) workspace(ctx context.Context) tools.Workspace {
	root := ""
	var unavailable error
	if rc := runFrom(ctx); rc != nil {
		root = rc.root
	} else if t := turnFrom(ctx); t != nil {
		if c := a.conversationOf(t); c != nil {
			if p := a.projectByID(c.proj); p != nil && p.path != "" {
				root = p.path
			}
			if c.worktree != "" {
				root = c.worktree
			}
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
	mode := a.cfg.sandboxMode()
	if a.mode() == approval.Unsafe {
		mode = sandbox.Off
	}
	ws.Root = root
	ws.Sandbox = mode
	ws.History = tools.NewHistory(tools.DefaultHistoryDir())
	return ws
}

// osSandbox reports whether shell commands in this workspace run behind the
// OS-level sandbox: only in workspace_write mode, and only where the platform
// implements it (Windows low-integrity token, Linux Landlock). On a platform
// without an OS sandbox the command still runs under the path-rule guard, and
// the docs say so.
func (a *app) osSandbox(ws tools.Workspace) bool {
	return ws.Sandbox == sandbox.WorkspaceWrite && ossandbox.Supported()
}

// takeSnapshot copies the workspace before the turn runs, so /undo can put
// back what a shell command changed too. A failure is logged and never stops
// the turn; /undo then falls back to the file history.
func (a *app) takeSnapshot(ctx context.Context, root string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" || rc.turn <= 0 {
		return
	}
	dir := snapshot.DefaultDir()
	if dir == "" {
		return
	}
	if _, err := snapshot.New(dir).WithKeep(a.cfg.snapshotKeep()).Take(rc.sessionID, rc.turn, root); err != nil {
		applog.Printf("workspace snapshot for turn %d skipped: %v", rc.turn, err)
	}
}

// runBash runs one shell command in the workspace folder. The person's hooks
// run around it: a failing pre_bash hook refuses the command and its reason
// becomes the tool result; post_bash is best effort and never fails the turn.
func (a *app) runBash(ctx context.Context, in tools.BashInput) (string, error) {
	ws := a.workspace(ctx)
	if ws.Unavailable != nil {
		return toolText("", ws.Unavailable)
	}
	sh, err := tools.FindShell("")
	if err != nil {
		return toolText("", err)
	}
	runner := hooks.Runner{Config: a.cfg.Hooks, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: a.cfg.shellNetworkBlocked()}
	if reason, blocked := runner.PreBash(ctx, ws.Root, in.Command); blocked {
		return toolText("the command was refused by the pre_bash hook: "+reason, nil)
	}
	timeout := tools.DefaultTimeout
	if in.TimeoutS > 0 {
		timeout = time.Duration(in.TimeoutS) * time.Second
	}
	maxChars := a.cfg.outputMaxChars()
	res, err := sh.Exec(ctx, tools.ShellRun{
		Command:      in.Command,
		Dir:          ws.Root,
		Timeout:      timeout,
		MaxChars:     maxChars,
		BlockProgram: programBlocker(),
		Sandbox:      a.osSandbox(ws),
		BlockNetwork: a.cfg.shellNetworkBlocked(),
	})
	if err != nil {
		return toolText("", err)
	}
	a.auditBlockedPrograms(ctx, "bash", res.Blocked)
	runner.Fire(ctx, hooks.EventPostBash, ws.Root,
		"YY_BASH_COMMAND="+in.Command,
		"YY_BASH_EXIT="+strconv.Itoa(res.Code))
	full := tools.ShellOutput(res, timeout)
	out := tools.TruncateMiddle(full, maxChars)
	return a.saveLongOutput(ctx, "bash", full, out, maxChars), nil
}

// compactHistory runs the fallback summary over the chat's transcript. With
// force false it only runs when the estimated context is over the window
// minus the reserve; a successful summary replaces the transcript and is
// written to transcript.json. The summary replaces the first message, which
// carried the <context> block (AGENTS.md, skills, memory index), so a fresh
// context block is put back in front of the summary: after compaction the
// model still knows the folder and its long-term memory.
func (a *app) compactHistory(ctx context.Context, c *conversation, store *transcript.Store, force bool) (compact.Result, error) {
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
		if c != nil && !(a.approval != nil && a.mode() == approval.Unsafe) {
			if block := a.contextBlock(c); block != "" {
				note := userMessage(block, nil)
				if len(out) > 0 {
					out = append([]*message.Message{out[0], note}, out[1:]...)
				} else {
					out = []*message.Message{note}
				}
			}
		}
		store.Compact(out)
	}
	return res, nil
}

// compactFailedToast tells the person in the window that the summary could
// not be made; the log already holds the reason. Headless runs have no
// window to tell.
func (a *app) compactFailedToast() {
	if a.c == nil {
		return
	}
	a.post(func() {
		if a.c != nil {
			a.c.Toast(tr("Automatic compaction failed; the chat was left as it was.", "自动压缩失败，对话保持原样。"))
		}
	})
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
	// onNote adds a line under a call's step, as ask_user does with the
	// person's answer. Headless runs leave it nil.
	onNote func(callID, note string)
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

// redlineRefused writes a red-line refusal to the audit trail with the rule's
// code, whether the approval bridge or the function guard refused the call.
func (a *app) redlineRefused(ctx context.Context, call approval.Call, p *policy.Prohibition) {
	code := ""
	if p != nil {
		code = p.Code
	}
	a.auditEvent(ctx, audit.TypeRedline, call.Name, "refused", code)
}

// ruleRefused writes a path-rule refusal to the audit trail, with the rule id
// and note that decided it.
func (a *app) ruleRefused(ctx context.Context, call approval.Call, reason string) {
	a.auditEvent(ctx, audit.TypeFile, call.Name, "refused", reason)
}

// toolInvoked adds the step of a call that is about to run. A call the mode
// approved on its own never showed up as a function call update, so the guard
// reports it here.
func (a *app) toolInvoked(ctx context.Context, call approval.Call) {
	a.auditEvent(ctx, audit.TypeTool, call.Name, "invoked", call.Label())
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
		if p := a.projectByID(c.proj); p != nil && p.path != "" {
			root = p.path
			project = p.path
			trusted = p.trusted
		}
		if c.worktree != "" {
			root = c.worktree
		}
	}
	rc := &runContext{
		conv:      t.conv,
		sessionID: sessionID,
		root:      root,
		cwd:       root,
		project:   project,
		trusted:   trusted,
		turn:      t.store.MetaCopy().Turn + 1,
		onStep: func(callID, lead, strong, tail string) {
			a.post(func() { a.addStep(t, callID, lead, strong, tail) })
		},
		onNote: func(callID, note string) {
			a.post(func() { a.setStepNote(t, callID, note) })
		},
		onArtifact: func(tool, path, content, result, root string) {
			a.post(func() {
				art := buildArtifact(tool, path, content, result, root)
				if art == nil {
					return
				}
				a.ids++
				art.id = a.ids
				a.addArtifact(t, art)
				if a.cur != nil && a.cur.id == t.conv {
					a.refreshDiff()
				}
			})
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
	return a.runCore(ctx, t.store, t.conv, prompt, atts, t.began, sink, a.askApproval)
}

// stoppedTurnNote is the harness line a stopped turn leaves at the end of the
// transcript, so the model knows the turn was interrupted rather than done.
const stoppedTurnNote = "[harness] the user stopped this turn before it finished. The messages above are what they asked and what had already been done; continue from them if the next message refers to this task."

// runCore runs one prompt through the agent on a chat's transcript: it binds
// the history, runs the hooks, compacts when enabled, streams through sink,
// answers approval requests with ask, and ends the turn. The window and the
// headless entry both go through it.
func (a *app) runCore(ctx context.Context, store *transcript.Store, conv int, prompt string, atts []*attachment, began time.Time, sink runSink, ask func(context.Context, approval.Call) approval.Answer) error {
	if store == nil {
		return fmt.Errorf("this chat has no transcript folder to keep its memory in")
	}
	metaBefore := store.MetaCopy()
	hasProject := false
	if rc := runFrom(ctx); rc != nil {
		hasProject = rc.project != ""
	}
	// The MCP group unlocked last turn does not carry over: every turn asks
	// for the group it needs.
	a.resetToolGroup(conv)
	ag := a.model.prepare(a)
	sess, err := a.model.session(ctx, ag, conv)
	if err != nil {
		return err
	}
	a.history.Bind(sess, store)
	ws := a.workspace(ctx)
	root := ws.Root
	runner := hooks.Runner{Config: a.cfg.Hooks, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: a.cfg.shellNetworkBlocked()}
	// The approval layer reads the workspace and sandbox mode from ctx, so
	// the path rules judge a call's path in this run's folder.
	ctx = sandbox.WithWorkspace(ctx, root, ws.Sandbox)
	if rc := runFrom(ctx); rc != nil {
		ctx = sandbox.WithProject(ctx, rc.project)
	}
	// A copy of the workspace before the turn, so /undo also takes back what
	// a shell command changed.
	a.takeSnapshot(ctx, root)
	if store.Empty() {
		runner.Fire(ctx, hooks.EventSessionStart, root, "YY_SESSION="+store.Dir())
	}
	// The fallback summary runs before the model call when the history has
	// outgrown the model's window; it is off unless the config enables it. A
	// failure is logged and the turn goes on with the history as it is.
	if a.cfg.Compaction.enabled() {
		if res, err := a.compactHistory(ctx, a.conversationByID(conv), store, false); err != nil {
			applog.Printf("automatic compaction failed (chat %d, model %s): %v", conv, a.cfg.Model, err)
			a.compactFailedToast()
		} else if res.Compacted {
			applog.Printf("automatic compaction (chat %d): %d -> %d items, %d -> %d tokens", conv,
				res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens)
		}
	}
	opts := []agent.Option{
		agent.WithSession(sess),
		agent.Stream(true),
		agent.WithInstructions(a.instructions(store.Path())),
	}
	bridge := &approval.Bridge{Mode: a.mode, Ask: desktopFocusAsk(ask), OnRefusal: a.redlineRefused, OnRuleRefusal: a.ruleRefused}
	if led, lerr := resilience.OpenLedger(filepath.Join(store.Dir(), "sideeffects.jsonl")); lerr != nil {
		applog.Printf("side-effect ledger for chat %d unavailable: %v", conv, lerr)
	} else {
		defer led.Close()
		ctx = resilience.WithLedger(ctx, led)
	}
	lim := newTurnLimits(a.cfg.Tools.maxCalls())
	lim.costCap = a.cfg.Cost.maxPerTurnMicros()
	ctx = withTurnLimits(ctx, lim)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	lim.onCostCap = cancelRun
	finish := ""
	toolCalls := 0
	var full strings.Builder
	onUpdate := func(update *agent.ResponseUpdate) {
		if update.FinishReason != "" {
			finish = update.FinishReason
		}
		lim.observeUsage(update.Usage(), conv, a.cfg.Model)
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
				toolCalls++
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
	run := func(msgs []*message.Message) error {
		finish = ""
		return bridge.Run(runCtx, ag, opts, msgs, onUpdate)
	}
	err = run([]*message.Message{userMessage(prompt, atts)})
	if err != nil && ctx.Err() == nil && !lim.costExceeded() && a.cfg.Compaction.enabled() && isContextOverflow(err) {
		// The model refused the request as too long: summarize older history
		// now (even below the threshold, which may produce an extra model
		// call) and send the same turn again.
		applog.Printf("context overflow (chat %d, model %s): forcing compaction and retrying", conv, a.cfg.Model)
		res, cerr := a.compactHistory(ctx, a.conversationByID(conv), store, true)
		if cerr != nil {
			applog.Printf("forced compaction failed (chat %d): %v", conv, cerr)
			a.compactFailedToast()
		} else if res.Compacted {
			full.Reset()
			if sink.resetText != nil {
				sink.resetText()
			}
			err = run([]*message.Message{userMessage(prompt, atts)})
		}
	}
	if err != nil && store.PendingEdit() && ctx.Err() == nil && !lim.costExceeded() {
		// The model edited its transcript and the API refused it: put the
		// last accepted transcript back, say so, and try the same messages
		// once more.
		reason, detail := rejectionReason(err)
		if store.Revert(reason, detail) {
			applog.Printf("transcript edit rejected (%s): reverted and retrying", reason)
			retry := store.RetryMessages()
			full.Reset()
			if sink.resetText != nil {
				sink.resetText()
			}
			err = run(retry)
		}
	}
	// A reply cut off by the output token limit is asked to continue once,
	// from where it stopped, so a half-finished answer is not left as if it
	// were complete.
	if err == nil && ctx.Err() == nil && finish == "length" && !lim.costExceeded() {
		applog.Printf("model output hit the token limit (chat %d, model %s): asking it to continue once", conv, a.cfg.Model)
		if cerr := run([]*message.Message{userMessage(continueTurnNote, nil)}); cerr != nil {
			applog.Printf("continuation after truncation failed (chat %d): %v", conv, cerr)
			err = cerr
		}
	}
	if lim.costExceeded() {
		// The turn spent more than its cost cap: stop, keep what was done,
		// and say so in the turn and the transcript.
		spent, capMicros := lim.costSpent()
		store.StopTurn(prompt, fmt.Sprintf(costCapNote, fmtUsageCost(spent), fmtUsageCost(capMicros)), repairTurn)
		turnNo := store.MetaCopy().Turn + 1
		applog.Printf("turn stopped by the cost cap (chat %d, model %s): spent %s of %s", conv, a.cfg.Model, fmtUsageCost(spent), fmtUsageCost(capMicros))
		_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo, Text: string(outcomeCostCapped)})
		a.recordTurnStats(store, metaBefore, outcomeCostCapped, time.Since(began), toolCalls, hasProject)
		return fmt.Errorf("cost cap reached: this turn spent %s of the %s limit; stopped and kept the work so far. Raise cost.max_per_turn_usd in config.json to allow more.",
			fmtUsageCost(spent), fmtUsageCost(capMicros))
	}
	if err != nil {
		if ctx.Err() != nil {
			// The user stopped the turn: keep what they asked and what had
			// been done, so the next message still knows about this task.
			store.StopTurn(prompt, stoppedTurnNote, repairTurn)
			applog.Printf("turn stopped (chat %d, model %s): kept the turn's progress", conv, a.cfg.Model)
			_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: store.MetaCopy().Turn + 1, Text: string(outcomeStopped)})
			a.recordTurnStats(store, metaBefore, outcomeStopped, time.Since(began), toolCalls, hasProject)
		} else {
			store.DiscardTurn()
			applog.Printf("turn failed (chat %d, model %s): %v", conv, a.cfg.Model, err)
		}
		return err
	}
	outcome := classifyTurn(finish, full.Len(), toolCalls)
	if outcome == outcomeEmpty {
		store.Note(emptyTurnNote)
		applog.Printf("warning: turn %d produced no text and no tool call (chat %d, model %s)", store.MetaCopy().Turn+1, conv, a.cfg.Model)
	}
	store.EndTurn(time.Since(began))
	turnNo := store.MetaCopy().Turn
	m := store.MetaCopy()
	applog.Printf("turn %d done in %s (model %s, in %d out %d, outcome %s)", turnNo, time.Since(began).Round(time.Millisecond), a.cfg.Model, m.InputTokens, m.OutputTokens, outcome)
	_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo, Text: string(outcome)})
	a.recordTurnStats(store, metaBefore, outcome, time.Since(began), toolCalls, hasProject)
	runner.Fire(ctx, hooks.EventPostTurn, root, "YY_TURN="+strconv.Itoa(turnNo))
	return nil
}

// repairTurn pairs every tool call in a kept turn with a result, so the next
// request never carries an unanswered call.
func repairTurn(items []*message.Message) []*message.Message {
	out, _ := session.RepairItemsWith(items, session.RepairNote)
	return out
}

// isContextOverflow reports whether a model error says the request exceeded
// the model's context window, the case a forced summary can recover from.
func isContextOverflow(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		text += " " + strings.ToLower(apiErr.RawJSON())
	}
	for _, needle := range []string{
		"context_length_exceeded", "maximum context length", "context length", "context window",
		"too many tokens", "prompt is too long", "reduce the length of the messages",
		"exceeds the context", "token limit", "max_tokens", "maximum number of tokens",
	} {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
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
