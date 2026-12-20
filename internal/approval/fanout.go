// The fanout tool's approval text. Like research, the questions stay out of
// the label (labels are stored in the audit trail and approvals.json and may
// quote private text); the dialog detail says how many read-only subagents
// run in parallel and names the first question.
package approval

import (
	"encoding/json"
	"fmt"
	"strings"
)

// fanoutDetail is the sentence under the fanout call in the approval dialog.
func fanoutDetail(c Call) string {
	qs := c.stringList("questions")
	if len(qs) == 0 {
		return "Runs up to 3 read-only research subagents in parallel, each in its own context, and returns their reports; they cannot write files, run commands or ask you."
	}
	first := oneLine(qs[0], 160)
	if len(qs) == 1 {
		return "Runs a read-only research subagent to answer: " + first +
			". It may read files, search the workspace, read memory or search the web, and returns a report; it cannot write files, run commands or ask you."
	}
	return fmt.Sprintf("Runs %d read-only research subagents in parallel, each in its own context, to answer these questions: %s (and %d more). They may read files, search the workspace, read memory or search the web, and return reports; they cannot write files, run commands or ask you.",
		len(qs), first, len(qs)-1)
}

// stringList returns a JSON string-array argument with its non-blank items,
// or nil when the argument is missing or not an array.
func (c Call) stringList(key string) []string {
	var raw map[string]any
	if json.Unmarshal([]byte(c.Arguments), &raw) != nil {
		return nil
	}
	arr, _ := raw[key].([]any)
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
