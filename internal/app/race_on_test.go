//go:build race

package app

// raceEnabled reports whether the race detector is built in: timing budgets
// measured without it are too tight under -race.
const raceEnabled = true
