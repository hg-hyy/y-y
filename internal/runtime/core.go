// The turn core: one prompt through the agent on a chat's transcript. It
// binds the history, runs the hooks, compacts when enabled, streams through
// a Sink, answers approval requests with an Approver, and ends the turn. The
// window and the headless entry both go through it; everything the app owns
// (config, model, workspace, stats, UI) comes in through Core's callbacks.

package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/openai/openai-go/v3"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/hooks"
	"yy/internal/policy"
	"yy/internal/resilience"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/transcript"
)

// Approver answers a tool-approval request: the window shows its dialog, the
// headless entry decides from its mode.
type Approver func(context.Context, approval.Call) approval.Answer

// Sink receives what a run streams: its text (cumulative), a reset of the
// text, and the steps of its tool calls. Headless runs pass a Sink with nil
// callbacks.
type Sink interface {
	Text(full string)
	ResetText()
	Step(callID, lead, strong, tail string)
	EndStep(callID string)
}

// DetailSink is the optional extension of Sink a window implements so a turn
// can show the model's reasoning and the arguments and answer of each tool
// call when the person asks to see them. A Sink that does not implement it
// simply does not get these calls.
type DetailSink interface {
	Think(full string)
	ResetThink()
	StepCall(callID, name, args string)
	StepResult(callID, result string)
}

// resultText turns a tool result value into the text shown for it.
func resultText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		if b, err := json.Marshal(x); err == nil {
			return string(b)
		}
		return fmt.Sprint(x)
	}
}

// TurnLimits is one user turn's tool guard and usage meter, as the core sees
// it: the app makes it (with the configured tool budget and price table),
// attaches it to the run's context for the limits middleware, and the core
// feeds it each model call's usage.
type TurnLimits interface {
	SetCostCap(micros int64, onCap func())
	ObserveUsage(u message.UsageDetails, conv int, model string)
	CostExceeded() bool
	CostSpent() (spent, capMicros int64)
}

// Core is one run's wiring: what the app hands the turn core so it can run a
// prompt without importing the app, the views or the window state. Only the
// fields the run needs are set.
type Core struct {
	Model         string
	CompactionOn  bool
	CostCapMicros int64
	// WallClock, when positive, is the most one turn may run; the run's
	// context gets a deadline and hitting it stops the turn like the cost
	// cap, keeping the work so far with a note of what was done and left.
	WallClock time.Duration
	// Prepare returns the agent and the chat's session, making them when
	// needed, and binds the transcript provider to the session.
	Prepare func(ctx context.Context) (*agent.Agent, *agent.Session, error)
	// Workspace returns the folder the run works in and its sandbox mode.
	Workspace func(ctx context.Context) (root string, mode sandbox.Mode)
	// Hooks returns the lifecycle runner for the run's folder and sandbox
	// mode.
	Hooks          func(ctx context.Context, root string, mode sandbox.Mode) hooks.Runner
	TakeSnapshot   func(ctx context.Context, root string)
	Compact        func(ctx context.Context, store *transcript.Store, force bool) (compact.Result, error)
	CompactFailed  func()
	Instructions   func(transcriptPath string) string
	Mode           func() approval.Mode
	OnRedline      func(ctx context.Context, call approval.Call, p *policy.Prohibition)
	OnRuleRefusal  func(ctx context.Context, call approval.Call, reason string)
	RecordStats    func(store *transcript.Store, before transcript.Meta, outcome TurnOutcome, elapsed time.Duration, toolCalls int, hasProject bool)
	ResetToolGroup func(conv int)
	// Project is the chat's project folder, "" when it has none; HasRunContext
	// says a run context named it, so the path rules see the project.
	Project       string
	HasRunContext bool
	// Limits makes the turn's guard and attaches it to the run's context.
	Limits func(ctx context.Context) (context.Context, TurnLimits)
	// UserMessage builds one message from the model; withAtts includes the
	// turn's attachments.
	UserMessage func(prompt string, withAtts bool) *message.Message
	// Recover, when set, returns a harness note put before the user's
	// message when the previous turn was interrupted before it finished (it
	// names the tool calls that already completed); empty when there is
	// nothing to recover.
	Recover func(ctx context.Context, store *transcript.Store) string
	// Plan, when set, names the plan the turn starts under for the
	// turn_start journal line; empty when there is none.
	Plan func(ctx context.Context) string
	// Describe names a tool call for its step line in the chat.
	Describe func(name, args string) (lead, strong, tail string)
	Approver Approver
}

