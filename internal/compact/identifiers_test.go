package compact

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

func TestSummaryPromptsShareAnchorsAndSevenSections(t *testing.T) {
	for _, p := range []string{SummaryPrompt, IncrementalSummaryPrompt} {
		for _, want := range []string{summaryAnchorRules, "search_chats", "SKILL.md", "outputs/", "delegated"} {
			if !strings.Contains(p, want) {
				t.Fatalf("prompt missing anchor %q", want)
			}
		}
	}
	wantSections := []string{"Goal", "Constraints", "Hard Facts", "Progress", "Files", "Open Questions", "Next Steps"}
	if strings.Join(SummarySections, "|") != strings.Join(wantSections, "|") {
		t.Fatalf("SummarySections changed: %v", SummarySections)
	}
}

func TestIdentifiersBlockExtractsDedupesAndCaps(t *testing.T) {
	m1 := message.NewText("first use of `internal/app/context.go` and `v0.2.2`, hash `9f3a7c1d2` and https://example.com/issues/4821; ordinary words plain here")
	m2 := message.NewText("latest mention of `internal/app/context.go` plus branch `feat/table-panel`")
	b := identifiersBlock([]*message.Message{m1, m2})
	if b == "" || !strings.HasPrefix(b, "<identifiers>\n") || !strings.HasSuffix(b, "</identifiers>") {
		t.Fatalf("malformed identifiers block: %q", b)
	}
	if strings.Count(b, "- `internal/app/context.go`") > 0 {
		// Values are bare (not double-backticked) — check count of the entry prefix below instead.
		t.Fatal("unexpected formatting")
	}
	if strings.Count(b, "internal/app/context.go — ") != 1 {
		t.Fatalf("duplicate identifier entry not merged: %s", b)
	}
	if !strings.Contains(b, "internal/app/context.go — latest mention") {
		t.Fatalf("latest mention context not kept: %s", b)
	}
	for _, want := range []string{"https://example.com/issues/4821", "9f3a7c1d2", "v0.2.2", "feat/table-panel"} {
		if !strings.Contains(b, want) {
			t.Fatalf("missing identifier %q in block:\n%s", want, b)
		}
	}
	if strings.Contains(b, "ordinary — ") {
		t.Fatalf("ordinary prose leaked into identifiers: %s", b)
	}
	if identifiersBlock([]*message.Message{message.NewText("just plain prose with no handles")}) != "" {
		t.Fatal("plain prose should produce empty block (byte-identical prompt)")
	}
	// Cap at 200 entries.
	var many strings.Builder
	for i := 0; i < 250; i++ {
		fmt.Fprintf(&many, "`pkg/file%03d.go` ", i)
	}
	manyB := identifiersBlock([]*message.Message{message.NewText(many.String())})
	if got := strings.Count(manyB, "\n- "); got != maxIdentifiers {
		t.Fatalf("cap count = %d, want %d", got, maxIdentifiers)
	}
}

type captureSummarizer struct {
	got []*message.Message
}

func (c *captureSummarizer) Summarize(ctx context.Context, msgs []*message.Message) (string, error) {
	c.got = msgs
	var b strings.Builder
	for _, s := range SummarySections {
		fmt.Fprintf(&b, "## %s\nok\n", s)
	}
	return b.String(), nil
}

func TestStructuredSummarizerAddsIdentifiersOnlyOnFirstSummary(t *testing.T) {
	sys := message.NewText(SummaryPrompt)
	sys.Role = message.RoleSystem
	user := message.NewText("build path `/src/project/widget.go` failed")
	cs := &captureSummarizer{}
	s := &structuredSummarizer{inner: cs}
	if _, err := s.Summarize(context.Background(), []*message.Message{sys, user}); err != nil {
		t.Fatal(err)
	}
	promptText := cs.got[0].String()
	if !strings.Contains(promptText, "<identifiers>") || !strings.Contains(promptText, "/src/project/widget.go") {
		t.Fatalf("first summary request lacks identifiers block: %s", promptText)
	}
	// Incremental request carries previous summary; do not re-inject first-time list.
	prevSum := message.NewText("[Summary]\n## Goal\nkeep\n## Constraints\nx\n## Hard Facts\nx\n## Progress\nx\n## Files\nx\n## Open Questions\nx\n## Next Steps\nx\n")
	prevSum.Role = message.RoleAssistant
	cs2 := &captureSummarizer{}
	s2 := &structuredSummarizer{inner: cs2}
	if _, err := s2.Summarize(context.Background(), []*message.Message{sys, prevSum, user}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cs2.got[0].String(), "<identifiers>") {
		t.Fatal("incremental summary should not re-attach first-summary identifiers block")
	}
	if !strings.Contains(cs2.got[0].String(), "Previous summary") {
		t.Fatal("incremental summary lost Previous summary prompt")
	}
}
