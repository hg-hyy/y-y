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
// A long task often needs more calls than a short one; the settings offer
// 30, 60, 120 or no limit, and the turn's reply offers Continue when it
// runs out.
const DefaultToolCallsPerTurn = 60

const (
	// maxSameResults is how many times the same call may return the same
	// result within loopWindow completed calls before the next attempt is
	// stopped: the second identical result carries a warning note, the third
	// occurrence is blocked. Screenshot tools are exempt from the success
	// check: their text result is the same every time while the picture
	// changes.
	maxSameResults = 3
	// loopWindow is how many of the newest completed calls the loop guard
	// looks at. A signature repeated maxSameResults times within the window
	// with the same result is a loop even when other calls sit between the
	// repeats (A, B, A, B, A, B), which a run of consecutive repeats misses.
	loopWindow = 6
	// warnCallInputTokens and warnTurnInputTokens are the token counts at
	// which yy.log gets a warning, so a runaway context shows up afterwards.
	warnCallInputTokens = 100_000
	warnTurnInputTokens = 200_000
)

const (
	loopGuardNote = "\n[harness] this exact call already returned the same result %d times; stop repeating it and answer the user with what you know."
	loopGuardStop = "Stopped: this exact call already returned the same result %d times. Do not call it again; answer the user with the progress so far."
)

// turnLimits is one user turn's tool guard and usage meter. It lives in the
// run's context, so the function middleware sees it while the model calls
// tools, and runCore feeds it each model call's usage.
type turnLimits struct {
	mu      sync.Mutex
	budget  int
	calls   int
	blocked int

	// recent holds the last loopWindow completed guardable calls, oldest
	// first: the loop guard counts how often a signature repeated inside it.
	recent []recentCall
	// toolStopped is set once the harness ends the tool loop (budget used up
	// or a repeated call blocked), so the core does not ask the model again.
	toolStopped bool
	// budgetStopped is set once a call was refused for the turn's tool
	// budget, so the turn can say it ran out and offer Continue; the loop
	// guard and the cost cap leave it clear.
	budgetStopped bool
	// budgetWarned is set once the model has been told the turn is at
	// toolBudgetWarnPercent of its budget, so the wrap-up note is said once.
	budgetWarned bool

	usageCalls   int
	inputTokens  int64
	cachedTokens int64
	outputTokens int64
	warnedTurn   bool
	// lastInput is the latest model call's input tokens and window is the
	// model's context window in tokens (0 when unknown); their ratio is the
	// context pressure that shrinks the effective tool budget.
	lastInput int64
	window    int

	// reqHost, reqPrefix, reqPrefixLen and reqMsgs describe the request of the
	// model call being answered (set by requestInfoMiddleware before the call):
	// the endpoint host, the first message's fingerprint and byte length, and
	// the message count.
	reqHost      string
	reqPrefix    string
	reqPrefixLen int
	reqMsgs      int

	// prices costs each call; costCap (micro-dollars, 0 = no cap) stops the
	// run through onCostCap when one turn spends more than that.
	prices     models.Table
	costMicros int64
	costCap    int64
	onCostCap  func()
	costCapped bool
	// warnedPrice is set once the log has said that this turn's model has no
	// price, so a priced-table gap is visible instead of a silent no-op cap.
	warnedPrice bool

	// modelMS and toolMS are the time this turn spent in model calls and in
	// tool calls so far; lastConv and lastModel are the latest call's chat
	// and model, for the call's duration log line.
	modelMS   int64
	toolMS    int64
	lastConv  int
	lastModel string
}

// newTurnLimits makes the guard of a turn: budget is the tool call cap, a
// negative value for no cap, and zero for DefaultToolCallsPerTurn.
func newTurnLimits(budget int) *turnLimits {
	if budget == 0 {
		budget = DefaultToolCallsPerTurn
	}
	return &turnLimits{budget: budget, prices: models.Load()}
}

