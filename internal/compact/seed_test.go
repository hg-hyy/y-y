package compact

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

func seedMsg(role message.Role, text string) *message.Message {
	m := message.NewText(text)
	m.Role = role
	return m
}

func seedToolCall(id, name, args string) *message.Message {
	return &message.Message{Role: message.RoleAssistant, Contents: message.Contents{
		&message.FunctionCallContent{CallID: id, Name: name, Arguments: args},
	}}
}

func seedToolResult(id, text string) *message.Message {
	return &message.Message{Role: message.RoleTool, Contents: message.Contents{
		&message.FunctionResultContent{CallID: id, Result: text},
	}}
}

const seedSummaryBody = "## Goal\nShip the side chat without polluting the main chat.\n\n" +
	"## Constraints\nStay read-only; never touch the main transcript.\n\n" +
	"## Progress\n- Brief builder written.\n- UI pending.\n\n" +
	"## Files\n- internal/app/side.go\n\n## Open Questions\n- None.\n\n" +
	"## Next Steps\n- Wire the banner."

func seedHistory(turns int) []*message.Message {
	var items []*message.Message
	items = append(items, seedMsg(message.RoleUser, "<context>\nproject notes here\n</context>\n\nfix the login bug"))
	for i := 0; i < turns; i++ {
		items = append(items,
			seedMsg(message.RoleUser, fmt.Sprintf("turn %d user %s", i+1, strings.Repeat("u", 300))),
			seedMsg(message.RoleAssistant, fmt.Sprintf("turn %d assistant %s", i+1, strings.Repeat("a", 700))),
		)
	}
	return items
}

// TestSeedEmptyHistory checks a chat that has not started gives an empty
// brief and zero stats.
func TestSeedEmptyHistory(t *testing.T) {
	for _, items := range [][]*message.Message{nil, {}} {
		brief, stats := Seed(items, SeedConfig{})
		if brief != "" || stats.Tokens != 0 || stats.Turns != 0 || stats.HadSummary {
			t.Fatalf("empty history brief = %q stats = %+v, want empty and zero", brief, stats)
		}
	}
}

// TestSeedBudgetAndGoalAnchor checks a long history with a [Summary] is cut
// to the budget: the goal stays whole (hard anchor), only the newest turns
// are quoted (oldest dropped), and the total stays under the 6000-token
// default budget.
func TestSeedBudgetAndGoalAnchor(t *testing.T) {
	items := append([]*message.Message{
		seedMsg(message.RoleAssistant, "[Summary]\n"+seedSummaryBody),
	}, seedHistory(30)...)
	brief, stats := Seed(items, SeedConfig{})
	if !stats.HadSummary {
		t.Fatal("stats.HadSummary = false, want true")
	}
	if stats.Tokens > DefaultSeedBudget || tokenLen(brief) > DefaultSeedBudget {
		t.Fatalf("brief is %d tokens (stats %d), over the %d budget", tokenLen(brief), stats.Tokens, DefaultSeedBudget)
	}
	if stats.Tokens != tokenLen(brief) {
		t.Fatalf("stats.Tokens = %d, want the brief's %d", stats.Tokens, tokenLen(brief))
	}
	if stats.Turns != defaultSeedTurns || stats.DroppedTurns != 31-defaultSeedTurns {
		t.Fatalf("turns = %d dropped = %d, want %d kept of 31", stats.Turns, stats.DroppedTurns, defaultSeedTurns)
	}
	if stats.TruncatedGoal {
		t.Fatal("goal was marked truncated although it fits")
	}
	for _, want := range []string{
		"## Main goal",
		"Ship the side chat without polluting the main chat.",
		"Stay read-only; never touch the main transcript.",
		"## Done and open",
		"Brief builder written.",
		"## Recent turns",
		"turn 30 user",
		"## Files involved",
	} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief missing %q:/n%s", want, brief)
		}
	}
	if strings.Contains(brief, "turn 1 user") {
		t.Fatalf("the oldest turn was quoted although the budget dropped it:/n%s", brief)
	}
}

// TestSeedGoalNeverDropped checks the goal is the hard anchor: when the goal
// alone is over its quota it is shortened with a marker, never removed, and
// the brief still fits the minimum 2000-token budget.
func TestSeedGoalNeverDropped(t *testing.T) {
	bigGoal := "## Goal\n" + strings.Repeat("目标很长", 2000) + "\n\n## Constraints\nNone.\n\n## Other\nx"
	items := []*message.Message{
		seedMsg(message.RoleAssistant, "[Summary]\n"+bigGoal),
		seedMsg(message.RoleUser, "recent question"),
		seedMsg(message.RoleAssistant, "recent answer"),
	}
	brief, stats := Seed(items, SeedConfig{BudgetTokens: 500}) // clamped to 2000
	if stats.Tokens > MinSeedBudget || tokenLen(brief) > MinSeedBudget {
		t.Fatalf("brief is %d tokens, over the clamped minimum %d", stats.Tokens, MinSeedBudget)
	}
	if !strings.Contains(brief, "## Main goal") || !strings.Contains(brief, "目标很长") {
		t.Fatalf("the goal anchor is missing:/n%.300s", brief)
	}
	if !stats.TruncatedGoal || !strings.Contains(brief, "goal shortened") {
		t.Fatalf("a goal over quota was not marked as shortened (stats %+v):\n%.300s", stats, brief)
	}
	if !strings.Contains(brief, "recent answer") {
		t.Fatalf("recent turn missing from brief:/n%.400s", brief)
	}
	if got := clampSeedBudget(0); got != DefaultSeedBudget {
		t.Fatalf("clampSeedBudget(0) = %d, want %d", got, DefaultSeedBudget)
	}
	if got := clampSeedBudget(99999); got != MaxSeedBudget {
		t.Fatalf("clampSeedBudget(99999) = %d, want %d", got, MaxSeedBudget)
	}
	if got := clampSeedBudget(500); got != MinSeedBudget {
		t.Fatalf("clampSeedBudget(500) = %d, want %d", got, MinSeedBudget)
	}
}

