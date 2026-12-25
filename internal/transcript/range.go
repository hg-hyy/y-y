// Reading a chat's turns back out of its files: the messages of a turn
// range merged from transcript.json and the compaction archive, with the
// same turn numbering the window and search use.
package transcript

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

// TurnEntry is one message of a chat with the turn it belongs to and
// whether it came from the compaction archive rather than transcript.json.
type TurnEntry struct {
	Turn     int
	Archived bool
	Message  *message.Message
}

// ReadTurnRange reads the chat in dir and returns its messages for turns
// from..to (inclusive), merging transcript.json with transcript.archive.jsonl:
// current transcript messages come first in transcript order, then archived
// ones in archive order. It also returns the highest turn the chat has (the
// store's turn counter or the highest turn seen). A missing transcript is an
// empty chat; a missing archive means no archived turns; an unreadable
// transcript is an error.
func ReadTurnRange(dir string, from, to int) ([]TurnEntry, int, error) {
	meta, _ := ReadMeta(dir)
	maxTurn := meta.Turn
	items, err := ReadItems(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, maxTurn, err
	}
	turns := TurnNumbers(items, meta.Turn)
	var out []TurnEntry
	for i, m := range items {
		if m == nil {
			continue
		}
		t := turns[i]
		if t > maxTurn {
			maxTurn = t
		}
		if t >= from && t <= to {
			out = append(out, TurnEntry{Turn: t, Message: m})
		}
	}
	if arch, aerr := ReadArchive(dir); aerr == nil {
		for _, e := range arch {
			if e.Message == nil {
				continue
			}
			if e.Turn > maxTurn {
				maxTurn = e.Turn
			}
			if e.Turn >= from && e.Turn <= to {
				out = append(out, TurnEntry{Turn: e.Turn, Archived: true, Message: e.Message})
			}
		}
	}
	return out, maxTurn, nil
}

// TurnNumbers numbers every message of items as the window numbers turns: a
// shown user prompt opens a turn, counting back from the store's last turn
// when compaction trimmed older ones. A message before the first prompt
// gets turn 1.
func TurnNumbers(items []*message.Message, metaTurn int) []int {
	shown := 0
	for _, m := range items {
		if m != nil && m.Role == message.RoleUser && ShownPrompt(m) != "" {
			shown++
		}
	}
	next := metaTurn - shown
	if next < 0 {
		next = 0
	}
	cur := 0
	out := make([]int, len(items))
	for i, m := range items {
		if m != nil && m.Role == message.RoleUser && ShownPrompt(m) != "" {
			next++
			cur = next
		}
		if cur < 1 {
			out[i] = 1
		} else {
			out[i] = cur
		}
	}
	return out
}

// StripContextBlock drops the <context> block a first message carries, so
// the bubble shows what the person typed.
func StripContextBlock(text string) string {
	if !strings.HasPrefix(text, "<context>") {
		return text
	}
	const end = "</context>"
	i := strings.Index(text, end)
	if i < 0 {
		return text
	}
	return strings.TrimLeft(text[i+len(end):], "\r\n")
}

// ShownPrompt is the text a user message shows, or "" for a message the
// window does not show (empty, harness note or only a context block).
func ShownPrompt(m *message.Message) string {
	text := strings.TrimSpace(m.Contents.Text())
	if text == "" || strings.HasPrefix(text, "[harness] ") {
		return ""
	}
	return strings.TrimSpace(StripContextBlock(text))
}
