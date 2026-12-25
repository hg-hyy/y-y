// Main-line brief for a side chat: Seed turns the main chat's history into a
// small, budgeted brief (goal, what is done and open, recent turns, files
// touched) so a side chat can start with the context of the work without
// copying the transcript. It is a pure function over the history: the latest
// seven-section summary is the base when there is one, tool results are dropped
// and tool calls collapse to one line each, and the budgets are hard: the
// goal is never dropped (it is shortened only when it alone is over budget),
// recent turns are dropped oldest first, and files from the tail.
package compact

import (
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

const (
	// DefaultSeedBudget is the brief's token budget when SeedConfig names
	// none; MinSeedBudget and MaxSeedBudget clamp it.
	DefaultSeedBudget = 6000
	MinSeedBudget     = 2000
	MaxSeedBudget     = 16000
	// defaultSeedTurns is how many of the newest turns are quoted, and
	// defaultSeedFiles how many paths are listed.
	defaultSeedTurns = 6
	defaultSeedFiles = 20
	// defaultSeedQuote is how many runes one quoted message keeps.
	defaultSeedQuote = 600
	// seedHeadingReserve is taken off the budget for the four section
	// headings, blank lines and cut markers.
	seedHeadingReserve = 60
)

// SeedConfig tunes one brief. Zero fields take the defaults.
type SeedConfig struct {
	// BudgetTokens is the brief's whole token budget: default 6000, clamped
	// to 2000..16000.
	BudgetTokens int
	// RecentTurns is how many of the newest turns are quoted: default 6.
	RecentTurns int
	// MaxFiles is how many paths the file list may name: default 20.
	MaxFiles int
	// MaxQuoteRune is how many runes one quoted user or assistant message
	// keeps: default 600.
	MaxQuoteRune int
}

// SeedStats says what one Seed call produced and what it had to drop.
type SeedStats struct {
	// Tokens is the estimated token count of the brief.
	Tokens int
	// Turns is how many recent turns the brief quotes.
	Turns int
	// Files is how many paths the file list names.
	Files int
	// DroppedTurns is how many recent turns were left out for the budget.
	DroppedTurns int
	// HadSummary is whether the brief was built on a [Summary] message.
	HadSummary bool
	// TruncatedGoal is whether the goal section alone was over its quota and
	// had to be shortened.
	TruncatedGoal bool
}

// seedTurn is one quoted turn of the main chat: the user's text, the
// assistant's text and the tool calls as one line each.
type seedTurn struct {
	user      string
	assistant string
	tools     []string
}

// Seed builds the main-line brief of items: at most BudgetTokens, with the
// goal kept as the hard anchor. Empty history (a chat that has not started)
// gives an empty brief and zero stats.
func Seed(items []*message.Message, cfg SeedConfig) (string, SeedStats) {
	var stats SeedStats
	budget := clampSeedBudget(cfg.BudgetTokens)
	recentTurns := cfg.RecentTurns
	if recentTurns <= 0 {
		recentTurns = defaultSeedTurns
	}
	maxFiles := cfg.MaxFiles
	if maxFiles <= 0 {
		maxFiles = defaultSeedFiles
	}
	quote := cfg.MaxQuoteRune
	if quote <= 0 {
		quote = defaultSeedQuote
	}
	summary, files := inspectSeed(items)
	stats.HadSummary = summary != nil

	goal := seedGoal(items, summary, quote)
	done := seedDone(summary)
	turns := seedRecentTurns(items, quote)
	if goal == "" && done == "" && len(turns) == 0 {
		return "", stats
	}

	avail := budget - seedHeadingReserve
	if avail < 100 {
		avail = 100
	}
	goalQuota := avail / 4
	doneQuota := avail / 4
	filesQuota := avail / 12
	turnsQuota := avail - goalQuota - doneQuota - filesQuota

	if goal == "" {
		goal = "(the main chat has not started yet)"
	}
	if tokenLen(goal) > goalQuota {
		goal = trimTextToTokens(goal, goalQuota) + "\n…" + "(goal shortened to fit the brief)"
		stats.TruncatedGoal = true
	}
	if done == "" {
		done = "(no summary yet; see the recent turns)"
	}
	if tokenLen(done) > doneQuota {
		done = trimLinesToTokens(done, doneQuota)
	}

	// Recent turns, newest first until the quota is reached; the oldest of
	// the quoted turns go first when the budget is tight.
	kept := make([]seedTurn, 0, recentTurns)
	used := 0
	for i := len(turns) - 1; i >= 0 && len(kept) < recentTurns; i-- {
		block := renderSeedTurn(turns[i])
		t := tokenLen(block)
		if used+t > turnsQuota {
			if len(kept) == 0 {
				// The newest turn alone is over the quota: shorten it so
				// the brief still ends with the latest exchange.
				kept = append(kept, turns[i])
				used = turnsQuota
			}
			break
		}
		kept = append(kept, turns[i])
		used += t
	}
	stats.Turns = len(kept)
	stats.DroppedTurns = len(turns) - len(kept)
	// kept was built newest first; render oldest first.
	recentBlocks := make([]string, 0, len(kept))
	for i := len(kept) - 1; i >= 0; i-- {
		block := renderSeedTurn(kept[i])
		if stats.DroppedTurns > 0 || tokenLen(block) > turnsQuota {
			// The newest turn when it alone overflows, or any kept turn
			// after dropping older ones: keep it inside the quota.
			if tokenLen(block) > turnsQuota {
				block = trimTextToTokens(block, turnsQuota)
			}
		}
		recentBlocks = append(recentBlocks, block)
	}
	recent := strings.Join(recentBlocks, "\n")
	if recent == "" {
		recent = "(no turns yet)"
	}

	fileLines := seedFileLines(files, maxFiles, filesQuota)
	stats.Files = len(fileLines)
	filesText := strings.Join(fileLines, "\n")
	if filesText == "" {
		filesText = "(no files yet)"
	}

	brief := "## " + "Main goal" + "\n" + goal +
		"\n\n## " + "Done and open" + "\n" + done +
		"\n\n## " + "Recent turns" + "\n" + recent +
		"\n\n## " + "Files involved" + "\n" + filesText
	stats.Tokens = tokenLen(brief)
	return brief, stats
}

// clampSeedBudget keeps a brief budget in MinSeedBudget..MaxSeedBudget, with
// zero taking DefaultSeedBudget.
func clampSeedBudget(b int) int {
	if b <= 0 {
		return DefaultSeedBudget
	}
	if b < MinSeedBudget {
		return MinSeedBudget
	}
	if b > MaxSeedBudget {
		return MaxSeedBudget
	}
	return b
}
