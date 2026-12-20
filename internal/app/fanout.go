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
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/applog"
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
	// past ten calls.
	fanoutBranchCalls = 10
)

// fanoutTimeout bounds one whole fanout call and fanoutItemTimeout one
// branch; variables so tests can shorten them.
var (
	fanoutTimeout     = 200 * time.Second
	fanoutItemTimeout = 90 * time.Second
)

// fanoutResult is one branch's outcome: the question, the report or "Error:
// ..." text, how long it took, how many tool calls it made inside its
// subagent and whether it answered (no Error prefix).
type fanoutResult struct {
	question string
	report   string
	elapsed  time.Duration
	calls    int
	ok       bool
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
	conv := 0
	if rc := runFrom(ctx); rc != nil {
		conv = rc.conv
	}
	outer, cancel := context.WithTimeout(ctx, fanoutTimeout)
	defer cancel()
	start := time.Now()
	results := make([]fanoutResult, len(qs))
	var wg sync.WaitGroup
	for i, q := range qs {
		wg.Add(1)
		go func(i int, q string) {
			defer wg.Done()
			results[i] = a.fanoutBranch(outer, q, i+1, maxChars, parent, conv)
		}(i, q)
	}
	wg.Wait()
	ok := 0
	for _, r := range results {
		if r.ok {
			ok++
		}
	}
	applog.Printf("fanout (chat %d): %d questions, %d ok, %d failed in %s",
		conv, len(qs), ok, len(qs)-ok, time.Since(start).Round(time.Millisecond))
	return fanoutAssemble(results, fanoutTotalChars)
}

// fanoutBranch runs one question on its own branch: a branch context with its
// own timeout and its own turn limiter (budget and loop guard), then folds
// the branch's usage into the main turn's meter.
func (a *app) fanoutBranch(ctx context.Context, question string, item, maxChars int, parent *turnLimits, conv int) fanoutResult {
	branchCtx, cancel := context.WithTimeout(ctx, fanoutItemTimeout)
	defer cancel()
	lim := newTurnLimits(fanoutBranchCalls)
	branchCtx = withTurnLimits(branchCtx, lim)
	start := time.Now()
	out := a.researchOne(branchCtx, question, researchOpts{maxChars: maxChars, timeout: fanoutItemTimeout, item: item})
	elapsed := time.Since(start)
	if parent != nil {
		parent.Absorb(lim, conv)
	}
	return fanoutResult{
		question: question,
		report:   out,
		elapsed:  elapsed,
		calls:    lim.Calls(),
		ok:       !strings.HasPrefix(out, "Error:"),
	}
}

// fanoutAssemble joins the branch results in the order asked: one header
// ("1) question — 1.2s, 3 tool call(s)") and the report under it. Report
// bodies share totalChars in order; a later body that does not fit is
// shortened with the cut marker, then omitted. Failure items keep their
// whole "Error: ..." line so the main agent sees why a branch failed.
func fanoutAssemble(results []fanoutResult, totalChars int) string {
	var b strings.Builder
	remaining := totalChars
	for i, r := range results {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		head := fmt.Sprintf("%d) %s — %s", i+1, oneLineText(r.question, 120), r.elapsed.Round(time.Millisecond))
		if r.calls > 0 {
			head += fmt.Sprintf(", %d tool call(s)", r.calls)
		}
		body := r.report
		switch {
		case !r.ok:
			// Keep the failure text whole: it is short and explains the item.
		case remaining <= 0:
			body = "(omitted: the fanout total result limit was reached)"
		case utf8.RuneCountInString(body) > remaining:
			body = truncateReport(body, remaining)
		}
		b.WriteString(head)
		b.WriteString("\n")
		b.WriteString(body)
		remaining -= utf8.RuneCountInString(body)
		if remaining < 0 {
			remaining = 0
		}
	}
	return b.String()
}