// recentCall is one completed tool call the loop guard remembers: its
// signature (tool name and arguments) and the result text it returned.
type recentCall struct {
	sig    string
	result string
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
	if eff := l.budgetLocked(); eff >= 0 && l.calls >= eff {
		l.blocked++
		l.budgetStopped = true
		// The first over-budget call returns the note so the model can answer
		// in words; a second one stops the loop.
		if l.blocked >= 2 {
			l.toolStopped = true
		}
		return fmt.Sprintf(toolBudgetNote, eff), l.blocked >= 2
	}
	if n, same := l.sameResultStreakLocked(sig); same && n+1 >= maxSameResults {
		l.toolStopped = true
		return fmt.Sprintf(loopGuardStop, maxSameResults), true
	}
	l.calls++
	return "", false
}

// sameResultStreakLocked counts the completed calls in the window with this
// signature and reports whether they all returned one identical result: the
// next attempt could only repeat that result, so it is a loop. Calls whose
// result keeps changing (a file the model is editing between reads) are not.
func (l *turnLimits) sameResultStreakLocked(sig string) (int, bool) {
	n := 0
	first := ""
	for _, e := range l.recent {
		if e.sig != sig {
			continue
		}
		if n == 0 {
			first = e.result
		} else if e.result != first {
			return n, false
		}
		n++
	}
	return n, true
}

