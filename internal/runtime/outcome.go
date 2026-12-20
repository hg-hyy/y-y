package runtime

// Turn outcome notes and classification: how a finished or stopped turn is
// recorded in the session journal and in the log, and the harness lines a
// truncated or empty answer leaves for the model.
const (
	// ContinueTurnNote asks the model to resume a reply cut off by the
	// output token limit, without repeating what it already wrote.
	ContinueTurnNote = "[harness] your previous answer was cut off by the output token limit. Continue it from exactly where it stopped, without repeating what you already wrote."
	// CostCapNote replaces the stopped-turn note when the cost cap ends a
	// turn, so the model knows why it stopped and what is still allowed.
	CostCapNote = "[harness] this turn stopped at the cost cap: it spent %s of the %s limit. The work above is kept; answer the user with what you have, or raise cost.max_per_turn_usd in config.json to allow more."
	// EmptyTurnNote tells the model its previous turn ended with neither an
	// answer nor a tool call, so the next request is not a silent retry.
	EmptyTurnNote = "[harness] the previous turn ended without any answer text or tool call. Answer the user's message directly next time."
	// WallClockNote replaces the stopped-turn note when the per-turn
	// wall-clock limit ends a turn: it names what was done (how many tool
	// calls, the last one) and says the rest of the task was left undone.
	WallClockNote = "[harness] this turn hit its %s wall-clock limit and was stopped. Done: %d tool call(s)%s. Not done: whatever the task still needs after that point; the work above is kept. Continue from it when the user asks, or raise tools.max_turn_seconds in config.json."
)

// TurnOutcome is how a turn ended, written to the session journal's turn_end
// event and to yy.log.
type TurnOutcome string

const (
	// OutcomeDone is a turn that answered with text, tools, or both.
	OutcomeDone TurnOutcome = "done"
	// OutcomeTruncated is a turn whose last answer still hit the output
	// token limit after the one continuation attempt.
	OutcomeTruncated TurnOutcome = "truncated"
	// OutcomeEmpty is a turn that produced no text and called no tool: the
	// model "thought" and stopped, which is not a success.
	OutcomeEmpty TurnOutcome = "empty"
	// OutcomeStopped is a turn the user stopped.
	OutcomeStopped TurnOutcome = "stopped"
	// OutcomeCostCapped is a turn stopped by the per-turn cost cap.
	OutcomeCostCapped TurnOutcome = "cost_capped"
	// OutcomeTimedOut is a turn stopped by the per-turn wall-clock limit.
	OutcomeTimedOut TurnOutcome = "timed_out"
)

// ClassifyTurn names how a finished turn ended from its last finish reason,
// the length of the answer text and the number of tool calls it made.
func ClassifyTurn(finish string, textLen, toolCalls int) TurnOutcome {
	switch {
	case finish == "length":
		return OutcomeTruncated
	case textLen == 0 && toolCalls == 0:
		return OutcomeEmpty
	}
	return OutcomeDone
}
