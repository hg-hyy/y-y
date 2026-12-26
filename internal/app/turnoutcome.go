package app

import "yy/internal/runtime"

// Turn outcome notes and classification live in the runtime kernel; these
// aliases keep the app's call sites unchanged.
const (
	continueTurnNote  = runtime.ContinueTurnNote
	costCapNote       = runtime.CostCapNote
	emptyTurnNote     = runtime.EmptyTurnNote
	emptyRetryNote    = runtime.EmptyRetryNote
	noFinalAnswerNote = runtime.NoFinalAnswerNote
	announceNote      = runtime.AnnounceNote
)

type turnOutcome = runtime.TurnOutcome

const (
	outcomeDone          = runtime.OutcomeDone
	outcomeTruncated     = runtime.OutcomeTruncated
	outcomeEmpty         = runtime.OutcomeEmpty
	outcomeNoFinalAnswer = runtime.OutcomeNoFinalAnswer
	outcomeStopped       = runtime.OutcomeStopped
	outcomeCostCapped    = runtime.OutcomeCostCapped
	outcomeTimedOut      = runtime.OutcomeTimedOut
	outcomeToolBudget    = runtime.OutcomeToolBudget
	outcomeAnnounced     = runtime.OutcomeAnnounced
)

// classifyTurn names how a finished turn ended.
func classifyTurn(finish string, textLen, toolCalls int, reasoned bool) turnOutcome {
	return runtime.ClassifyTurn(finish, textLen, toolCalls, reasoned)
}