// finish watches a call's result for the repeated-failure / repeated-result
// pattern: the call joins the window, and when the same signature has now
// returned the same result maxSameResults-1 times the model gets a warning
// note before the next attempt is blocked. Once the turn passes
// toolBudgetWarnPercent of its effective budget the result also carries the
// wrap-up note, so the model starts finishing before the hard stop.
func (l *turnLimits) finish(sig, result string, guardable bool) (note string, stop bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	warn := l.budgetWarnLocked()
	if !guardable {
		l.recent = nil
		return warn, false
	}
	l.recent = append(l.recent, recentCall{sig: sig, result: result})
	if len(l.recent) > loopWindow {
		l.recent = l.recent[len(l.recent)-loopWindow:]
	}
	n := 0
	for _, e := range l.recent {
		if e.sig == sig && e.result == result {
			n++
		}
	}
	if n == maxSameResults-1 {
		note = fmt.Sprintf(loopGuardNote, n)
	}
	return note + warn, false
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

// NoteRequest records the request diagnostics for the next call's usage line.
func (l *turnLimits) NoteRequest(host, prefix string, prefixLen, msgs int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reqHost, l.reqPrefix, l.reqPrefixLen, l.reqMsgs = host, prefix, prefixLen, msgs
}

// TurnUsage returns this turn's own token totals so far (input, cached input,
// output), so the turn-done line reports the turn rather than the chat.
func (l *turnLimits) TurnUsage() (in, cached, out int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inputTokens, l.cachedTokens, l.outputTokens
}

// modelCallLog formats one model call's log line: the token counts with the
// cached share, then the request diagnostics (endpoint host, message count,
// first-message fingerprint and byte length).
func modelCallLog(n, conv int, model, host string, u message.UsageDetails, msgs int, prefix string, prefixLen int) string {
	s := fmt.Sprintf("model call %d (chat %d, model %s", n, conv, model)
	if host != "" {
		s += ", host " + host
	}
	s += fmt.Sprintf("): in %d (cached %d) out %d", u.InputTokenCount, u.CachedInputTokenCount, u.OutputTokenCount)
	if msgs > 0 || prefix != "" {
		s += fmt.Sprintf("; request %d msgs, prefix %s (%d bytes)", msgs, prefix, prefixLen)
	}
	return s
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
	l.lastConv, l.lastModel = conv, model
	l.inputTokens += u.InputTokenCount
	l.cachedTokens += u.CachedInputTokenCount
	l.outputTokens += u.OutputTokenCount
	l.lastInput = u.InputTokenCount
	if l.prices != nil {
		if w := l.prices.ContextWindow(model); w > 0 {
			l.window = w
		}
	}
	total := l.inputTokens
	warnTurn := !l.warnedTurn && total >= warnTurnInputTokens
	if warnTurn {
		l.warnedTurn = true
	}
	capHit := false
	warnPrice := ""
	if l.prices != nil {
		if micro, ok := l.prices.CostMicros(model, u.InputTokenCount, u.CachedInputTokenCount, u.OutputTokenCount); ok {
			l.costMicros += micro
			if l.costCap > 0 && l.costMicros > l.costCap && !l.costCapped {
				l.costCapped = true
				capHit = true
			}
		} else if !l.warnedPrice {
			l.warnedPrice = true
			warnPrice = model
		}
	}
	spent, capMicros := l.costMicros, l.costCap
	stop := l.onCostCap
	host, prefix, prefixLen, msgs := l.reqHost, l.reqPrefix, l.reqPrefixLen, l.reqMsgs
	l.mu.Unlock()
	applog.Printf("%s", modelCallLog(n, conv, model, host, u, msgs, prefix, prefixLen))
	if warnPrice != "" {
		applog.Printf("warning: model %s has no price; its cost is unknown and the cost cap cannot trigger (add it to ~/.yy/models.json)", warnPrice)
	}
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

// Usage returns a copy of the limiter's usage counters so far (model calls,
// input and output tokens, cost in micro-dollars). A subagent takes a copy
// before and after its run and reports the difference in its envelope.
func (l *turnLimits) Usage() envelopeUsage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return envelopeUsage{
		ModelCalls:   l.usageCalls,
		InputTokens:  l.inputTokens,
		OutputTokens: l.outputTokens,
		CostMicros:   l.costMicros,
	}
}

// Absorb folds another limiter's recorded usage (a fan-out branch's) into
// this turn's totals: tokens, cost, the turn token warning and the cost cap
// check. Branches run under their own limiter so their call budget and loop
// guard stay separate, while the turn still pays for them.
func (l *turnLimits) Absorb(other *turnLimits, conv int) {
	if other == nil || l == other {
		return
	}
	other.mu.Lock()
	calls, in, cached, out, cost := other.usageCalls, other.inputTokens, other.cachedTokens, other.outputTokens, other.costMicros
	other.mu.Unlock()
	if calls == 0 && in == 0 && out == 0 && cost == 0 {
		return
	}
	l.mu.Lock()
	l.usageCalls += calls
	n := l.usageCalls
	l.inputTokens += in
	l.cachedTokens += cached
	l.outputTokens += out
	total := l.inputTokens
	warnTurn := !l.warnedTurn && total >= warnTurnInputTokens
	if warnTurn {
		l.warnedTurn = true
	}
	l.costMicros += cost
	capHit := false
	if l.costCap > 0 && l.costMicros > l.costCap && !l.costCapped {
		l.costCapped = true
		capHit = true
	}
	spent, capMicros := l.costMicros, l.costCap
	stop := l.onCostCap
	l.mu.Unlock()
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

// ToolLoopStopped reports whether the harness ended this turn's tool loop
// (tool budget used up or a repeated call blocked).
func (l *turnLimits) ToolLoopStopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.toolStopped
}

// BudgetExhausted reports whether a tool call was refused because the turn
// ran out of its tool budget; the loop guard and the cost cap leave it
// false.
func (l *turnLimits) BudgetExhausted() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.budgetStopped
}

// EffectiveBudget is the tool budget the next call is checked against: the
// configured base, shrunk under context or cost pressure; negative when the
// turn has no cap.
func (l *turnLimits) EffectiveBudget() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.budgetLocked()
}

// setLimiter records the guard of the turn's run in flight, so the meter
// under the activity strip can show the tool calls used of the budget.
func (t *turn) setLimiter(l *turnLimits) { t.lim.Store(l) }

// toolMeter returns how many tool calls the turn has used and its effective
// budget (-1 when unlimited); ok is false before a run has started.
func (t *turn) toolMeter() (used, budget int, ok bool) {
	l := t.lim.Load()
	if l == nil {
		return 0, 0, false
	}
	return l.Calls(), l.EffectiveBudget(), true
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
