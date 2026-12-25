// The read-only research subagent: the main agent delegates one question to a
// separate agent with its own context and only read-only tools, and gets back
// a short report. The subagent's tool calls and tool results stay in its own
// session, so the main chat's transcript only grows by the question and the
// report.

package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/orchestrator"
)

const (
	// researchToolName is the tool the main agent calls to delegate a
	// read-only research question to the subagent.
	researchToolName = "research"
	// researchMaxChars bounds the report the subagent hands back, so a long
	// report cannot fill the main chat's transcript.
	researchMaxChars = 8000
)

// researchTimeout bounds one subagent run. It is a variable so a test can
// shorten it; the default two minutes keeps a runaway subagent from holding
// the turn.
var researchTimeout = 2 * time.Minute

// researchInstructions is the subagent's whole system prompt: it is a
// read-only researcher, answers the one question it was given, and ends with
// a compact report that cites what it read.
const researchInstructions = `You are a read-only research subagent working for yy. You receive one question; investigate it with the read-only tools you are given (files in the workspace, long-term memory, and the web when mounted) and answer it.

Rules:
- Only read. You cannot write files, run commands, change settings or ask the user; do not try.
- Open the files or pages you rely on instead of guessing. When a file or page is cut off, read the part you need.
- Reply with a short report for the main agent: the answer first, then the evidence (paths with line numbers or URLs). Say what you could not determine.
- When the question is answered, reply without calling a tool.`

// researchTools is the read-only definition of the research subagent: the
// subagent's tools are the parent's tool pool intersected with this set.
// Nothing that writes, runs commands, changes yy's settings, drives the
// desktop, reaches an MCP server or asks the user is in it, and research
// itself is left out so the depth stays 1. The set is the researcher role's
// tool list (orchestrator.RoleFor), so the role registry is the single
// source of what a read-only role may call.
var researchTools = toolSetOf(roleTools(orchestrator.RoleResearcher))

// roleTools returns the built-in role's tool list.
func roleTools(name string) []string {
	r, _ := orchestrator.RoleFor(name)
	return r.Tools
}

// toolSetOf turns a tool list into a lookup set.
func toolSetOf(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
}

// researchTool is the main agent's research tool: it takes one self-contained
// question and returns the subagent's report, or an "Error: ..." text the
// main agent can read and recover from.
func (a *app) researchTool() tool.Tool {
	return tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
		Name:        researchToolName,
		Description: "Delegate a research question to a read-only subagent with its own context; it reads files, memory or the web and returns a report. It cannot write files, run commands or ask the user.",
		ArgName:     "question",
	}, func(ctx context.Context, question string) (string, error) {
		return a.research(ctx, question), nil
	}))
}

// researchToolPool is the parent's tool pool filtered to the researcher
// role (with any config override), so the subagent gets exactly the
// intersection of the two.
func (a *app) researchToolPool() []tool.Tool {
	role := roleFor(a.cfgCopy(), orchestrator.RoleResearcher)
	return a.toolPoolFor(role.Tools)
}

// toolPoolFor is the parent's tool pool filtered to the allowed names: the
// tools a role (and its task contract's whitelist) may call.
func (a *app) toolPoolFor(allowed []string) []tool.Tool {
	set := toolSetOf(allowed)
	var pool []tool.Tool
	for _, tl := range a.tools() {
		if set[tl.Name()] {
			pool = append(pool, tl)
		}
	}
	return pool
}

// researchOpts are the per-run settings of one subagent run: the report
// character cap, the run timeout and the fan-out item ordinal (1..3, used in
// the record file name). Zero values use the defaults: researchMaxChars,
// researchTimeout and no ordinal.
type researchOpts struct {
	maxChars int
	timeout  time.Duration
	item     int
	// role is the role the run executes as (researcher by default); it fixes
	// the tool set and the model of the run.
	role orchestrator.Role
}

// effectiveRole returns the run's role, resolving the default researcher
// role (with the config's override) when none was set.
func (ro researchOpts) effectiveRole(cfg config) orchestrator.Role {
	if ro.role.Name != "" {
		return ro.role
	}
	return roleFor(cfg, orchestrator.RoleResearcher)
}

// research runs the read-only research subagent for one question: a separate
// agent with a fresh session and no transcript of its own, so the main chat
// only receives the question it was asked and the report it returns. The
// subagent shares the turn's budget, cost cap and workspace through ctx; it
// returns the envelope header, the evidence line and its report, or an
// "Error: ..." text the main agent can read and recover from.
func (a *app) research(ctx context.Context, question string) string {
	out := a.researchRunPlan(ctx, question, researchOpts{})
	if out.status != "ok" {
		return out.text
	}
	return out.envelopeText()
}

