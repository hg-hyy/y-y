// The turn core: one prompt through the agent on a chat's transcript. It
// binds the history, runs the hooks, compacts when enabled, streams through
// a Sink, answers approval requests with an Approver, and ends the turn. The
// window and the headless entry both go through it; everything the app owns
// (config, model, workspace, stats, UI) comes in through Core's callbacks.

package runtime

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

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

// TurnLimits is one user turn's tool guard and usage meter, as the core sees
// it: the app makes it (with the configured tool budget and price table),
// attaches it to the run's context for the limits middleware, and the core
// feeds it each model call's usage.
type TurnLimits interface {
	SetCostCap(micros int64, onCap func())
	ObserveUsage(u message.UsageDetails, conv int, model string)
	// TurnUsage returns this turn's own token totals so far (input, cached
	// input, output), so the turn-done line reports the turn, not the chat.
	TurnUsage() (in, cached, out int64)
	CostExceeded() bool
	CostSpent() (spent, capMicros int64)
	// ToolLoopStopped reports whether the harness ended the turn's tool loop
	// (tool budget used up or a repeated call blocked), so the core does not
	// ask the model for another reply afterwards.
	ToolLoopStopped() bool
	// BudgetExhausted reports whether a tool call was refused for the turn's
	// tool budget; the loop guard and the cost cap leave it false. The core
	// classifies such a turn as OutcomeToolBudget so the chat offers
	// Continue for a fresh turn.
	BudgetExhausted() bool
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
	Hooks         func(ctx context.Context, root string, mode sandbox.Mode) hooks.Runner
	TakeSnapshot  func(ctx context.Context, root string)
	Compact       func(ctx context.Context, store *transcript.Store, force bool) (compact.Result, error)
	CompactFailed func()
	// LearnLimit, when set, is called with the context window a provider's
	// "too long" refusal implies (compact.ParseRejectedLimit), so the
	// compactor can clamp its window below what the endpoint really accepts
	// before the forced compaction of the same turn runs.
	LearnLimit func(limit int)
	// Compacted, when set, is called after automatic or overflow compaction
	// changed the history, so the window can tell the person what happened
	// (which layer ran, and how much the history shrank).
	Compacted      func(conv int, res compact.Result)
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
	// One approval table per turn: a dialog answer is bound to the exact call
	// (tool and arguments), expires, and is used up when the call runs.
	ctx = approval.WithGrants(ctx, approval.NewGrants())
	// One truncation guard per turn: the model hooks refuse tool calls from
	// a response cut off by the output token limit, and the continuation
	// below reads whether any tool really ran.
	guard := NewTruncationGuard()
	ctx = WithTruncationGuard(ctx, guard)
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
			applog.Printf("automatic compaction (chat %d, %s): %d -> %d items, %d -> %d tokens", conv, res.Tier,
				res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens)
			if c.Compacted != nil {
				c.Compacted(conv, res)
			}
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
	reasoned := false
	continued, retried, announced := false, false, false
	var called []string
	var full strings.Builder
	var replies replyTracker
	var think strings.Builder
	summary := newTurnSummary(root)
	ds, _ := sink.(DetailSink)
	onUpdate := func(update *agent.ResponseUpdate) {
		if update.FinishReason != "" {
			finish = update.FinishReason
		}
		lim.ObserveUsage(update.Usage(), conv, c.Model)
		sawReasoning := false
		for _, ct := range update.Contents {
			switch ct := ct.(type) {
			case *message.TextReasoningContent:
				if ct.Text == "" {
					continue
				}
				reasoned, sawReasoning = true, true
				think.WriteString(ct.Text)
				if ds != nil {
					ds.Think(think.String())
				}
			case *message.TextContent:
				if ct.Text == "" {
					continue
				}
				full.WriteString(ct.Text)
				replies.textPart(ct.Text)
				sink.Text(full.String())
			case *message.FunctionCallContent:
				toolCalls++
				replies.toolCall()
				summary.call(ct.CallID, ct.Name, ct.Arguments)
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
				replies.result()
				summary.result(ct.CallID, resultText(ct.Result))
				sink.EndStep(ct.CallID)
				if ds != nil {
					ds.StepResult(ct.CallID, resultText(ct.Result))
				}
			}
		}
		// Chat Completions providers that reason put the text in a delta
		// field the framework does not map; read it from the raw chunk when
		// the contents carried no reasoning of their own.
		if !sawReasoning {
			if delta := chatReasoningDelta(update.RawRepresentation); delta != "" {
				reasoned = true
				think.WriteString(delta)
				if ds != nil {
					ds.Think(think.String())
				}
			}
		}
		// The finish reason closes this model reply, so the tracker can tell
		// the last reply's own text and tool calls from earlier ones; the
		// tracker also closes a reply when its tool results come back.
		replies.end(update.FinishReason)
	}
	run := func(msgs []*message.Message) error {
		finish = ""
		return bridge.Run(runCtx, ag, opts, msgs, onUpdate)
	}
	// A retry starts the answer over: the text and the reasoning of the
	// failed attempt are dropped with it.
	reset := func() {
		full.Reset()
		replies.reset()
		sink.ResetText()
		think.Reset()
		reasoned = false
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
		// A refusal that names a size is a measurement of the endpoint's
		// real window: record it and clamp the compactor before the forced
		// pass, so this and later turns plan against the tighter window.
		if limit, ok := overflowLimit(err); ok && c.LearnLimit != nil {
			c.LearnLimit(limit)
			applog.Printf("context limit learned from refusal (chat %d, model %s): planning against %d tokens", conv, c.Model, limit)
		}
		runner.Fire(ctx, hooks.EventPreCompact, root, "YY_COMPACT=overflow")
		res, cerr := c.Compact(ctx, store, true)
		if cerr != nil {
			applog.Printf("forced compaction failed (chat %d): %v", conv, cerr)
			if c.CompactFailed != nil {
				c.CompactFailed()
			}
		} else if res.Compacted {
			applog.Printf("forced compaction (chat %d, %s): %d -> %d items, %d -> %d tokens", conv, res.Tier,
				res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens)
			if c.Compacted != nil {
				c.Compacted(conv, res)
			}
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
	// were complete. When a tool already ran in this turn the cut-off calls
	// got their receipt instead, so the model is not asked again here.
	if err == nil && ctx.Err() == nil && finish == "length" && !lim.CostExceeded() && guard.Executed() == 0 {
		err = c.askAgain(run, conv, ContinueTurnNote, "model output hit the token limit", "asking it to continue once")
	}
	// A reply that ran tools but wrote no answer, one that was empty (no
	// text, no tool call and no reasoning), or one that only announced the
	// step it was about to take, is asked once more within the same turn:
	// the first for a short conclusion and next step, the second with the
	// plain empty-retry note, the third to call the tools it named. None
	// loops: each happens at most once, and a cut-off reply keeps its own
	// continuation above.
	if err == nil && ctx.Err() == nil && finish != "length" && !lim.CostExceeded() && !lim.ToolLoopStopped() {
		if full.Len() == 0 && toolCalls == 0 && !reasoned && !retried {
			retried = true
			err = c.askAgain(run, conv, EmptyRetryNote, "empty response", "retrying once")
		}
		if err == nil && ctx.Err() == nil && finish != "length" && full.Len() == 0 && toolCalls > 0 && !continued {
			continued = true
			err = c.askAgain(run, conv, NoFinalAnswerNote, "model called tools but wrote no answer", "asking for a short conclusion once")
		}
		// A reply that only announces the next step ("now I will…") and calls
		// no tool ends the turn as if the task were done: ask it once, in the
		// same turn, to take that step or give the final answer.
		if err == nil && ctx.Err() == nil && finish != "length" && !announced && replies.announced() {
			announced = true
			err = c.askAgain(run, conv, AnnounceNote, "model announced the next step without calling a tool", "asking it to act once")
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
			// The request failed part way through: keep what the turn had
			// already done, as a stopped turn does, so the next message
			// continues from the completed tool calls instead of paying to
			// explore the same ground again.
			store.StopTurn(prompt, FailedTurnNote, repairTurn)
			applog.Printf("turn failed (chat %d, model %s): kept %d tool call(s) and the turn's progress: %v", conv, c.Model, toolCalls, err)
		}
		return err
	}
	outcome := ClassifyTurn(finish, full.Len(), toolCalls, reasoned)
	if outcome == OutcomeDone && replies.announced() {
		// The last reply described the next step but never took it: the task
		// stopped short, so the turn is recorded as announced and the chat
		// offers Continue instead of passing the announcement off as done.
		outcome = OutcomeAnnounced
	}
	if lim.BudgetExhausted() && outcome != OutcomeTruncated {
		// The turn hit its tool call budget: say so in the journal even when
		// the model still wrote a progress answer, so the chat offers
		// Continue for a fresh turn.
		outcome = OutcomeToolBudget
	}
	switch outcome {
	case OutcomeNoFinalAnswer, OutcomeToolBudget:
		// The model ran tools but never wrote a conclusion: keep a
		// deterministic summary in the transcript tail and tell the model
		// about it on its next request, and show the summary as the reply.
		if full.Len() == 0 && toolCalls > 0 {
			summaryText := FinalAnswerSummary(toolCalls, summary.ok, summary.failed, summary.files)
			store.AppendNote(summaryText)
			store.Note(summaryText)
			sink.Text(summaryText)
			applog.Printf("warning: turn %d called %d tool(s) but produced no answer text (chat %d, model %s)", store.MetaCopy().Turn+1, toolCalls, conv, c.Model)
		}
	case OutcomeEmpty:
		store.Note(EmptyTurnNote)
		applog.Printf("warning: turn %d produced no text and no tool call (chat %d, model %s)", store.MetaCopy().Turn+1, conv, c.Model)
	}
	store.EndTurn(time.Since(began))
	turnNo := store.MetaCopy().Turn
	if think.Len() > 0 {
		store.SaveThinking(turnNo, think.String())
	}
	in, cached, out := lim.TurnUsage()
	applog.Printf("%s", turnDoneLog(turnNo, time.Since(began), c.Model, in, cached, out, outcome))
	_ = session.AppendEvent(store.Dir(), session.Event{Type: "turn_end", Turn: turnNo, Text: string(outcome)})
	c.RecordStats(store, metaBefore, outcome, time.Since(began), toolCalls, hasProject)
	runner.Fire(ctx, hooks.EventPostTurn, root, "YY_TURN="+strconv.Itoa(turnNo))
	return nil
}
