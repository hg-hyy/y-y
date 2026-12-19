package app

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
	// threshold. Off unless set.
	Tiers *bool `json:"tiers,omitempty"`
}

// enabled reports whether automatic compaction is on: it is on unless the
// config turned it off explicitly.
func (c compactionConfig) enabled() bool { return c.Enabled == nil || *c.Enabled }

// tiers reports whether the three-layer budget is on; it is off unless set.
func (c compactionConfig) tiers() bool { return c.Tiers != nil && *c.Tiers }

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
