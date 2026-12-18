package app

import "math"

// costConfig is the per-turn cost cap.
type costConfig struct {
	// MaxPerTurnUSD is the most one user turn may cost in US dollars; zero
	// or unset means no cap.
	MaxPerTurnUSD float64 `json:"max_per_turn_usd,omitempty"`
}

// maxPerTurnMicros is the turn's cost cap in micro-dollars, 0 when none.
func (c costConfig) maxPerTurnMicros() int64 {
	if c.MaxPerTurnUSD <= 0 {
		return 0
	}
	return int64(math.Round(c.MaxPerTurnUSD * 1e6))
}
