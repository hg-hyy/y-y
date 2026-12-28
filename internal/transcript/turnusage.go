package transcript

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strconv"
)

// TurnUsage is what one turn spent: the tokens the model reported, the cost
// they came to and how long the turn took. It is kept per turn beside the
// transcript, as the reasoning and the rating are, so a reply opened again
// still says what it used.
type TurnUsage struct {
	Input      int64 `json:"input,omitempty"`
	Output     int64 `json:"output,omitempty"`
	Cached     int64 `json:"cached,omitempty"`
	Reasoning  int64 `json:"reasoning,omitempty"`
	CostMicros int64 `json:"cost_micros,omitempty"`
	CostKnown  bool  `json:"cost_known,omitempty"`
	ElapsedMS  int64 `json:"elapsed_ms,omitempty"`
	// ModelMS and ToolMS are the time the turn spent in model calls and in
	// tool calls, in milliseconds.
	ModelMS int64 `json:"model_ms,omitempty"`
	ToolMS  int64 `json:"tool_ms,omitempty"`
}

// Tokens is what the turn used: the tokens sent plus the tokens generated.
func (u TurnUsage) Tokens() int64 { return u.Input + u.Output }

const turnUsageFile = "usage.json"

// SaveTurnUsage keeps what a turn spent beside the transcript, so a chat
// opened again shows the same numbers under its replies.
func (s *Store) SaveTurnUsage(turn int, u TurnUsage) {
	if s == nil || s.dir == "" || turn <= 0 {
		return
	}
	if u.Input == 0 && u.Output == 0 && u.Cached == 0 && u.Reasoning == 0 &&
		u.CostMicros == 0 && u.ElapsedMS == 0 && u.ModelMS == 0 && u.ToolMS == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := maps.Clone(s.readTurnUsageLocked())
	if all == nil {
		all = map[string]TurnUsage{}
	}
	all[strconv.Itoa(turn)] = u
	s.writeTurnUsageLocked(all)
}

// TurnUsage returns what a turn spent, or the zero value when nothing was
// kept for it.
func (s *Store) TurnUsage(turn int) TurnUsage {
	if s == nil || s.dir == "" || turn <= 0 {
		return TurnUsage{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readTurnUsageLocked()[strconv.Itoa(turn)]
}

// TurnSides returns the per-turn usage, rating and reasoning maps as they
// stand on disk, read once so rebuilding a chat's turns does not stat each
// side file for every turn. The maps are copies the caller may keep.
func (s *Store) TurnSides() (map[string]TurnUsage, map[string]string, map[string]string) {
	if s == nil || s.dir == "" {
		return nil, nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.readTurnUsageLocked()), maps.Clone(s.readFeedbackLocked()), maps.Clone(s.readThinkingLocked())
}

// readTurnUsageLocked loads the turn-to-usage map; a missing or broken file
// is an empty map. The parsed map stays on the store until usage.json's size
// or modification time changes, so rebuilding a chat's turns reads the file
// once instead of once per turn.
func (s *Store) readTurnUsageLocked() map[string]TurnUsage {
	path := filepath.Join(s.dir, turnUsageFile)
	m := readSideFile(&s.usageSide, path, func(raw []byte) map[string]TurnUsage {
		out := map[string]TurnUsage{}
		if json.Unmarshal(raw, &out) != nil || out == nil {
			return map[string]TurnUsage{}
		}
		return out
	})
	if m == nil {
		return map[string]TurnUsage{}
	}
	return m
}

// writeTurnUsageLocked writes the map through a temporary file so a crash
// cannot leave a half-written file.
func (s *Store) writeTurnUsageLocked(all map[string]TurnUsage) {
	s.usageSide.loaded = false
	raw, err := json.Marshal(all)
	if err != nil {
		return
	}
	path := filepath.Join(s.dir, turnUsageFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}
