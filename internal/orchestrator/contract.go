// Package orchestrator holds the orchestration layer of yy's delegated
// work: task contracts, a decidable DAG plan, the task state machine with a
// shared task board (messages included), a bounded scheduler with retries,
// deadlines and saga compensation, per-role permissions and model, and
// span-level traces. It runs no tools itself: the app hands it an executor.
//
// It depends on the standard library only, so it sits below the app and
// can be tested without a model or a workspace.
package orchestrator

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Budget is the resource contract of one task. Zero means "not bounded by
// the contract": the executor then inherits whatever the run already has
// (the turn's budget, the call's timeout).
type Budget struct {
	// ToolCalls is the tool-call budget of the task, when positive.
	ToolCalls int `json:"tool_calls,omitempty"`
	// MaxChars is the character cap of the task's output, when positive.
	MaxChars int `json:"max_chars,omitempty"`
	// TimeoutMS bounds the task's wall clock, when positive.
	TimeoutMS int64 `json:"timeout_ms,omitempty"`
}

// Timeout returns the budget's wall clock as a duration (0 when unset).
func (b Budget) Timeout() time.Duration {
	if b.TimeoutMS <= 0 {
		return 0
	}
	return time.Duration(b.TimeoutMS) * time.Millisecond
}

// Usage is the meter a task reports back: model calls, tokens and cost.
type Usage struct {
	ModelCalls   int   `json:"model_calls,omitempty"`
	InputTokens  int64 `json:"input_tokens,omitempty"`
	OutputTokens int64 `json:"output_tokens,omitempty"`
	CostMicros   int64 `json:"cost_micros,omitempty"`
}

// Add returns u plus v.
func (u Usage) Add(v Usage) Usage {
	return Usage{
		ModelCalls:   u.ModelCalls + v.ModelCalls,
		InputTokens:  u.InputTokens + v.InputTokens,
		OutputTokens: u.OutputTokens + v.OutputTokens,
		CostMicros:   u.CostMicros + v.CostMicros,
	}
}

// IsZero reports whether nothing was metered.
func (u Usage) IsZero() bool {
	return u.ModelCalls == 0 && u.InputTokens == 0 && u.OutputTokens == 0 && u.CostMicros == 0
}

// Task is the contract of one delegated task: what it is for, what it may
// read, what it may return, what it may spend and when it is due. A task
// never carries the parent's full history; InputRefs names the inputs it may
// use instead.
type Task struct {
	// ID is unique within its plan and is the key of the task on the board.
	ID string `json:"id"`
	// Parent is the ID of the task that delegated this one (empty for a
	// top-level task, e.g. the tool call the person's turn made).
	Parent string `json:"parent,omitempty"`
	// Role names the role whose permissions and model the task runs with
	// (researcher, verifier, synthesizer).
	Role string `json:"role,omitempty"`
	// Objective is the one self-contained question or instruction.
	Objective string `json:"objective"`
	// InputRefs names the inputs the task may use (chat/turn references,
	// workspace paths, evidence refs); it replaces handing over the history.
	InputRefs []string `json:"input_refs,omitempty"`
	// OutputSchema is the schema the result must match: "any", "text/nonempty"
	// or "research/report". Empty means "any".
	OutputSchema string `json:"output_schema,omitempty"`
	// AllowedTools is the tool whitelist. Empty means the role's own tool
	// set; a non-empty list can only narrow it, never widen it.
	AllowedTools []string `json:"allowed_tools,omitempty"`
	// Budget bounds calls, output characters and wall clock.
	Budget Budget `json:"budget,omitempty"`
	// Deadline is the wall-clock instant the task must finish by (zero: no
	// deadline beyond the budget timeout).
	Deadline time.Time `json:"deadline,omitempty"`
	// Retries is how many extra attempts a failed task gets (0: none).
	Retries int `json:"retries,omitempty"`
	// DependsOn lists the tasks that must complete before this one starts.
	DependsOn []string `json:"depends_on,omitempty"`
}

// ErrContract marks a task or plan that breaks the contract; the scheduler
// never starts such a plan.
var ErrContract = errors.New("orchestrator: invalid task contract")

// knownSchemas are the output schemas a task contract may name.
var knownSchemas = map[string]bool{
	"":                true,
	"any":             true,
	"text/nonempty":   true,
	"research/report": true,
}

// Validate checks one task contract: it has an id and an objective, its
// numbers are not negative, its schema is known and it does not depend on
// itself.
func (t Task) Validate() error {
	if strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("%w: task id is empty", ErrContract)
	}
	if strings.ContainsAny(t.ID, " \t\r\n") {
		return fmt.Errorf("%w: task id %q has whitespace", ErrContract, t.ID)
	}
	if strings.TrimSpace(t.Objective) == "" {
		return fmt.Errorf("%w: task %s has no objective", ErrContract, t.ID)
	}
	if t.Retries < 0 {
		return fmt.Errorf("%w: task %s has negative retries", ErrContract, t.ID)
	}
	if t.Budget.ToolCalls < 0 || t.Budget.MaxChars < 0 || t.Budget.TimeoutMS < 0 {
		return fmt.Errorf("%w: task %s has a negative budget", ErrContract, t.ID)
	}
	if !knownSchemas[t.OutputSchema] {
		return fmt.Errorf("%w: task %s has unknown output schema %q", ErrContract, t.ID, t.OutputSchema)
	}
	for _, dep := range t.DependsOn {
		if dep == t.ID {
			return fmt.Errorf("%w: task %s depends on itself", ErrContract, t.ID)
		}
	}
	return nil
}

// validateOutput checks a result against the task's output schema.
func validateOutput(schema string, res Result) error {
	switch schema {
	case "", "any":
		return nil
	case "text/nonempty":
		if strings.TrimSpace(res.Output) == "" {
			return fmt.Errorf("output does not match schema %s: the output is empty", schema)
		}
	case "research/report":
		if res.Status != "ok" || strings.TrimSpace(res.Output) == "" {
			return fmt.Errorf("output does not match schema %s: no report", schema)
		}
	default:
		return fmt.Errorf("unknown output schema %q", schema)
	}
	return nil
}