// turnGoal is the goal line a turn_start journal event carries: the first
// line of the user's prompt, trimmed to 200 runes. A leading <context> block
// the app puts in front of the prompt is skipped, so the goal names what the
// person asked rather than the injected context.
func turnGoal(prompt string) string {
	line := strings.TrimSpace(prompt)
	for strings.HasPrefix(line, "<context>") {
		i := strings.Index(line, "</context>")
		if i < 0 {
			break
		}
		line = strings.TrimSpace(line[i+len("</context>"):])
	}
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if r := []rune(line); len(r) > 200 {
		line = string(r[:200]) + "…"
	}
	return line
}

// stoppedTurnNote is the harness line a stopped turn leaves at the end of the
// transcript, so the model knows the turn was interrupted rather than done.
const stoppedTurnNote = "[harness] the user stopped this turn before it finished. The messages above are what they asked and what had already been done; continue from them if the next message refers to this task."

type nopSink struct{}

func (nopSink) Text(string)                         {}
func (nopSink) ResetText()                          {}
func (nopSink) Step(string, string, string, string) {}
func (nopSink) EndStep(string)                      {}

// Run runs one prompt through the agent on a chat's transcript: it binds the
// history, runs the hooks, compacts when enabled, streams through sink,
// answers approval requests with the Approver, and ends the turn.
func (c *Core) Run(ctx context.Context, store *transcript.Store, conv int, prompt string, began time.Time, sink Sink) error {
	if store == nil {
		return fmt.Errorf("this chat has no transcript folder to keep its memory in")
	}
	if sink == nil {
		sink = nopSink{}
	}
	metaBefore := store.MetaCopy()
	hasProject := c.HasRunContext && c.Project != ""
	// The MCP group unlocked last turn does not carry over: every turn asks
	// for the group it needs.
	if c.ResetToolGroup != nil {
		c.ResetToolGroup(conv)
	}
	ag, sess, err := c.Prepare(ctx)
	if err != nil {
		return err
	}
	// A turn that starts after one was interrupted (the state index is
	// still open) gets a harness note before the user's message naming the
	// tool calls that already completed, so it continues instead of
	// starting over. The note is built before turn_start resets the state.
	first := make([]*message.Message, 0, 2)
	if c.Recover != nil {
		if note := strings.TrimSpace(c.Recover(ctx, store)); note != "" {
			first = append(first, c.UserMessage(note, false))
		}
	}
	first = append(first, c.UserMessage(prompt, true))
	// The journal records the turn's start (goal and plan) and the state
	// index opens the turn; each tool result appends a tool event, and
	// turn_end closes it.
	plan := ""
	if c.Plan != nil {
		plan = c.Plan(ctx)
	}
	_ = session.AppendEvent(store.Dir(), session.Event{
		Type: "turn_start", Turn: store.MetaCopy().Turn + 1, Goal: turnGoal(prompt), Plan: plan,
	})
	root, mode := c.Workspace(ctx)
	runner := c.Hooks(ctx, root, mode)
	// The approval layer reads the workspace and sandbox mode from ctx, so
	// the path rules judge a call's path in this run's folder.
	ctx = sandbox.WithWorkspace(ctx, root, mode)
	if c.HasRunContext {
		ctx = sandbox.WithProject(ctx, c.Project)
	}
	// A copy of the workspace before the turn, so /undo also takes back what
	// a shell command changed.
	if c.TakeSnapshot != nil {
		c.TakeSnapshot(ctx, root)
	}
	if store.Empty() {
		runner.Fire(ctx, hooks.EventSessionStart, root, "YY_SESSION="+store.Dir())
	}
	// The fallback summary runs before the model call when the history has
	// outgrown the model's window; it is off unless the config enables it. A
	// failure is logged and the turn goes on with the history as it is.
	if c.CompactionOn {
		runner.Fire(ctx, hooks.EventPreCompact, root, "YY_COMPACT=auto")
		if res, err := c.Compact(ctx, store, false); err != nil {
			applog.Printf("automatic compaction failed (chat %d, model %s): %v", conv, c.Model, err)
			if c.CompactFailed != nil {
				c.CompactFailed()
			}
		} else if res.Compacted {
			applog.Printf("automatic compaction (chat %d): %d -> %d items, %d -> %d tokens", conv,
				res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens)
		}
	}
	opts := []agent.Option{
		agent.WithSession(sess),
		agent.Stream(true),
		agent.WithInstructions(c.Instructions(store.Path())),
	}
	bridge := &approval.Bridge{Mode: c.Mode, Ask: c.Approver, OnRefusal: c.OnRedline, OnRuleRefusal: c.OnRuleRefusal}
	if led, lerr := resilience.OpenLedger(filepath.Join(store.Dir(), "sideeffects.jsonl")); lerr != nil {
		applog.Printf("side-effect ledger for chat %d unavailable: %v", conv, lerr)
	} else {
		defer led.Close()
		ctx = resilience.WithLedger(ctx, led)
	}
	ctx, lim := c.Limits(ctx)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	if c.WallClock > 0 {
		var cancelClock context.CancelFunc
		runCtx, cancelClock = context.WithDeadline(runCtx, time.Now().Add(c.WallClock))
		defer cancelClock()
	}
	lim.SetCostCap(c.CostCapMicros, cancelRun)
	finish := ""
	toolCalls := 0
	var called []string
	var full strings.Builder
	var think strings.Builder
	ds, _ := sink.(DetailSink)
	onUpdate := func(update *agent.ResponseUpdate) {
		if update.FinishReason != "" {
			finish = update.FinishReason
		}
		lim.ObserveUsage(update.Usage(), conv, c.Model)
		reasoned := false
		for _, ct := range update.Contents {
			switch ct := ct.(type) {
			case *message.TextReasoningContent:
				if ct.Text == "" {
					continue
				}
				reasoned = true
				think.WriteString(ct.Text)
				if ds != nil {
					ds.Think(think.String())
				}
			case *message.TextContent:
				if ct.Text == "" {
					continue
				}
				full.WriteString(ct.Text)
				sink.Text(full.String())
			case *message.FunctionCallContent:
				toolCalls++
				if len(called) < 16 {
					called = append(called, ct.Name)
				}
				lead, strong, tail := "", ct.Name, ""
				if c.Describe != nil {
					lead, strong, tail = c.Describe(ct.Name, ct.Arguments)
				}
				sink.Step(ct.CallID, lead, strong, tail)
				if ds != nil {
					ds.StepCall(ct.CallID, ct.Name, ct.Arguments)
				}
			case *message.FunctionResultContent:
				sink.EndStep(ct.CallID)
				if ds != nil {
					ds.StepResult(ct.CallID, resultText(ct.Result))
				}
			}
		}
		// Chat Completions providers that reason put the text in a delta
		// field the framework does not map; read it from the raw chunk when
		// the contents carried no reasoning of their own.
		if !reasoned {
			if delta := chatReasoningDelta(update.RawRepresentation); delta != "" {
				think.WriteString(delta)
				if ds != nil {
					ds.Think(think.String())
				}
			}
		}
	}
	run := func(msgs []*message.Message) error {
		finish = ""
		return bridge.Run(runCtx, ag, opts, msgs, onUpdate)
	}
	// A retry starts the answer over: the text and the reasoning of the
	// failed attempt are dropped with it.
	reset := func() {
		full.Reset()
		sink.ResetText()
		think.Reset()
		if ds != nil {
			ds.ResetThink()
		}
	}
	err = run(first)
	if err != nil && ctx.Err() == nil && !lim.CostExceeded() && c.CompactionOn && isContextOverflow(err) {
		// The model refused the request as too long: summarize older history
		// now (even below the threshold, which may produce an extra model
		// call) and send the same turn again.
		applog.Printf("context overflow (chat %d, model %s): forcing compaction and retrying", conv, c.Model)
		runner.Fire(ctx, hooks.EventPreCompact, root, "YY_COMPACT=overflow")
		res, cerr := c.Compact(ctx, store, true)
		if cerr != nil {
			applog.Printf("forced compaction failed (chat %d): %v", conv, cerr)
			if c.CompactFailed != nil {
				c.CompactFailed()
			}
		} else if res.Compacted {
			reset()
			err = run(first)
		}
	}
	if err != nil && store.PendingEdit() && ctx.Err() == nil && !lim.CostExceeded() {
		// The model edited its transcript and the API refused it: put the
		// last accepted transcript back, say so, and try the same messages
		// once more.
		reason, detail := rejectionReason(err)
		if store.Revert(reason, detail) {
			applog.Printf("transcript edit rejected (%s): reverted and retrying", reason)
			retry := store.RetryMessages()
			reset()
			err = run(retry)
		}
	}
	// A reply cut off by the output token limit is asked to continue once,
	// from where it stopped, so a half-finished answer is not left as if it
	// were complete.
	if err == nil && ctx.Err() == nil && finish == "length" && !lim.CostExceeded() {
		applog.Printf("model output hit the token limit (chat %d, model %s): asking it to continue once", conv, c.Model)
		if cerr := run([]*message.Message{c.UserMessage(ContinueTurnNote, false)}); cerr != nil {
			applog.Printf("continuation after truncation failed (chat %d): %v", conv, cerr)
			err = cerr
		}
	}
	if err != nil && c.WallClock > 0 && ctx.Err() == nil && errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		// The turn ran out of wall-clock time: stop it like the cost cap,
		// keep the work so far, and say what was done and what was left.
		note := fmt.Sprintf(WallClockNote, c.WallClock, toolCalls, lastToolNote(called))
		store.StopTurn(prompt, note, repairTurn)
		turnNo := store.MetaCopy().Turn + 1
		applog.Printf("turn stopped by the wall-clock limit (chat %d, model %s): %s, %d tool calls", conv, c.Model, c.WallClock, toolCalls)
		_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo, Text: string(OutcomeTimedOut)})
		c.RecordStats(store, metaBefore, OutcomeTimedOut, time.Since(began), toolCalls, hasProject)
		return fmt.Errorf("turn time limit reached: this turn ran %s with %d tool calls and was stopped; the work so far is kept. Raise tools.max_turn_seconds in config.json to allow more.",
			c.WallClock, toolCalls)
	}
	if lim.CostExceeded() {
		// The turn spent more than its cost cap: stop, keep what was done,
		// and say so in the turn and the transcript.
		spent, capMicros := lim.CostSpent()
		store.StopTurn(prompt, fmt.Sprintf(CostCapNote, FormatUsageCost(spent), FormatUsageCost(capMicros)), repairTurn)
		turnNo := store.MetaCopy().Turn + 1
		applog.Printf("turn stopped by the cost cap (chat %d, model %s): spent %s of %s", conv, c.Model, FormatUsageCost(spent), FormatUsageCost(capMicros))
		_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo, Text: string(OutcomeCostCapped)})
		c.RecordStats(store, metaBefore, OutcomeCostCapped, time.Since(began), toolCalls, hasProject)
		return fmt.Errorf("cost cap reached: this turn spent %s of the %s limit; stopped and kept the work so far. Raise cost.max_per_turn_usd in config.json to allow more.",
			FormatUsageCost(spent), FormatUsageCost(capMicros))
	}
	if err != nil {
		if ctx.Err() != nil {
			// The user stopped the turn: keep what they asked and what had
			// been done, so the next message still knows about this task.
			store.StopTurn(prompt, stoppedTurnNote, repairTurn)
			applog.Printf("turn stopped (chat %d, model %s): kept the turn's progress", conv, c.Model)
			_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: store.MetaCopy().Turn + 1, Text: string(OutcomeStopped)})
			c.RecordStats(store, metaBefore, OutcomeStopped, time.Since(began), toolCalls, hasProject)
		} else {
			store.DiscardTurn()
			applog.Printf("turn failed (chat %d, model %s): %v", conv, c.Model, err)
		}
		return err
	}
	outcome := ClassifyTurn(finish, full.Len(), toolCalls)
	if outcome == OutcomeEmpty {
		store.Note(EmptyTurnNote)
		applog.Printf("warning: turn %d produced no text and no tool call (chat %d, model %s)", store.MetaCopy().Turn+1, conv, c.Model)
	}
	store.EndTurn(time.Since(began))
	turnNo := store.MetaCopy().Turn
	if think.Len() > 0 {
		store.SaveThinking(turnNo, think.String())
	}
	m := store.MetaCopy()
	applog.Printf("turn %d done in %s (model %s, in %d out %d, outcome %s)", turnNo, time.Since(began).Round(time.Millisecond), c.Model, m.InputTokens, m.OutputTokens, outcome)
	_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo, Text: string(outcome)})
	c.RecordStats(store, metaBefore, outcome, time.Since(began), toolCalls, hasProject)
	runner.Fire(ctx, hooks.EventPostTurn, root, "YY_TURN="+strconv.Itoa(turnNo))
	return nil
}

// lastToolNote names the last tool call of a turn for the wall-clock note,
// ", last: bash", or "" when the turn called no tool.
func lastToolNote(called []string) string {
	if len(called) == 0 {
		return ""
	}
	return ", last: " + called[len(called)-1]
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

// FormatUsageCost formats a cost in micro-dollars as the meter shows it.
func FormatUsageCost(micros int64) string {
	usd := float64(micros) / 1e6
	if usd > 0 && usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}
