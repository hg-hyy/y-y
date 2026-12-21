// The read-only research subagent: the main agent delegates one question to a
// separate agent with its own context and only read-only tools, and gets back
// a short report. The subagent's tool calls and tool results stay in its own
// session, so the main chat's transcript only grows by the question and the
// report.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	"yy/internal/policy"
	"yy/internal/sandbox"
	"yy/internal/transcript"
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
// itself is left out so the depth stays 1.
var researchTools = map[string]bool{
	"read_file": true, "rg": true, "calculate": true, "now": true,
	"fetch_url": true, "web_search": true,
	"memory_read": true, "memory_search": true, "memory_list": true,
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

// researchToolPool is the parent's tool pool filtered to the read-only
// definition, so the subagent gets exactly the intersection of the two.
func (a *app) researchToolPool() []tool.Tool {
	var pool []tool.Tool
	for _, tl := range a.tools() {
		if researchTools[tl.Name()] {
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
}

// research runs the read-only research subagent for one question: a separate
// agent with a fresh session and no transcript of its own, so the main chat
// only receives the question it was asked and the report it returns. The
// subagent shares the turn's budget, cost cap and workspace through ctx; it
// returns the envelope header, the evidence line and its report, or an
// "Error: ..." text the main agent can read and recover from.
func (a *app) research(ctx context.Context, question string) string {
	out := a.researchRun(ctx, question, researchOpts{})
	if out.status != "ok" {
		return out.text
	}
	return out.envelopeText()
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
	pool := a.researchToolPool()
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
	cfg := a.cfgCopy()
	client := openai.NewClient(
		option.WithAPIKey(cfg.APIKey),
		option.WithBaseURL(cfg.BaseURL),
	)
	col := newEvidenceCollector()
	ag := newProviderAgent(client, cfg, openaiprovider.AgentConfig{
		Model: cfg.Model,
		Config: agent.Config{
			Name:        "yy-research",
			Description: "a read-only research subagent",
			Tools:       pool,
			// The turn's shared budget and loop guard wrap the subagent's
			// calls, the approval middleware auto-approves read-only calls
			// the mode allows, the gate enforces the read-only policy and
			// the evidence collector records what the calls read.
			Middlewares: []agent.Middleware{
				a.limitsMiddleware(),
				approval.ToolApproval(func() approval.Mode { return approval.Auto }),
				researchGate(a),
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
		agent.WithInstructions(researchInstructions),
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
			lim.ObserveUsage(update.Usage(), conv, cfg.Model)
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
		model:    cfg.Model,
		steps:    steps,
		tools:    calls,
		evidence: evidence,
		elapsed:  elapsed,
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
			applog.Printf("research subagent stopped (chat %d, model %s): %v", conv, cfg.Model, runCtx.Err())
			saveResearchOutcome(ctx, q, conv, ro.item, out)
			return out
		}
		out.status = "failed"
		out.errText = err.Error()
		out.text = "Error: research subagent failed: " + err.Error()
		applog.Printf("research subagent failed (chat %d, model %s): %v", conv, cfg.Model, err)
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
		conv, cfg.Model, steps, len(text), elapsed.Round(time.Millisecond))
	saveResearchOutcome(ctx, q, conv, ro.item, out)
	return out
}

// researchRecord is one subagent run written under the chat's own folder
// (sessions/<id>/research/): what it was asked, how many tool calls it made,
// how long it took and the report it handed back. The subagent's own tool
// calls and tool results stay in its separate session and never enter the
// main transcript; this record is the audit trail the person can open.
type researchRecord struct {
	Question string `json:"question"`
	Model    string `json:"model"`
	Chat     int    `json:"chat"`
	// Item is the fan-out ordinal (1..3) of the question, 0 for a single
	// research call.
	Item      int    `json:"item,omitempty"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	Steps     int    `json:"steps"`
	Chars     int    `json:"chars,omitempty"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Report    string `json:"report,omitempty"`
	At        string `json:"at"`
	// Envelope is the structured result of the run: status, tool calls,
	// evidence references with their times, usage, errors and timing (see
	// envelope.go). The readable tool result carries the same header line.
	Envelope *resultEnvelope `json:"envelope,omitempty"`
}

// saveResearchOutcome writes the record of one subagent run, including its
// result envelope, and returns the record path (empty when it could not be
// written).
func saveResearchOutcome(ctx context.Context, question string, conv, item int, out researchOutcome) string {
	env := out.envelope("research")
	rec := researchRecord{
		Question:  question,
		Model:     out.model,
		Chat:      conv,
		Item:      item,
		Status:    out.status,
		Error:     out.errText,
		Steps:     out.steps,
		Chars:     out.chars,
		ElapsedMS: out.elapsed.Milliseconds(),
		Envelope:  &env,
	}
	if out.status == "ok" {
		rec.Report = out.text
	}
	return saveResearchRecord(ctx, rec)
}

// saveResearchRecord writes one subagent record under the chat's folder and
// returns its path. It is best effort: a failed write is logged and never
// fails the research call.
func saveResearchRecord(ctx context.Context, rec researchRecord) string {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" {
		return ""
	}
	dir, err := transcript.SessionDir(rc.sessionID)
	if err != nil {
		applog.Printf("could not locate the chat folder for the research record: %v", err)
		return ""
	}
	rec.At = time.Now().UTC().Format(time.RFC3339)
	outDir := filepath.Join(dir, "research")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		applog.Printf("could not create the research folder: %v", err)
		return ""
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		applog.Printf("could not encode the research record: %v", err)
		return ""
	}
	name := fmt.Sprintf("research-turn-%04d-%d.json", rc.turn, time.Now().UnixNano())
	if rec.Item > 0 {
		name = fmt.Sprintf("research-turn-%04d-q%d-%d.json", rc.turn, rec.Item, time.Now().UnixNano())
	}
	path := filepath.Join(outDir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		applog.Printf("could not save the research record: %v", err)
		return ""
	}
	return path
}

// truncateReport cuts a subagent report to max runes and marks the cut.
func truncateReport(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "\n…(report truncated)"
}

// researchGate enforces the read-only policy on the research subagent's own
// tool calls. The parent's call to research was already approved by the
// person's mode, so the allowed read-only calls inside need no second prompt.
func researchGate(a *app) agent.Middleware {
	return readOnlyGate(a, "the read-only research subagent")
}

// readOnlyGate enforces the read-only policy on an agent's tool calls (the
// research subagent, a side chat): only the research tool set may run, red
// lines and sandbox denials refuse the call, and an ask (a path rule, a
// dangerous call) fails closed because the agent has no dialog to ask
// through. who names the agent in the refusal texts.
func readOnlyGate(a *app, who string) agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		if inv == nil || inv.Function == nil {
			return next(ctx)
		}
		name := inv.Function.Name()
		if !researchTools[name] {
			return fmt.Sprintf("Error: %s may not call %s.", who, name), nil
		}
		call := approval.Call{CallID: inv.CallID, Name: name, Arguments: inv.Arguments}
		if p := policy.Explain(name, inv.Arguments); p != nil {
			if a != nil {
				a.redlineRefused(ctx, call, p)
			}
			return p.Refusal(), nil
		}
		d := approval.Auto.Decide(name, inv.Arguments)
		if ws, ok := sandbox.WorkspaceFrom(ctx); ok {
			d = approval.DecideCall(approval.Auto, name, inv.Arguments, ws)
		}
		switch d.Verdict {
		case approval.Allow:
			return next(ctx)
		case approval.Deny:
			return "Error: " + d.Reason, nil
		default:
			reason := d.Reason
			if reason == "" {
				reason = "this call needs approval and " + who + " cannot ask the user"
			}
			return "Error: " + who + " may not run " + name + " here: " + reason, nil
		}
	}}
}
