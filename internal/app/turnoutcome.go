package app

// Turn outcome notes and classification: how a finished or stopped turn is
// recorded in the session journal and in the log, and the harness lines a
// truncated or empty answer leaves for the model.
const (
	// continueTurnNote asks the model to resume a reply cut off by the
	// output token limit, without repeating what it already wrote.
	continueTurnNote = "[harness] your previous answer was cut off by the output token limit. Continue it from exactly where it stopped, without repeating what you already wrote."
	// costCapNote replaces the stopped-turn note when the cost cap ends a
	// turn, so the model knows why it stopped and what is still allowed.
	costCapNote = "[harness] this turn stopped at the cost cap: it spent %s of the %s limit. The work above is kept; answer the user with what you have, or raise cost.max_per_turn_usd in config.json to allow more."
	// emptyTurnNote tells the model its previous turn ended with neither an
	// answer nor a tool call, so the next request is not a silent retry.
	emptyTurnNote = "[harness] the previous turn ended without any answer text or tool call. Answer the user's message directly next time."
)

// turnOutcome is how a turn ended, written to the session journal's turn_end
// event and to yy.log.
type turnOutcome string

const (
	// outcomeDone is a turn that answered with text, tools, or both.
	outcomeDone turnOutcome = "done"
	// outcomeTruncated is a turn whose last answer still hit the output
	// token limit after the one continuation attempt.
	outcomeTruncated turnOutcome = "truncated"
	// outcomeEmpty is a turn that produced no text and called no tool: the
	// model "thought" and stopped, which is not a success.
	outcomeEmpty turnOutcome = "empty"
	// outcomeStopped is a turn the user stopped.
	outcomeStopped turnOutcome = "stopped"
	// outcomeCostCapped is a turn stopped by the per-turn cost cap.
	outcomeCostCapped turnOutcome = "cost_capped"
)

// classifyTurn names how a finished turn ended from its last finish reason,
// the length of the answer text and the number of tool calls it made.
func classifyTurn(finish string, textLen, toolCalls int) turnOutcome {
	switch {
	case finish == "length":
		return outcomeTruncated
	case textLen == 0 && toolCalls == 0:
		return outcomeEmpty
	}
	return outcomeDone
}
