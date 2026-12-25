// Incremental summarization: when the history already holds a [Summary]
// message, the next summary updates that summary with the new messages
// instead of summarizing everything from scratch. The previous summary moves
// into the system prompt (under "Previous summary") and its old message is
// dropped from the messages, so the model sees the previous summary once and
// only the delta it has to merge in.
package compact

import (
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

// IncrementalSummaryPrompt replaces SummaryPrompt when a previous summary
// exists: the model keeps every fact it holds and merges the new messages in.
const IncrementalSummaryPrompt = `You are a conversation summarizer updating an existing summary with the newer messages below.

The existing summary is in this system message under "Previous summary". Keep every fact, decision, file path, command, constraint and hard fact it already holds, merge in what the new messages add or change, and drop only what is no longer true. Reply with the complete updated Markdown summary using exactly the seven sections (Goal, Constraints, Hard Facts, Progress, Files, Open Questions, Next Steps). Do not write a <compaction_archives> block or archive paths yourself; it is added automatically.` + "\n\n" + summaryAnchorRules

const previousSummaryHeading = "\n\n## Previous summary\n"

// incrementalRequest rewrites a summarizer request when the conversation
// messages carry a previous [Summary]: the previous summary text goes into the
// system prompt and its old message is dropped, leaving the summary once
// followed by only the new messages. It reports whether a previous summary
// was found.
func incrementalRequest(msgs []*message.Message) ([]*message.Message, bool) {
	if len(msgs) < 2 {
		return msgs, false
	}
	prevIdx := -1
	prev := ""
	for i := 1; i < len(msgs); i++ {
		m := msgs[i]
		if m == nil {
			continue
		}
		text := m.String()
		if strings.HasPrefix(text, "[Summary]\n") {
			prevIdx = i
			prev = strings.TrimSpace(strings.TrimPrefix(text, "[Summary]\n"))
			break
		}
	}
	if prevIdx < 0 || prev == "" {
		return msgs, false
	}
	out := make([]*message.Message, 0, len(msgs)-1)
	out = append(out, replacePromptText(msgs[0], IncrementalSummaryPrompt+previousSummaryHeading+prev))
	for i, m := range msgs {
		if i == 0 || i == prevIdx {
			continue
		}
		out = append(out, m)
	}
	return out, true
}

// replacePromptText returns a copy of the prompt message with its text set to
// text; when m has no text content a fresh system message is made instead.
func replacePromptText(m *message.Message, text string) *message.Message {
	if m != nil {
		clone := m.Clone()
		for i, c := range clone.Contents {
			if tc, ok := c.(*message.TextContent); ok && tc != nil {
				n := *tc
				n.Text = text
				clone.Contents[i] = &n
				return clone
			}
		}
	}
	n := message.NewText(text)
	n.Role = message.RoleSystem
	return n
}
