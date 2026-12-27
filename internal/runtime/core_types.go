// The turn core's public types: what the runtime needs from the app's turn
// guard and what the app hands the core to run one prompt.

package runtime

import (
	"context"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/hooks"
	"yy/internal/policy"
	"yy/internal/sandbox"
	"yy/internal/trace"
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
	// Durations returns the time spent in model calls and in tool calls so
	// far, in milliseconds, so the turn's stats and usage line carry them.
	Durations() (modelMS, toolMS int64)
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
	RecordStats    func(store *transcript.Store, before transcript.Meta, outcome TurnOutcome, elapsed time.Duration, toolCalls int, hasProject bool, modelMS, toolMS int64)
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
	// ExportTrace, when set, receives the turn's finished trace spans once
	// the turn ends (the opt-in OpenTelemetry export); its failure never
	// fails the turn.
	ExportTrace func(ctx context.Context, spans []trace.Span)
	Approver    Approver
}
