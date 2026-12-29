package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/shown"
	"yy/internal/transcript"
)

// PreviewCols bounds the display width of a session's one-line preview, so
// the list protocol line stays small and the row never wraps.
const PreviewCols = 80

// Summary is what a session list row adds to the meta: a one-line preview of
// the newest visible text and the number of turns whose model request failed.
type Summary struct {
	Preview     string
	FailedTurns int
}

// Row is one chat as a list shows it: its folder, meta and summary.
type Row struct {
	Info
	Summary
}

// TitleLine collapses a chat title to one line of at most 60 runes, as the
// list shows it. A tab or newline inside a title never reaches the protocol.
func TitleLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

// Line formats a row as one line of yy_list_sessions' answer: tab-separated
// id, title, updated time, turn count, preview and failed-turn count. A
// preview with tabs or newlines is cleaned first so the columns stay intact.
func (r Row) Line() string {
	updated := r.Meta.UpdatedAt
	if updated.IsZero() {
		updated = r.Meta.CreatedAt
	}
	return fmt.Sprintf("%s\t%s\t%s\t%d turns\t%s\t%d",
		r.ID, TitleLine(r.Meta.Title), updated.Format("2006-01-02 15:04"), r.Meta.Turn, r.Preview, r.FailedTurns)
}

// RowOf fills a chat's list row: its title line and the transcript summary.
func RowOf(info Info) Row {
	return Row{Info: info, Summary: Summarize(info.Dir)}
}

// Summarize reads a chat's current transcript: the newest visible text is
// the preview (the last shown user prompt, else the last assistant reply),
// cleaned to one line and bounded to PreviewCols display columns, and the
// failed-turn count is how many user messages carry the failed-turn harness
// note. A missing or unreadable transcript yields the zero Summary.
//
// Results are cached by the transcript file's size and modification time, so
// a chat list refreshed on a poll does not re-parse every transcript.
func Summarize(dir string) Summary {
	if dir == "" {
		return Summary{}
	}
	fi, err := os.Stat(filepath.Join(dir, "transcript.json"))
	if err != nil || fi.IsDir() {
		return Summary{}
	}
	key := summaryKey{size: fi.Size(), mod: fi.ModTime().UnixNano()}
	summaryMu.Lock()
	if e, ok := summaryCache[dir]; ok && e.key == key {
		s := e.sum
		summaryMu.Unlock()
		return s
	}
	summaryMu.Unlock()
	items, err := transcript.ReadItems(dir)
	if err != nil {
		return Summary{}
	}
	sum := summarizeItems(items)
	summaryMu.Lock()
	if len(summaryCache) >= summaryCacheMax {
		summaryCache = map[string]summaryEntry{}
	}
	summaryCache[dir] = summaryEntry{key: key, sum: sum}
	summaryMu.Unlock()
	return sum
}

const summaryCacheMax = 256

type summaryKey struct {
	size int64
	mod  int64
}

type summaryEntry struct {
	key summaryKey
	sum Summary
}

var (
	summaryMu    sync.Mutex
	summaryCache = map[string]summaryEntry{}
)

// summarizeItems picks the preview and counts failed turns of a chat's
// messages. The last shown user prompt wins; when the chat has none the last
// visible assistant reply stands in, and an empty chat has no preview. A
// user message carrying the failed-turn harness note counts as a failed
// turn and never stands in for the person's text.
func summarizeItems(items []*message.Message) Summary {
	var sum Summary
	userPreview, assistantPreview := "", ""
	for _, m := range items {
		if m == nil {
			continue
		}
		raw := strings.TrimSpace(m.Contents.Text())
		switch string(m.Role) {
		case "user":
			if strings.HasPrefix(raw, transcript.FailedTurnMarker) {
				sum.FailedTurns++
				continue
			}
			if t := transcript.UserText(m); t != "" {
				userPreview = t
			}
		case "assistant":
			if t := shown.AssistantText(raw); t != "" {
				assistantPreview = t
			}
		}
	}
	preview := userPreview
	if preview == "" {
		preview = assistantPreview
	}
	sum.Preview = cleanPreview(preview, PreviewCols)
	return sum
}

// cleanPreview collapses every whitespace or control run to one space and
// bounds the result to max display columns (CJK and other wide runes count
// as two), appending an ellipsis when truncated.
func cleanPreview(s string, max int) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case r == unicode.ReplacementChar:
			continue
		case unicode.Is(unicode.Cf, r):
			continue
		case unicode.IsSpace(r) || unicode.IsControl(r):
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if max <= 0 {
		return out
	}
	cols := 0
	for i, r := range out {
		w := runeCols(r)
		// The ellipsis takes one column, so content stops one short of max.
		if cols+w > max-1 {
			return strings.TrimRight(out[:i], " ") + "…"
		}
		cols += w
	}
	return out
}

// runeCols is how many display columns a rune takes: two for CJK and other
// wide scripts, one otherwise.
func runeCols(r rune) int {
	if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
		return 2
	}
	if r >= 0x3000 && r <= 0x303e || r >= 0xff01 && r <= 0xff60 {
		return 2
	}
	return 1
}
