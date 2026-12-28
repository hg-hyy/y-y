package transcript

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const thinkingFile = "thinking.json"

// SaveThinking keeps the model's reasoning for a turn beside the transcript,
// not inside its messages: a provider that thinks sends the text once and
// must not be sent it back, so it lives in its own file that only the window
// reads when a chat is opened again.
func (s *Store) SaveThinking(turn int, text string) {
	if s == nil || s.dir == "" || strings.TrimSpace(text) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := maps.Clone(s.readThinkingLocked())
	if all == nil {
		all = map[string]string{}
	}
	all[strconv.Itoa(turn)] = text
	s.writeThinkingLocked(all)
}

// Thinking returns the reasoning kept for a turn, or "" when none was kept.
func (s *Store) Thinking(turn int) string {
	if s == nil || s.dir == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readThinkingLocked()[strconv.Itoa(turn)]
}

// readThinkingLocked loads the turn-to-reasoning map; a missing or broken
// file is an empty map. The parsed map stays on the store until
// thinking.json's size or modification time changes.
func (s *Store) readThinkingLocked() map[string]string {
	path := filepath.Join(s.dir, thinkingFile)
	m := readSideFile(&s.thinkingSide, path, func(raw []byte) map[string]string {
		out := map[string]string{}
		if json.Unmarshal(raw, &out) != nil || out == nil {
			return map[string]string{}
		}
		return out
	})
	if m == nil {
		return map[string]string{}
	}
	return m
}

// writeThinkingLocked writes the map through a temporary file so a crash
// cannot leave a half-written file.
func (s *Store) writeThinkingLocked(all map[string]string) {
	s.thinkingSide.loaded = false
	raw, err := json.Marshal(all)
	if err != nil {
		return
	}
	path := filepath.Join(s.dir, thinkingFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}
