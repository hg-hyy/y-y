package app

import "yy/internal/compact"

// DefaultCompactPercent is the share of the context window at which automatic
// compaction runs when the config names none: 75%, which leaves the last
// quarter of the window for the next answer and the summary call.
const DefaultCompactPercent = 75

// compactionConfig is the fallback summary: on by default at 75% of the
// window (set "enabled": false to turn it off), with the window taken from
// the model table when Window is zero.
type compactionConfig struct {
	Enabled          *bool `json:"enabled,omitempty"`
	Percent          int   `json:"percent,omitempty"`
	Window           int   `json:"window,omitempty"`
	ReserveTokens    int   `json:"reserve_tokens,omitempty"`
	KeepRecentTokens int   `json:"keep_recent_tokens,omitempty"`
	// Tiers turns on the three-layer budget (prune old tool results at 50%,
	// summarize at 70%, hard-collapse at 90%) instead of the single summary
	// threshold. On by default; set false for the single threshold.
	Tiers *bool `json:"tiers,omitempty"`
	// PrunePercent, SummaryPercent and CollapsePercent override the three
	// tier thresholds (share of the window in percent, 5 to 99); zero keeps
	// the defaults 50, 70 and 90.
	PrunePercent    int `json:"prune_percent,omitempty"`
	SummaryPercent  int `json:"summary_percent,omitempty"`
	CollapsePercent int `json:"collapse_percent,omitempty"`
	// ProtectTurns is how many of the newest turns keep their tool results
	// whole when pruning; zero keeps the default 2.
	ProtectTurns int `json:"protect_turns,omitempty"`
}

// enabled reports whether automatic compaction is on: it is on unless the
// config turned it off explicitly.
func (c compactionConfig) enabled() bool { return c.Enabled == nil || *c.Enabled }

// tiers reports whether the three-layer budget is on: it is on unless the
// config turned it off explicitly.
func (c compactionConfig) tiers() bool { return c.Tiers == nil || *c.Tiers }

// prunePercent, summaryPercent and collapsePercent are the configured tier
// thresholds, each clamped to 5..99 with the compact package's default when
// unset.
func (c compactionConfig) prunePercent() int {
	return clampTierPercent(c.PrunePercent, compact.TierPrunePercent)
}

func (c compactionConfig) summaryPercent() int {
	return clampTierPercent(c.SummaryPercent, compact.TierSummaryPercent)
}

func (c compactionConfig) collapsePercent() int {
	return clampTierPercent(c.CollapsePercent, compact.TierCollapsePercent)
}

// protectTurns is how many of the newest turns pruning leaves whole; zero
// keeps the default 2.
func (c compactionConfig) protectTurns() int {
	if c.ProtectTurns > 0 {
		return c.ProtectTurns
	}
	return 2
}

// clampTierPercent keeps a tier threshold in 5..99, else the default.
func clampTierPercent(v, def int) int {
	if v >= 5 && v <= 99 {
		return v
	}
	return def
}

// threshold is the share of the window, in percent, at which automatic
// compaction runs: Percent when it is between 50 and 95, else
// DefaultCompactPercent.
func (c compactionConfig) threshold() int { return clampCompactPercent(c.Percent) }

// clampCompactPercent keeps a threshold in the range the config accepts,
// 50 to 95, else DefaultCompactPercent.
func clampCompactPercent(p int) int {
	if p >= 50 && p <= 95 {
		return p
	}
	return DefaultCompactPercent
}

// reserveFor is the room left for the next answer on a window: the
// configured ReserveTokens when set, else the room the threshold leaves; zero
// keeps the compact package's default reserve.
func (c compactionConfig) reserveFor(window int) int {
	if c.ReserveTokens > 0 {
		return c.ReserveTokens
	}
	if window > 0 {
		return window * (100 - c.threshold()) / 100
	}
	return 0
}
