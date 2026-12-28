package transcript

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const feedbackFile = "feedback.json"

// SaveFeedback keeps the reader's rating of a turn's reply ("up" or "down";
// "" clears it) beside the transcript, as the reasoning is kept, so a chat
// opened again still shows the thumb the reader gave.
func (s *Store) SaveFeedback(turn int, value string) {
	if s == nil || s.dir == "" || turn <= 0 {
		return
	}
	value = strings.TrimSpace(value)
	if value != "up" && value != "down" {
		value = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := maps.Clone(s.readFeedbackLocked())
	if all == nil {
		all = map[string]string{}
	}
	key := strconv.Itoa(turn)
	if value == "" {
		if _, ok := all[key]; !ok {
			return
		}
		delete(all, key)
	} else {
		all[key] = value
	}
	s.writeFeedbackLocked(all)
}

// Feedback returns the rating kept for a turn: "up", "down", or "" when the
// reader gave none.
func (s *Store) Feedback(turn int) string {
	if s == nil || s.dir == "" || turn <= 0 {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readFeedbackLocked()[strconv.Itoa(turn)]
}

// readFeedbackLocked loads the turn-to-rating map; a missing or broken file
// is an empty map. The parsed map stays on the store until feedback.json's
// size or modification time changes.
func (s *Store) readFeedbackLocked() map[string]string {
	path := filepath.Join(s.dir, feedbackFile)
	m := readSideFile(&s.feedbackSide, path, func(raw []byte) map[string]string {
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

// writeFeedbackLocked writes the map through a temporary file so a crash
// cannot leave a half-written file.
func (s *Store) writeFeedbackLocked(all map[string]string) {
	s.feedbackSide.loaded = false
	raw, err := json.Marshal(all)
	if err != nil {
		return
	}
	path := filepath.Join(s.dir, feedbackFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}
