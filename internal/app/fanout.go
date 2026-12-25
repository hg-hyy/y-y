// The fanout tool: run up to three independent read-only research questions
// in parallel, each in its own subagent context, and hand the main agent one
// numbered report. It is the T1 form of the multi-agent evaluation: branches
// are read-only, so they can never write-conflict, and each branch gets its
// own tool-call budget, loop guard and 90s timeout so parallel calls do not
// disturb each other or the main turn's loop guard. Usage still lands on the
// main turn's meter (tokens, cost cap) once each branch returns.
package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/applog"
	"yy/internal/orchestrator"
	"yy/internal/tools"
)

const (
	// fanoutToolName is the tool the main agent calls to fan out read-only
	// research questions.
	fanoutToolName = "fanout"
	// fanoutMaxQuestions is how many questions one call may carry; the
	// branches run concurrently (one goroutine each, so at most three).
	fanoutMaxQuestions = 3
	// fanoutDefaultChars is the default report cap per question; the cap is
	// clamped to fanoutMinChars..researchMaxChars (200..8000).
	fanoutDefaultChars = 4000
	fanoutMinChars     = 200
	// fanoutTotalChars bounds the combined report bodies of one call; items
	// are kept in the order asked and later items are shortened (then
	// omitted) when the earlier ones already used the budget.
	fanoutTotalChars = 12000
	// fanoutBranchCalls is the tool-call budget of one branch: branches do
	// not spend the main turn's budget, but neither may a single branch spin
	// past twenty calls.
	fanoutBranchCalls = 20
)

// fanoutTimeout bounds one whole fanout call and fanoutItemTimeout one
// branch; variables so tests can shorten them.
var (
	fanoutTimeout     = 200 * time.Second
	fanoutItemTimeout = 90 * time.Second
)

// fanoutResult is one branch's outcome: the question and the research
// outcome it produced (the report or "Error: ..." text plus the envelope
// fields: status, evidence, usage, tools and timing).
type fanoutResult struct {
	question string
	out      researchOutcome
}

// fanoutTool is the main agent's fanout tool: it takes up to three
// self-contained questions and returns the numbered reports, or an "Error:
// ..." text the main agent can read and recover from.
func (a *app) fanoutTool() tool.Tool {
	return tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
		Name:        fanoutToolName,
		Description: "Run 1-3 independent research questions in parallel, each in its own read-only subagent context, and return their numbered reports together. Use when the questions do not depend on each other's answers; it cannot write files, run commands or ask the user.",
	}, func(ctx context.Context, in tools.FanoutInput) (string, error) {
		return a.fanout(ctx, in), nil
	}))
}

// fanout runs the questions in parallel and returns the assembled reports.
// Bad input (no questions, more than three) is an "Error: ..." result; a
// branch that fails is reported in its own item while the other branches
// still answer.
func (a *app) fanout(ctx context.Context, in tools.FanoutInput) string {
	var qs []string
	for _, q := range in.Questions {
		if s := strings.TrimSpace(q); s != "" {
			qs = append(qs, s)
		}
	}
	if len(qs) == 0 {
		return "Error: pass 1 to 3 independent, self-contained questions in questions."
	}
	if len(qs) > fanoutMaxQuestions {
		return fmt.Sprintf("Error: fanout takes at most %d questions (got %d); split the rest into another call.", fanoutMaxQuestions, len(qs))
	}
	maxChars := in.MaxCharsPer
	if maxChars <= 0 {
		maxChars = fanoutDefaultChars
	}
	if maxChars > researchMaxChars {
		maxChars = researchMaxChars
	}
	if maxChars < fanoutMinChars {
		maxChars = fanoutMinChars
	}
	parent := turnLimitsFrom(ctx)
	conv, turn := 0, 0
	if rc := runFrom(ctx); rc != nil {
		conv, turn = rc.conv, rc.turn
	}
	role := roleFor(a.cfgCopy(), orchestrator.RoleResearcher)
	outer, cancel := context.WithTimeout(ctx, fanoutTimeout)
	defer cancel()
	start := time.Now()
	// The fan-out is a parallel plan of one task contract per question: no
	// dependencies between the tasks, a tool-call budget, report cap and
	// deadline each, the researcher role's read-only tools, and the
	// research/report output schema. The scheduler runs them concurrently,
	// keeps every state change on the shared board and records the spans.
	parentID := fmt.Sprintf("fanout-turn-%d", turn)
	specs := make([]orchestrator.ResearchSpec, 0, len(qs))
	for i, q := range qs {
		specs = append(specs, orchestrator.ResearchSpec{
			ID:           fmt.Sprintf("q%d", i+1),
			Parent:       parentID,
			Objective:    q,
			Role:         role.Name,
			InputRefs:    []string{fmt.Sprintf("chat:%d", conv)},
			AllowedTools: append([]string(nil), role.Tools...),
			Budget: orchestrator.Budget{
				ToolCalls: fanoutBranchCalls,
				MaxChars:  maxChars,
				TimeoutMS: fanoutItemTimeout.Milliseconds(),
			},
			Deadline: start.Add(fanoutTimeout),
		})
	}
	plan := orchestrator.PlanFanout(parentID, specs)
	results := make([]fanoutResult, len(qs))
	exec := func(tctx context.Context, task orchestrator.Task) orchestrator.Result {
		i := fanoutTaskIndex(task.ID)
		if i < 0 || i >= len(results) {
			return orchestrator.Result{Status: "failed", Error: "unknown fanout task " + task.ID}
		}
		r := a.fanoutBranch(tctx, task.Objective, i+1, maxChars, parent, conv, role)
		results[i] = fanoutResult{question: task.Objective, out: r.out}
		return outcomeResult(r.out)
	}
	sum, _ := a.runPlan(outer, plan, exec, len(qs), orchestrator.PolicyContinue)
	// A branch the scheduler canceled before it started has no outcome yet;
	// give it the same "Error: ..." item a failed branch would have.
	for i := range results {
		if results[i].out.status == "" {
			entry := findTask(sum.Tasks, fmt.Sprintf("q%d", i+1))
			results[i] = fanoutResult{question: qs[i], out: unrunOutcome(entry)}
		}
	}
	ok := 0
	for _, r := range results {
		if r.out.status == "ok" {
			ok++
		}
	}
	elapsed := time.Since(start)
	env := fanoutEnvelope(results, ok, elapsed)
	applog.Printf("fanout (chat %d): %d questions, %d ok, %d failed in %s",
		conv, len(qs), ok, len(qs)-ok, elapsed.Round(time.Millisecond))
	return fanoutAssemble(results, fanoutTotalChars, env)
}

