package app

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/models"
)

// DefaultToolCallsPerTurn is how many tool calls one user turn may execute
// before the harness stops them and tells the model to answer with what it
// has. A turn that keeps calling tools is the main way a chat burns tokens.
const DefaultToolCallsPerTurn = 30

const (
	// maxSameResults is how many times the same call may return the same
	// result before the loop guard warns the model, and the next attempt is
	// stopped. Screenshot tools are exempt from the success check: their text
	// result is the same every time while the picture changes.
	maxSameResults = 3
	// warnCallInputTokens and warnTurnInputTokens are the token counts at
	// which yy.log gets a warning, so a runaway context shows up afterwards.
	warnCallInputTokens = 100_000
	warnTurnInputTokens = 200_000
)

const (
	toolBudgetNote = "The tool budget for this turn is used up (%d calls). Stop calling tools and answer the user with the progress so far."
	loopGuardNote  = "\n[harness] this exact call already returned the same result %d times; stop repeating it and answer the user with what you know."
	loopGuardStop  = "Stopped: this exact call already returned the same result %d times. Do not call it again; answer the user with the progress so far."
)

// turnLimits is one user turn's tool guard and usage meter. It lives in the
// run's context, so the function middleware sees it while the model calls
// tools, and runCore feeds it each model call's usage.
type turnLimits struct {
	mu      sync.Mutex
	budget  int
	calls   int
	blocked int

	lastSig    string
	lastResult string
	repeats    int

	usageCalls  int
	inputTokens int64
	warnedTurn  bool

	// prices costs each call; costCap (micro-dollars, 0 = no cap) stops the
	// run through onCostCap when one turn spends more than that.
	prices     models.Table
	costMicros int64
	costCap    int64
	onCostCap  func()
	costCapped bool
}

func newTurnLimits(budget int) *turnLimits {
	if budget <= 0 {
		budget = DefaultToolCallsPerTurn
	}
	return &turnLimits{budget: budget, prices: models.Load()}
}

// limitsKey carries the turn's guard through the run context.
type limitsKey struct{}

func withTurnLimits(ctx context.Context, l *turnLimits) context.Context {
	return context.WithValue(ctx, limitsKey{}, l)
}

// turnLimitsFrom returns the guard of the turn the run belongs to.
func turnLimitsFrom(ctx context.Context) *turnLimits {
	l, _ := ctx.Value(limitsKey{}).(*turnLimits)
	return l
}

// limitsMiddleware enforces the per-turn tool budget and the loop guard around
// a tool call. It is a function hook, so it runs only for a call that is about
// to execute (after any approval), and it can replace the call's result and
// set Terminate to stop the tool loop.
func (a *app) limitsMiddleware() agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		lim := turnLimitsFrom(ctx)
		if lim == nil || inv == nil || inv.Function == nil {
			return next(ctx)
		}
		name := inv.Function.Name()
		sig := name + "\x00" + strings.TrimSpace(inv.Arguments)
		if msg, stop := lim.begin(sig); msg != "" {
			if stop {
				inv.Terminate = true
			}
			return msg, nil
		}
		res, err := next(ctx)
		text := toolResultText(res, err)
		note, stop := lim.finish(sig, text, !shotTool(name) || isFailure(text))
		if stop {
			inv.Terminate = true
		}
		if note != "" && err == nil {
			if s, ok := res.(string); ok {
				return s + note, nil
			}
		}
		return res, err
	}}
}

// begin counts a call about to run. It returns the message to hand the model
// instead of running the call when the turn is over budget or spinning; stop
// asks the middleware to end the tool loop after this call.
func (l *turnLimits) begin(sig string) (msg string, stop bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.calls >= l.budget {
		l.blocked++
		// The first over-budget call returns the note so the model can answer
		// in words; a second one stops the loop.
		return fmt.Sprintf(toolBudgetNote, l.budget), l.blocked >= 2
	}
	if sig == l.lastSig && l.repeats >= maxSameResults {
		return fmt.Sprintf(loopGuardStop, maxSameResults), true
	}
	l.calls++
	return "", false
}

