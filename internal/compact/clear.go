// Clearing old tool outputs after a summary: the kept tail still holds the
// tool results of the last turns, and the oldest of them are replaced by a
// one-line marker so only the newest results stay whole.
package compact

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/agent/compaction"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

const (
	// clearKeepToolTokens is how many tokens of the newest tool results stay
	// whole after a summary; older results are cleared to one-line markers.
	clearKeepToolTokens = 4000
	// clearMinChars is the shortest tool result clearing replaces: shorter
	// ones save nothing worth losing.
	clearMinChars = 80
)

// clearOldToolResults replaces the results of older tool calls with a
// one-line marker once the newer results already fill keepTokens: after a
// summary the kept tail still holds the tool outputs of several turns, and
// the oldest of them are the first weight to shed. The newest protectTurns
// turns are never touched, and the newest results keepTokens worth of tool
// output stay whole. A cleared result names the file holding its full text:
// the saver is called with it, or, when the prune layer already saved it,
// the path in the prune marker is reused so the saved file is not
// overwritten with the shortened text. It returns the new list and how many
// results changed; the original list is returned when nothing changed.
func clearOldToolResults(items []*message.Message, save func(callID, full string) string, protectTurns, keepTokens int) ([]*message.Message, int) {
	if len(items) == 0 {
		return items, 0
	}
	index := compaction.CreateMessageIndex(items, tokenCounter{})
	maxTurn := -1
	for _, g := range index.Groups {
		if g.TurnIndex != nil && *g.TurnIndex > maxTurn {
			maxTurn = *g.TurnIndex
		}
	}
	if protectTurns < 0 {
		protectTurns = 0
	}
	cutoff := maxTurn - protectTurns
	pos := make(map[*message.Message]int, len(items))
	for i, m := range items {
		if m != nil {
			pos[m] = i
		}
	}
	out := append([]*message.Message(nil), items...)
	kept := 0
	changed := 0
	for gi := len(index.Groups) - 1; gi >= 0; gi-- {
		g := index.Groups[gi]
		if g.Kind != compaction.GroupKindToolCall {
			continue
		}
		protected := g.TurnIndex == nil || *g.TurnIndex > cutoff
		for _, m := range g.Messages {
			idx, ok := pos[m]
			if !ok {
				continue
			}
			var contents message.Contents
			for ci, c := range m.Contents {
				fr, ok := c.(*message.FunctionResultContent)
				if !ok || fr == nil {
					continue
				}
				s, ok := fr.Result.(string)
				if !ok {
					continue
				}
				n := int(transcript.EstimateTextTokens(s))
				if protected || kept+n <= keepTokens {
					kept += n
					continue
				}
				short, cleared := clearToolResult(s, save, fr.CallID)
				if !cleared {
					continue
				}
				if contents == nil {
					contents = append(message.Contents(nil), m.Contents...)
				}
				clone := *fr
				clone.Result = short
				contents[ci] = &clone
				changed++
			}
			if contents != nil {
				clone := m.Clone()
				clone.Contents = contents
				out[idx] = clone
			}
		}
	}
	if changed == 0 {
		return items, 0
	}
	return out, changed
}

// clearToolResult returns the cleared marker for a tool result and reports
// whether it was cleared: results already cleared or shorter than
// clearMinChars stay as they are.
func clearToolResult(s string, save func(callID, full string) string, callID string) (string, bool) {
	if strings.HasPrefix(s, "[tool output cleared") {
		return s, false
	}
	runes := utf8.RuneCountInString(s)
	if runes < clearMinChars {
		return s, false
	}
	saved := savedPathFrom(s)
	if saved == "" && save != nil {
		saved = save(callID, s)
	}
	if saved != "" {
		return fmt.Sprintf("[tool output cleared: %d chars; full result saved to %s]", runes, saved), true
	}
	return fmt.Sprintf("[tool output cleared: %d chars]", runes), true
}

// savedPathFrom reads the path out of a prune marker ("full result saved to
// <path>]"), or returns "" when the text carries none.
func savedPathFrom(s string) string {
	const marker = "full result saved to "
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	rest := s[i+len(marker):]
	if j := strings.IndexAny(rest, "]\n"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}