// TestSeedNoSummaryFallback checks a chat without a summary falls back to its
// first real prompt as the goal (the <context> block stripped), marks no
// summary, and trims the recent turns to the default six.
func TestSeedNoSummaryFallback(t *testing.T) {
	items := seedHistory(50)
	brief, stats := Seed(items, SeedConfig{})
	if stats.HadSummary {
		t.Fatal("HadSummary = true for a history without [Summary]")
	}
	if stats.TruncatedGoal {
		t.Fatal("a short first prompt was marked truncated")
	}
	if stats.DroppedTurns == 0 || stats.Turns > defaultSeedTurns {
		t.Fatalf("turns = %d dropped = %d, want at most %d quoted of 50", stats.Turns, stats.DroppedTurns, defaultSeedTurns)
	}
	if !strings.Contains(brief, "fix the login bug") {
		t.Fatalf("goal missing the first prompt:/n%s", brief)
	}
	if strings.Contains(brief, "project notes here") {
		t.Fatalf("the <context> block leaked into the goal:/n%s", brief)
	}
	if !strings.Contains(brief, "no summary yet") {
		t.Fatalf("the no-summary placeholder is missing:/n%s", brief)
	}
}

// TestSeedDropsToolResultsAndListsFiles checks tool results never enter the
// brief, tool calls collapse to one line, and the file list counts the paths
// in tool arguments (most touched first).
func TestSeedDropsToolResultsAndListsFiles(t *testing.T) {
	items := []*message.Message{
		seedMsg(message.RoleUser, "investigate the parser"),
		seedMsg(message.RoleAssistant, "Let me look."),
		seedToolCall("c1", "read_file", `{"path":"internal/app/x.go"}`),
		seedToolResult("c1", "TOOLRESULT-LONG-"+strings.Repeat("z", 4000)),
		seedToolCall("c2", "read_file", `{"path":"internal/app/x.go"}`),
		seedToolResult("c2", "TOOLRESULT-SECOND"),
		seedToolCall("c3", "edit_file", `{"path":"internal/app/x.go","old_text":"a"}`),
		seedToolResult("c3", "Wrote x.go"),
		seedToolCall("c4", "bash", `{"command":"go test ./internal/app"}`),
		seedToolResult("c4", "ok"),
		seedToolCall("c5", "write_file", `{"path":"docs/notes.md","content":"x"}`),
		seedToolResult("c5", "Wrote notes.md"),
		seedMsg(message.RoleAssistant, "The parser is fine."),
	}
	brief, stats := Seed(items, SeedConfig{})
	if strings.Contains(brief, "TOOLRESULT") {
		t.Fatalf("tool results leaked into the brief:/n%s", brief)
	}
	for _, want := range []string{
		"read_file internal/app/x.go",
		"edit_file internal/app/x.go",
		"bash go test ./internal/app",
		"write_file docs/notes.md",
		"- internal/app/x.go (×3)",
		"- docs/notes.md",
	} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief missing %q:/n%s", want, brief)
		}
	}
	if stats.Files != 2 {
		t.Fatalf("stats.Files = %d, want 2", stats.Files)
	}
	// The most-touched file comes first in the list.
	if strings.Index(brief, "internal/app/x.go (×3)") > strings.Index(brief, "- docs/notes.md") {
		t.Fatalf("file list is not ordered by count:/n%s", brief)
	}
}

// TestSeedSmallBudgetKeepsNewestTurn checks a budget that fits only one turn
// shortens that newest turn instead of dropping it, and the brief still fits.
func TestSeedSmallBudgetKeepsNewestTurn(t *testing.T) {
	var items []*message.Message
	items = append(items,
		seedMsg(message.RoleUser, "first question"),
		seedMsg(message.RoleAssistant, "first answer"),
		seedMsg(message.RoleAssistant, "[Summary]\n## Goal\nkeep me\n\n## Progress\nstep"),
		seedMsg(message.RoleUser, "newest question "+strings.Repeat("q", 20000)),
		seedMsg(message.RoleAssistant, "newest answer "+strings.Repeat("a", 20000)),
	)
	brief, stats := Seed(items, SeedConfig{BudgetTokens: 2000})
	if stats.Tokens > MinSeedBudget {
		t.Fatalf("brief is %d tokens, over 2000", stats.Tokens)
	}
	if !strings.Contains(brief, "newest question") {
		t.Fatalf("the newest turn was dropped instead of shortened:/n%.400s", brief)
	}
	if !strings.Contains(brief, "keep me") {
		t.Fatalf("goal lost:/n%.400s", brief)
	}
	if !strings.Contains(brief, "…") {
		t.Fatalf("the shortened turn has no cut marker:/n%.400s", brief)
	}
}
