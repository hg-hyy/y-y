package app

import "yy/internal/runtime"

// Turn outcome notes and classification live in the runtime kernel; these
// aliases keep the app's call sites unchanged.
const (
	continueTurnNote = runtime.ContinueTurnNote
	costCapNote      = runtime.CostCapNote
	emptyTurnNote    = runtime.EmptyTurnNote
)

type turnOutcome = runtime.TurnOutcome

const (
	outcomeDone       = runtime.OutcomeDone
	outcomeTruncated  = runtime.OutcomeTruncated
	outcomeEmpty      = runtime.OutcomeEmpty
	outcomeStopped    = runtime.OutcomeStopped
	outcomeCostCapped = runtime.OutcomeCostCapped
	outcomeTimedOut   = runtime.OutcomeTimedOut
)

// classifyTurn names how a finished turn ended.
func classifyTurn(finish string, textLen, toolCalls int) turnOutcome {
	return runtime.ClassifyTurn(finish, textLen, toolCalls)
}
