// Package shown decides which part of a transcript message is shown to the
// person and which is internal context for the model only. Compaction writes
// an assistant "[Summary]" message carrying a <compaction_archives> pointer,
// a reply may end with a follow-up suggestion block after FollowUpMarker,
// and a prompt may end with a model-only note after NotePrefix; none of that
// is text the person wrote or was shown. Every exit that turns transcript
// messages into text for a person (the window, /export, chat search,
// search_chats, yy_read_session and the phone) filters through these
// helpers, so a new internal context kind is added here once instead of at
// every exit.
package shown

import "strings"

const (
	// SummaryTag opens the text of a compaction summary message.
	SummaryTag = "[Summary]"
	// ArchiveTag opens and closes the block a summary carries naming the
	// files that hold the messages compaction removed.
	ArchiveTag = "compaction_archives"
	// FollowUpMarker opens the trailing block of suggested next steps a
	// reply may carry when follow-up suggestions are on: the window shows
	// the steps as buttons, never the block as reply text.
	FollowUpMarker = "<!-- yy:follow-ups -->"
	// FollowUpMax caps how many suggestions are shown.
	FollowUpMax = 3
	// NotePrefix opens a note yy writes for the model only: the ask-first
	// note after an expanded handover document, the flaky-command hint on a
	// shell result. Such a note is never what the person typed or asked for,
	// so display exits drop it.
	NotePrefix = "[yy] "
)

// IsSummary reports whether text is a compaction summary message.
func IsSummary(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), SummaryTag)
}

// StripArchive drops every <compaction_archives> block from text. The server
// may truncate a block, leaving its closing tag off, so an unclosed block is
// dropped to the end.
func StripArchive(text string) string {
	const open, closeTag = "<" + ArchiveTag + ">", "</" + ArchiveTag + ">"
	for {
		i := strings.Index(text, open)
		if i < 0 {
			return text
		}
		if j := strings.Index(text[i:], closeTag); j >= 0 {
			text = text[:i] + text[i+j+len(closeTag):]
			continue
		}
		return strings.TrimRight(text[:i], "\r\n")
	}
}

// SplitFollowUps splits a reply into its clean text and the suggested next
// steps after FollowUpMarker (up to FollowUpMax, each a "- " line). A reply
// without the marker comes back unchanged.
func SplitFollowUps(text string) (string, []string) {
	i := strings.LastIndex(text, FollowUpMarker)
	if i < 0 {
		return text, nil
	}
	clean := strings.TrimRight(text[:i], " \t\r\n")
	var items []string
	for _, line := range strings.Split(text[i+len(FollowUpMarker):], "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(line, "- "))
		if item == "" {
			continue
		}
		if items = append(items, item); len(items) >= FollowUpMax {
			break
		}
	}
	return clean, items
}

// StripFollowUps drops the trailing suggested-next-steps block from text.
func StripFollowUps(text string) string {
	clean, _ := SplitFollowUps(text)
	return clean
}

// AssistantText returns the text of an assistant message to show: "" for a
// compaction summary, otherwise its text with any archive block and any
// trailing follow-up suggestions dropped.
func AssistantText(text string) string {
	t := strings.TrimSpace(text)
	if t == "" || IsSummary(t) {
		return ""
	}
	return strings.TrimSpace(StripFollowUps(StripArchive(t)))
}
