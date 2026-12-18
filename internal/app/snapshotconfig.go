// The snapshot quota setting: how many turn snapshots each chat keeps for
// /undo, kept in config.json under "snapshot".
package app

import (
	"strconv"
	"strings"

	"yy/internal/snapshot"
)

// snapshotConfig is how many turn snapshots each chat keeps for /undo.
type snapshotConfig struct {
	// KeepTurns is the number of turn snapshots a chat keeps; unset uses
	// snapshot.KeepTurns.
	KeepTurns *int `json:"keep_turns,omitempty"`
}

// snapshotKeep is how many turn snapshots a chat keeps.
func (c config) snapshotKeep() int {
	if c.Snapshot.KeepTurns != nil {
		return snapshot.ClampKeep(*c.Snapshot.KeepTurns)
	}
	return snapshot.KeepTurns
}

// snapshotKeepForm reads the snapshot quota input: empty means the default
// (nil), and anything but a whole number from MinKeepTurns to MaxKeepTurns is
// refused.
func snapshotKeepForm(raw string) (*int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < snapshot.MinKeepTurns || n > snapshot.MaxKeepTurns {
		return nil, false
	}
	return &n, true
}