// fanoutTaskIndex turns a fan-out task id ("q1".."q3") into its zero-based
// index (-1 when the id is not one of them).
func fanoutTaskIndex(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "q"))
	if err != nil || !strings.HasPrefix(id, "q") || n < 1 {
		return -1
	}
	return n - 1
}

// fanoutEnvelope builds the top envelope of a fanout call: overall status
// (ok when every branch answered, partial when some did, failed when none
// did), the branch envelopes as items, their summed usage and tool calls,
// and the errors of the failed branches.
func fanoutEnvelope(results []fanoutResult, ok int, elapsed time.Duration) resultEnvelope {
	status := "ok"
	switch {
	case ok == 0:
		status = "failed"
	case ok < len(results):
		status = "partial"
	}
	env := resultEnvelope{
		Kind:      "fanout",
		Status:    status,
		ElapsedMS: elapsed.Milliseconds(),
		Items:     make([]resultEnvelope, 0, len(results)),
	}
	for i, r := range results {
		item := r.out.envelope("research")
		env.Items = append(env.Items, item)
		env.ToolCalls += item.ToolCalls
		env.Usage = addUsage(env.Usage, item.Usage)
		if r.out.status != "ok" {
			reason := r.out.errText
			if reason == "" {
				reason = r.out.status
			}
			env.Errors = append(env.Errors, fmt.Sprintf("question %d: %s", i+1, reason))
		}
	}
	return env
}

// fanoutBranch runs one question on its own branch: a branch context with its
// own timeout and its own turn limiter (budget and loop guard), then folds
// the branch's usage into the main turn's meter.
func (a *app) fanoutBranch(ctx context.Context, question string, item, maxChars int, parent *turnLimits, conv int, role orchestrator.Role) fanoutResult {
	branchCtx, cancel := context.WithTimeout(ctx, fanoutItemTimeout)
	defer cancel()
	// The task contract's tool-call budget (when present) sets the branch
	// limiter; the default keeps the branch at ten calls.
	budget := fanoutBranchCalls
	if task, ok := orchestrator.TaskFrom(ctx); ok && task.Budget.ToolCalls > 0 {
		budget = task.Budget.ToolCalls
	}
	lim := newTurnLimits(budget)
	branchCtx = withTurnLimits(branchCtx, lim)
	out := a.researchRun(branchCtx, question, researchOpts{maxChars: maxChars, timeout: fanoutItemTimeout, item: item, role: role})
	if parent != nil {
		parent.Absorb(lim, conv)
	}
	return fanoutResult{question: question, out: out}
}

// fanoutAssemble joins the branch results in the order asked behind the
// fanout envelope line: one header per item ("1) question — ok · 1.2s · tool
// calls: 3 · usage: …"), its evidence line when it read anything, then its
// report. Report bodies share totalChars in order; a later body that does not
// fit is shortened with the cut marker, then omitted. Failure items keep
// their whole "Error: ..." line so the main agent sees why a branch failed.
func fanoutAssemble(results []fanoutResult, totalChars int, env resultEnvelope) string {
	var b strings.Builder
	evidenceCount := 0
	for _, item := range env.Items {
		evidenceCount += len(item.Evidence)
	}
	ok := len(results) - len(env.Errors)
	fmt.Fprintf(&b, "[fanout] status: %s · %d question(s): %d ok, %d failed · tool calls: %d · evidence: %d · usage: %s · %s\n",
		env.Status, len(results), ok, len(env.Errors), env.ToolCalls, evidenceCount, usageText(env.Usage), shortElapsed(env.ElapsedMS))
	remaining := totalChars
	for i, r := range results {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		item := r.out.envelope("research")
		head := fmt.Sprintf("%d) %s — %s · %s · tool calls: %d · usage: %s",
			i+1, oneLineText(r.question, 120), item.Status,
			r.out.elapsed.Round(time.Millisecond), item.ToolCalls, usageText(item.Usage))
		if item.Truncated {
			head += " · truncated"
		}
		body := r.out.text
		switch {
		case item.Status != "ok":
			// Keep the failure text whole: it is short and explains the item.
		case remaining <= 0:
			body = "(omitted: the fanout total result limit was reached)"
		case utf8.RuneCountInString(body) > remaining:
			body = truncateReport(body, remaining)
		}
		b.WriteString(head)
		b.WriteString("\n")
		if line := evidenceLine(item.Evidence); line != "" {
			b.WriteString(line)
			b.WriteString("\n")
		}
		b.WriteString(body)
		remaining -= utf8.RuneCountInString(body)
		if remaining < 0 {
			remaining = 0
		}
	}
	return b.String()
}
