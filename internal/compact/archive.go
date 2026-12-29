// Archive pointer: the messages compaction removes are written to a local
// archive file, and the summary carries a <compaction_archives> block naming
// it, so the model knows the summary is lossy and where exact paths,
// commands, errors and tool outputs can still be looked up.
package compact

import (
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/shown"
)

// ArchiveTag opens and closes the block a summary carries naming the files
// that hold the messages compaction removed. The tag lives in internal/shown
// so every display exit filters the same marker.
const ArchiveTag = shown.ArchiveTag

// WithArchivePointer appends a <compaction_archives> block to the summary
// message of items, naming paths where the removed messages are kept. It
// returns items unchanged when there is no summary, no path is given, or the
// summary already names an archive (so a second pass never duplicates it).
func WithArchivePointer(items []*message.Message, paths []string) []*message.Message {
	var clean []string
	for _, p := range paths {
		if p = strings.TrimSpace(p); p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return items
	}
	for i, m := range items {
		if m == nil {
			continue
		}
		text := m.String()
		if !strings.HasPrefix(text, "[Summary]\n") {
			continue
		}
		if strings.Contains(text, "<"+ArchiveTag+">") {
			return items
		}
		out := append([]*message.Message(nil), items...)
		out[i] = appendSummaryText(m, "\n\n"+archiveBlock(clean))
		return out
	}
	return items
}

// archiveBlock renders the block naming paths.
func archiveBlock(paths []string) string {
	var b strings.Builder
	b.WriteString("<" + ArchiveTag + ">\n")
	b.WriteString("Older messages removed from this chat are archived at:\n")
	for _, p := range paths {
		b.WriteString("- " + p + "\n")
	}
	b.WriteString("The summary above is lossy: for an exact path, command, error or tool output, search the archive file (grep or Read it) instead of relying on the summary.\n")
	b.WriteString("</" + ArchiveTag + ">")
	return b.String()
}

// appendSummaryText clones m and appends suffix to its text content.
func appendSummaryText(m *message.Message, suffix string) *message.Message {
	clone := m.Clone()
	for i, c := range clone.Contents {
		if tc, ok := c.(*message.TextContent); ok && tc != nil {
			n := *tc
			n.Text = strings.TrimRight(n.Text, "\n") + suffix
			clone.Contents[i] = &n
			return clone
		}
	}
	return clone
}