// finish watches a call's result for the repeated-failure / repeated-result
// pattern. On the third identical result it returns a note to append to the
// result, giving the model one chance to stop before the next attempt is
// blocked.
func (l *turnLimits) finish(sig, result string, guardable bool) (note string, stop bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !guardable {
		l.lastSig, l.lastResult, l.repeats = "", "", 0
		return "", false
	}
	if sig == l.lastSig && result == l.lastResult {
		l.repeats++
	} else {
		l.lastSig, l.lastResult, l.repeats = sig, result, 1
	}
	if l.repeats == maxSameResults {
		return fmt.Sprintf(loopGuardNote, maxSameResults), false
	}
	return "", false
}

// SetCostCap sets the turn's cost cap and the callback that stops the run
// when the cap is crossed: the runtime kernel calls it once the run's cancel
// is known.
func (l *turnLimits) SetCostCap(micros int64, onCap func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.costCap = micros
	l.onCostCap = onCap
}

// ObserveUsage logs one model call's token use and warns when a call or the
// turn is getting expensive. The log never holds prompts or message text.
func (l *turnLimits) ObserveUsage(u message.UsageDetails, conv int, model string) {
	if u.InputTokenCount == 0 && u.OutputTokenCount == 0 && u.TotalTokenCount == 0 && u.CachedInputTokenCount == 0 {
		return
	}
	l.mu.Lock()
	l.usageCalls++
	n := l.usageCalls
	l.inputTokens += u.InputTokenCount
	total := l.inputTokens
	warnTurn := !l.warnedTurn && total >= warnTurnInputTokens
	if warnTurn {
		l.warnedTurn = true
	}
	capHit := false
	if l.prices != nil {
		if micro, ok := l.prices.CostMicros(model, u.InputTokenCount, u.CachedInputTokenCount, u.OutputTokenCount); ok {
			l.costMicros += micro
			if l.costCap > 0 && l.costMicros > l.costCap && !l.costCapped {
				l.costCapped = true
				capHit = true
			}
		}
	}
	spent, capMicros := l.costMicros, l.costCap
	stop := l.onCostCap
	l.mu.Unlock()
	applog.Printf("model call %d (chat %d, model %s): in %d (cached %d) out %d", n, conv, model, u.InputTokenCount, u.CachedInputTokenCount, u.OutputTokenCount)
	if u.InputTokenCount >= warnCallInputTokens {
		applog.Printf("warning: model call %d (chat %d) sent %d input tokens; trim history or lower the context", n, conv, u.InputTokenCount)
	}
	if warnTurn {
		applog.Printf("warning: chat %d turn used %d input tokens over %d model calls", conv, total, n)
	}
	if capHit {
		applog.Printf("warning: chat %d turn spent %s, over the cost cap %s; stopping", conv, fmtUsageCost(spent), fmtUsageCost(capMicros))
		if stop != nil {
			stop()
		}
	}
}

// CostExceeded reports whether the turn spent more than its cost cap.
func (l *turnLimits) CostExceeded() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.costCapped
}

// CostSpent returns the turn's cost so far and its cap, in micro-dollars.
func (l *turnLimits) CostSpent() (spent, capMicros int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.costMicros, l.costCap
}

// toolResultText is a tool result as the model would read it, for the loop guard.
func toolResultText(res any, err error) string {
	if err != nil {
		return "Error: " + err.Error()
	}
	switch v := res.(type) {
	case string:
		return v
	case *message.FunctionResultContent:
		if v != nil {
			return fmt.Sprint(v.Result)
		}
	case fmt.Stringer:
		return v.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
	return ""
}

// isFailure reports whether a tool result is an error text, the case the loop
// guard watches even for screenshot tools.
func isFailure(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "Error:") || strings.HasPrefix(t, "Error ")
}

// shotTool reports whether the tool's success result is just a line of text
// whose real output is an image, so identical results are not a loop.
func shotTool(name string) bool {
	return name == "desktop_screenshot" || name == "browser_screenshot"
}
