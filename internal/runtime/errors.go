package runtime

import (
	"errors"
	"fmt"
	"strings"

	"github.com/microsoft/agent-framework-go/message"
	"github.com/openai/openai-go/v3"

	"yy/internal/compact"
	"yy/internal/session"
)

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

// overflowLimit reads the context window a "too long" refusal implies: the
// explicit maximum when the provider names one, else a margin below the
// request size it refused (compact.ParseRejectedLimit). The error's raw JSON
// body is searched too, because the API error's message can be terse. It
// reports whether the text named a plausible number at all.
func overflowLimit(err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	text := err.Error()
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		text += " " + apiErr.RawJSON()
	}
	return compact.ParseRejectedLimit(text)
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
