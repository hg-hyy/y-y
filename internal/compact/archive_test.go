package compact

import (
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

// TestWithArchivePointerAppendsBlockOnce checks the summary names the
// archive file inside a <compaction_archives> block, the original history is
// not mutated, and a second call never adds a second block.
func TestWithArchivePointerAppendsBlockOnce(t *testing.T) {
	items := []*message.Message{
		msg(message.RoleUser, "older question"),
		msg(message.RoleAssistant, "[Summary]\n## Goal\nKeep going."),
		msg(message.RoleUser, "recent question"),
	}
	out := WithArchivePointer(items, []string{"/chats/1/transcript.archive.jsonl"})
	if len(out) != len(items) {
		t.Fatalf("item count changed: %d -> %d", len(items), len(out))
	}
	text := out[1].String()
	if !strings.HasPrefix(text, "[Summary]\n## Goal\nKeep going.") {
		t.Fatalf("summary prefix changed:\n%s", text)
	}
	for _, want := range []string{"<compaction_archives>", "</compaction_archives>", "- /chats/1/transcript.archive.jsonl", "lossy"} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary is missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(items[1].String(), "compaction_archives") {
		t.Fatalf("the caller's history was mutated:\n%s", items[1].String())
	}
	again := WithArchivePointer(out, []string{"/chats/1/transcript.archive.jsonl"})
	if n := strings.Count(again[1].String(), "<compaction_archives>"); n != 1 {
		t.Fatalf("archive block appears %d times after a second pass, want 1", n)
	}
}

// TestWithArchivePointerNoSummary checks nothing changes without a summary
// message or without a path.
func TestWithArchivePointerNoSummary(t *testing.T) {
	items := []*message.Message{msg(message.RoleUser, "hello"), msg(message.RoleAssistant, "hi")}
	if out := WithArchivePointer(items, []string{"/a.jsonl"}); len(out) != 2 || out[0].String() != "hello" {
		t.Fatalf("history without a summary was changed: %v", out)
	}
	withSummary := []*message.Message{msg(message.RoleAssistant, "[Summary]\n## Goal\nx")}
	if out := WithArchivePointer(withSummary, nil); strings.Contains(out[0].String(), "compaction_archives") {
		t.Fatalf("empty path list added a block:\n%s", out[0].String())
	}
}
