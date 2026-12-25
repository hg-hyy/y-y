package compact

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

// TestFinalizeSummaryCarriesHardFacts checks the hard facts of the previous
// summary come back when the new summary drops them: a line of Constraints
// or Hard Facts whose verbatim value is gone is appended to the same section,
// a line whose label the new summary updated is left alone, and a value the
// new summary still carries is not duplicated.
func TestFinalizeSummaryCarriesHardFacts(t *testing.T) {
	prev := "## Goal\nShip the parser.\n\n" +
		"## Constraints\n- Never touch `internal/app/agent.go` without running its tests.\n- Stay in the workspace.\n\n" +
		"## Hard Facts\n- build: `go test ./internal/compact -count=1`\n- config: `C:\\Users\\Administrator\\.yy\\config.json`\n\n" +
		"## Progress\nDone.\n\n## Files\n- main.go\n\n## Open Questions\nNone.\n\n## Next Steps\nFinish."
	next := "## Goal\nShip the parser.\n\n" +
		"## Constraints\n- Stay in the workspace.\n\n" +
		"## Hard Facts\n- config: `D:\\new\\config.json`\n\n" +
		"## Progress\nThe build command is `go test ./internal/compact -count=1` now.\n\n## Files\n- main.go\n\n## Open Questions\nNone.\n\n## Next Steps\nFinish."
	got := finalizeSummary(next, prev)
	if !strings.Contains(got, "- Never touch `internal/app/agent.go` without running its tests.") {
		t.Fatalf("dropped constraint was not carried over:\n%s", got)
	}
	if strings.Contains(got, "C:\\Users\\Administrator\\.yy\\config.json") {
		t.Fatalf("an updated hard fact was restored over the new value:\n%s", got)
	}
	if n := strings.Count(got, "go test ./internal/compact -count=1"); n != 1 {
		t.Fatalf("a hard fact still present in the new summary appears %d times, want 1:\n%s", n, got)
	}
	// The carried line sits inside its section, not at the end of the text.
	if strings.Index(got, "- Never touch") > strings.Index(got, "## Hard Facts") {
		t.Fatalf("carried constraint landed outside Constraints:\n%s", got)
	}
}

// TestFinalizeSummaryWithoutPrevious checks nothing changes when there is no
// previous summary or the new one already carries every hard fact.
func TestFinalizeSummaryWithoutPrevious(t *testing.T) {
	next := "## Goal\nx\n\n## Constraints\n- a `b`\n\n## Hard Facts\n- none\n\n## Progress\nx\n\n## Files\n- x\n\n## Open Questions\nx\n\n## Next Steps\nx"
	if got := finalizeSummary(next, ""); got != next {
		t.Fatalf("empty previous summary changed the text:\n%s", got)
	}
	prev := "## Goal\nx\n\n## Constraints\n- a `b`\n\n## Hard Facts\n- none\n\n## Progress\nx\n\n## Files\n- x\n\n## Open Questions\nx\n\n## Next Steps\nx"
	if got := finalizeSummary(next, prev); got != next {
		t.Fatalf("identical summary changed the text:\n%s", got)
	}
}

// TestFinalizeSummaryCapsCarriedLines checks the carry-over stays bounded:
// more lost facts than the section cap keeps only the first lines that fit.
func TestFinalizeSummaryCapsCarriedLines(t *testing.T) {
	var b strings.Builder
	b.WriteString("## Hard Facts\n")
	for i := 0; i < maxHardFactLines+10; i++ {
		fmt.Fprintf(&b, "- fact: `tok%02d`\n", i)
	}
	prev := "## Goal\nx\n\n## Constraints\n- a\n\n" + b.String() + "\n## Progress\nx\n\n## Files\n- x\n\n## Open Questions\nx\n\n## Next Steps\nx"
	next := "## Goal\nx\n\n## Constraints\n- a\n\n## Hard Facts\n- none\n\n## Progress\nx\n\n## Files\n- x\n\n## Open Questions\nx\n\n## Next Steps\nx"
	got := finalizeSummary(next, prev)
	n := strings.Count(got, "- fact:")
	if n == 0 || n >= maxHardFactLines+10 {
		t.Fatalf("carried hard facts = %d, want at least one and fewer than all %d", n, maxHardFactLines+10)
	}
	if n > maxHardFactLines {
		t.Fatalf("carried hard facts = %d, want at most the cap %d", n, maxHardFactLines)
	}
}

// TestSummaryCarriesHardFactsAcrossCompactions runs two compactions through
// the Compactor: the second summary drops the previous Hard Facts, and the
// result still names the entry point and the standing constraint.
func TestSummaryCarriesHardFactsAcrossCompactions(t *testing.T) {
	first := "## Goal\nShip it.\n\n## Constraints\n- Never edit `internal/app/agent.go` without running its tests.\n\n" +
		"## Hard Facts\n- entry point: `cmd/yy/main.go`\n\n## Progress\nStarted.\n\n## Files\n- main.go\n\n## Open Questions\nNone.\n\n## Next Steps\nContinue."
	dropped := "## Goal\nShip it.\n\n## Constraints\nNone.\n\n## Hard Facts\n- none\n\n" +
		"## Progress\nMore done.\n\n## Files\n- main.go\n\n## Open Questions\nNone.\n\n## Next Steps\nFinish."
	sum := &scriptedSummarizer{answers: []string{first, dropped}}
	c := New(Config{WindowTokens: 10000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := longHistory()
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil || !res.Compacted {
		t.Fatalf("first compaction: res=%+v err=%v", res, err)
	}
	next := append(append([]*message.Message(nil), out...),
		msg(message.RoleUser, strings.Repeat("new delta line. ", 3000)),
		msg(message.RoleAssistant, "recent answer 2"))
	out2, res2, err := c.Compact(context.Background(), next, false)
	if err != nil || !res2.Compacted {
		t.Fatalf("second compaction: res=%+v err=%v", res2, err)
	}
	s := out2[0].String()
	for _, want := range []string{"internal/app/agent.go", "cmd/yy/main.go"} {
		if !strings.Contains(s, want) {
			t.Fatalf("second summary lost hard fact %q:\n%s", want, s)
		}
	}
}
