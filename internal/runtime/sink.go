// What a run streams and how it answers approval requests.

package runtime

import (
	"context"
	"encoding/json"
	"fmt"

	"yy/internal/approval"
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