// researchRunPlan runs one research question as a one-task plan of the
// orchestration layer: the question becomes a task contract (task id, parent
// turn, objective, input refs, output schema, role tool whitelist, budget,
// deadline), the scheduler drives its state machine and records the board
// and the span trace, and the executor is researchRun itself. A blank
// question fails validation before any plan exists.
func (a *app) researchRunPlan(ctx context.Context, question string, ro researchOpts) researchOutcome {
	q := strings.TrimSpace(question)
	if q == "" {
		return a.researchRun(ctx, question, ro)
	}
	cfg := a.cfgCopy()
	role := ro.effectiveRole(cfg)
	ro.role = role
	maxChars := ro.maxChars
	if maxChars <= 0 {
		maxChars = researchMaxChars
	}
	timeout := ro.timeout
	if timeout <= 0 {
		timeout = researchTimeout
	}
	conv, turn := 0, 0
	if rc := runFrom(ctx); rc != nil {
		conv, turn = rc.conv, rc.turn
	}
	parent := fmt.Sprintf("turn-%d", turn)
	spec := orchestrator.ResearchSpec{
		ID:           "research",
		Parent:       parent,
		Objective:    q,
		Role:         role.Name,
		InputRefs:    []string{fmt.Sprintf("chat:%d", conv)},
		AllowedTools: append([]string(nil), role.Tools...),
		Budget:       orchestrator.Budget{MaxChars: maxChars, TimeoutMS: timeout.Milliseconds()},
		Deadline:     time.Now().Add(timeout),
	}
	plan := orchestrator.PlanSingle(parent, spec)
	var out researchOutcome
	exec := func(tctx context.Context, task orchestrator.Task) orchestrator.Result {
		out = a.researchRun(tctx, question, ro)
		return outcomeResult(out)
	}
	sum, tr := a.runPlan(ctx, plan, exec, 1, orchestrator.PolicyAbort)
	if out.status == "" {
		out = unrunOutcome(findTask(sum.Tasks, spec.ID))
		out.traceID = tr.ID()
		out.role = role.Name
		out.taskID = spec.ID
	}
	return out
}

// researchOutcome is one subagent run's result: the report (or "Error: ..."
// text) handed back plus what the result envelope records: status, the tool
// calls made, evidence references, usage, errors and timing.
type researchOutcome struct {
	text      string
	status    string
	errText   string
	model     string
	steps     int
	tools     []string
	evidence  []evidenceRef
	usage     envelopeUsage
	elapsed   time.Duration
	chars     int
	truncated bool
	// taskID, role and traceID name the task contract, role and trace the
	// run belonged to (empty when the subagent was called outside a plan).
	taskID  string
	role    string
	traceID string
}

// envelopeText renders a successful report behind its readable envelope: the
// header line, the evidence line when there is evidence, a blank line, then
// the report itself.
func (o researchOutcome) envelopeText() string {
	env := o.envelope("research")
	var b strings.Builder
	b.WriteString("[research] ")
	b.WriteString(envelopeHeader(env))
	if line := evidenceLine(env.Evidence); line != "" {
		b.WriteString("\n")
		b.WriteString(line)
	}
	b.WriteString("\n\n")
	b.WriteString(o.text)
	return b.String()
}

