// Reading a chat's turns back out of its files: the messages of a turn
// range merged from transcript.json and the compaction archive, with the
// same turn numbering the window and search use.
package transcript

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/shown"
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

// FailedTurnMarker opens the harness note a turn leaves in the transcript
// when the model request failed (runtime.FailedTurnNote starts with it). It
// lives here so read-only listings can count failed turns without importing
// the runtime.
const FailedTurnMarker = "[harness] the model request failed before this turn finished."

// ShownUserCount counts the user messages that show a prompt: the count
// turn numbering and the window both work from.
func ShownUserCount(items []*message.Message) int {
	shown := 0
	for _, m := range items {
		if m != nil && m.Role == message.RoleUser && ShownPrompt(m) != "" {
			shown++
		}
	}
	return shown
}

// TurnNumbers numbers every message of items as the window numbers turns: a
// shown user prompt opens a turn, counting back from the store's last turn
// when compaction trimmed older ones. A message before the first prompt
// gets turn 1.
func TurnNumbers(items []*message.Message, metaTurn int) []int {
	next := metaTurn - ShownUserCount(items)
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

// UserText is what a user message shows to the person: its shown prompt
// without the file blocks @mentions and attachments expand into, which are
// context for the model only. It is "" for a message that carried only
// attachments; ShownPrompt still counts that message as a turn.
func UserText(m *message.Message) string {
	return strings.TrimSpace(StripExpandedFiles(ShownPrompt(m)))
}

// StripExpandedFiles drops the file blocks expandAtRefs and expandFileAtts
// append to a prompt: one or more "File `path`:" headers, each followed by
// a fenced block of the file's contents, running to the end of the text,
// and any model-only "[yy] ..." note expandAtRefs puts after them. Text the
// person typed before them is kept; text without such a trailing block is
// returned as is.
func StripExpandedFiles(text string) string {
	s := strings.TrimRight(text, " \t\r\n")
	body := s
	if i := trailingNote(s); i >= 0 {
		if b := strings.TrimRight(s[:i], " \t\r\n"); strings.HasSuffix(b, "```") {
			body = b
		}
	}
	if !strings.HasSuffix(body, "```") {
		return text
	}
	start := -1
	for i := 0; i < len(body); i++ {
		if i > 0 && body[i-1] != '\n' {
			continue
		}
		if !strings.HasPrefix(body[i:], "File `") {
			continue
		}
		if fileBlocksToEnd(body, i) {
			start = i
			break
		}
	}
	if start < 0 {
		if body != s {
			return body
		}
		return text
	}
	return strings.TrimRight(body[:start], " \t\r\n")
}

// trailingNote returns the index of the "\n\n[yy] ..." note expandAtRefs
// appends after the file blocks, or -1 when text does not end with one.
func trailingNote(s string) int {
	mark := "\n\n" + shown.NotePrefix
	i := strings.LastIndex(s, mark)
	if i < 0 || strings.Contains(s[i+len(mark):], "\n\n") {
		return -1
	}
	return i
}

// fileBlocksToEnd reports whether s[pos:] is a run of one or more expanded
// file blocks reaching the end of s: a "File `path`:" line, a fence opener,
// the file's contents and a closing fence, the next block after a blank
// line.
func fileBlocksToEnd(s string, pos int) bool {
	line, after, ok := cutLineAt(s, pos)
	if !ok || !isFileBlockHeader(line) {
		return false
	}
	fence, content, ok := cutLineAt(s, after)
	if !ok || !isFileBlockFence(fence) {
		return false
	}
	for i := content; i < len(s); i++ {
		if s[i] != '\n' || !strings.HasPrefix(s[i:], "\n```") {
			continue
		}
		end := i + 4
		if end == len(s) {
			return true
		}
		if strings.HasPrefix(s[end:], "\n\n") && fileBlocksToEnd(s, end+2) {
			return true
		}
	}
	return false
}

// cutLineAt splits the line starting at pos off s: the line without its
// newline and the index where the next line starts; false at the end of s.
func cutLineAt(s string, pos int) (line string, next int, ok bool) {
	if pos >= len(s) {
		return "", 0, false
	}
	if i := strings.IndexByte(s[pos:], '\n'); i >= 0 {
		return s[pos : pos+i], pos + i + 1, true
	}
	return s[pos:], len(s), true
}

// isFileBlockHeader reports whether line is the "File `path`:" line that
// opens an expanded file block.
func isFileBlockHeader(line string) bool {
	if !strings.HasPrefix(line, "File `") || !strings.HasSuffix(line, "`:") {
		return false
	}
	return strings.Count(line, "`") == 2 && len(line) > len("File ``:")
}

// isFileBlockFence reports whether line is the fence opener of an expanded
// file block: three backticks and the file's extension, with no spaces.
func isFileBlockFence(line string) bool {
	if !strings.HasPrefix(line, "```") {
		return false
	}
	rest := line[3:]
	return !strings.ContainsAny(rest, "` \t\r\n")
}