// researchRun runs the read-only research subagent once with the options of
// a single research call or one fan-out branch: its own report cap and
// timeout. Validation failures (blank question, no read-only tools) return a
// failed outcome with no model call and no record.
func (a *app) researchRun(ctx context.Context, question string, ro researchOpts) researchOutcome {
	q := strings.TrimSpace(question)
	if q == "" {
		return researchOutcome{
			status:  "failed",
			errText: "pass the research question as question.",
			text:    "Error: pass the research question as question.",
		}
	}
	cfg := a.cfgCopy()
	role := ro.effectiveRole(cfg)
	// The task contract's tool whitelist (when the run is part of a plan)
	// narrows the role's tool set; an empty whitelist means the role's own
	// set. The pool offered to the model and the gate that polices calls use
	// the same set, so the contract is enforced, not suggested.
	allowed := append([]string(nil), role.Tools...)
	if task, ok := orchestrator.TaskFrom(ctx); ok {
		allowed = orchestrator.AllowedTools(role, task.AllowedTools)
	}
	pool := a.toolPoolFor(allowed)
	if len(pool) == 0 {
		const msg = "no read-only tools are mounted for the research subagent in this session."
		return researchOutcome{status: "failed", errText: msg, text: "Error: " + msg}
	}
	maxChars := ro.maxChars
	if maxChars <= 0 {
		maxChars = researchMaxChars
	}
	timeout := ro.timeout
	if timeout <= 0 {
		timeout = researchTimeout
	}
	model := role.Model
	if model == "" {
		model = cfg.Model
	}
	who := "the read-only research subagent"
	if role.Name != orchestrator.RoleResearcher {
		who = "the read-only " + role.Name + " subagent"
	}
	client := openai.NewClient(
		option.WithAPIKey(cfg.APIKey),
		option.WithBaseURL(cfg.BaseURL),
	)
	col := newEvidenceCollector()
	ag := newProviderAgent(client, cfg, openaiprovider.AgentConfig{
		Model: model,
		Config: agent.Config{
			Name:        "yy-" + role.Name,
			Description: "a read-only " + role.Name + " subagent",
			Tools:       pool,
			// The turn's shared budget and loop guard wrap the subagent's
			// calls, the approval middleware auto-approves read-only calls
			// the mode allows, the gate enforces the role's read-only tool
			// set and the evidence collector records what the calls read.
			Middlewares: []agent.Middleware{
				a.truncationMiddleware(),
				a.limitsMiddleware(),
				approval.ToolApproval(func() approval.Mode { return approval.Auto }),
				readOnlyGateFor(a, who, toolSetOf(allowed)),
				evidenceMiddleware(col),
			},
		},
	})
	sess, err := ag.CreateSession(ctx)
	if err != nil {
		msg := "research subagent could not start: " + err.Error()
		return researchOutcome{status: "failed", errText: msg, text: "Error: " + msg}
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	opts := []agent.Option{
		agent.WithSession(sess),
		agent.Stream(true),
		agent.WithInstructions(roleInstructions(role)),
	}
	conv := 0
	if rc := runFrom(ctx); rc != nil {
		conv = rc.conv
	}
	lim := turnLimitsFrom(ctx)
	var before envelopeUsage
	if lim != nil {
		before = lim.Usage()
	}
	start := time.Now()
	steps := 0
	var report strings.Builder
	// The parent already approved this call in the person's mode, so inside
	// the subagent every read-only call is decided in auto: the gate refuses
	// anything the read-only policy does not allow, and a request that
	// somehow still needs the person is denied because there is no dialog.
	bridge := &approval.Bridge{
		Mode:          func() approval.Mode { return approval.Auto },
		OnRefusal:     a.redlineRefused,
		OnRuleRefusal: a.ruleRefused,
	}
	err = bridge.Run(runCtx, ag, opts, []*message.Message{message.NewText(q)}, func(update *agent.ResponseUpdate) {
		if update == nil {
			return
		}
		if lim != nil {
			lim.ObserveUsage(update.Usage(), conv, model)
		}
		for _, ct := range update.Contents {
			switch c := ct.(type) {
			case *message.TextContent:
				if c != nil && c.Text != "" {
					report.WriteString(c.Text)
				}
			case *message.FunctionCallContent:
				// A tool call starts a new model round: text before it was
				// the subagent thinking aloud, not its report.
				steps++
				report.Reset()
			}
		}
	})
	elapsed := time.Since(start)
	evidence, calls := col.snapshot()
	out := researchOutcome{
		model:    model,
		steps:    steps,
		tools:    calls,
		evidence: evidence,
		elapsed:  elapsed,
		role:     role.Name,
	}
	if task, ok := orchestrator.TaskFrom(ctx); ok {
		out.taskID = task.ID
	}
	if tr := orchestrator.TraceFrom(ctx); tr != nil {
		out.traceID = tr.ID()
		sp := tr.Start(orchestrator.SpanFrom(ctx), "subagent:"+role.Name, "subagent", role.Name, out.taskID)
		defer func() {
			tr.Finish(sp, out.status, map[string]string{
				"model":      model,
				"tool_calls": strconv.Itoa(len(out.tools)),
			})
		}()
	}
	if lim != nil {
		after := lim.Usage()
		out.usage = envelopeUsage{
			ModelCalls:   after.ModelCalls - before.ModelCalls,
			InputTokens:  after.InputTokens - before.InputTokens,
			OutputTokens: after.OutputTokens - before.OutputTokens,
			CostMicros:   after.CostMicros - before.CostMicros,
		}
	}
	if err != nil {
		if runCtx.Err() != nil {
			out.status = "stopped"
			out.errText = runCtx.Err().Error()
			out.text = "Error: research subagent stopped: " + runCtx.Err().Error()
			applog.Printf("research subagent stopped (chat %d, model %s): %v", conv, model, runCtx.Err())
			saveResearchOutcome(ctx, q, conv, ro.item, out)
			return out
		}
		out.status = "failed"
		out.errText = err.Error()
		out.text = "Error: research subagent failed: " + err.Error()
		applog.Printf("research subagent failed (chat %d, model %s): %v", conv, model, err)
		saveResearchOutcome(ctx, q, conv, ro.item, out)
		return out
	}
	text := strings.TrimSpace(report.String())
	if text == "" {
		out.status = "empty"
		out.errText = "the subagent returned no report."
		out.text = "Error: research subagent returned no report."
		saveResearchOutcome(ctx, q, conv, ro.item, out)
		return out
	}
	out.status = "ok"
	out.text = truncateReport(text, maxChars)
	out.truncated = out.text != text
	out.chars = utf8.RuneCountInString(out.text)
	applog.Printf("research subagent finished (chat %d, model %s): %d tool calls, %d chars in %s",
		conv, model, steps, len(text), elapsed.Round(time.Millisecond))
	saveResearchOutcome(ctx, q, conv, ro.item, out)
	return out
}
