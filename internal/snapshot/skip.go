// Skipped turns: when a turn's snapshot cannot be taken (a file over
// MaxFileBytes, too many files, too much data, a copy error) yy writes a
// signed marker under the chat's skipped folder. /undo never walks past a
// skipped turn: restoring an older snapshot would delete files the skipped
// turn created and cannot put back. /diff lists the skipped turns so the
// person can see the chat has no undo across them.
package snapshot

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"yy/internal/seal"
)

// Skip is one turn whose snapshot could not be taken: which chat and turn,
// which attempt (0 for the first try), when it failed, the workspace folder
// it was taken in and why it failed. Root is empty on markers written before
// yy recorded it.
type Skip struct {
	Session string    `json:"session"`
	Turn    int       `json:"turn"`
	Attempt int       `json:"attempt,omitempty"`
	At      time.Time `json:"at"`
	Reason  string    `json:"reason"`
	Root    string    `json:"root,omitempty"`
	Sig     string    `json:"sig,omitempty"`
}

// UndoRefused reports that an undo was not attempted because it would have
// deleted files of a newer turn whose changes yy has no snapshot for.
type UndoRefused struct {
	// Turn is the snapshot the undo would have started from.
	Turn int
	// Gap is the newer turn with no snapshot.
	Gap int
	// Reason says why the gap turn has no snapshot, when known.
	Reason string
	// Stale marks a refusal from the chat's newest turn having no snapshot
	// at all (no skip marker was found to name the reason).
	Stale bool
	// Other names the chat whose newer turn changed the same workspace, when
	// that is why the undo is refused; OtherTurn is that chat's turn.
	Other     string
	OtherTurn int
}

func (e *UndoRefused) Error() string {
	if e.Other != "" {
		return fmt.Sprintf("undo refused: another chat (%s, turn %d) changed this workspace after snapshot turn %d was taken; restoring it would delete or overwrite that chat's files", e.Other, e.OtherTurn, e.Turn)
	}
	if e.Reason != "" {
		return fmt.Sprintf("undo refused: turn %d has no workspace snapshot (%s); restoring turn %d would delete files that turn created", e.Gap, e.Reason, e.Turn)
	}
	return fmt.Sprintf("undo refused: turn %d has no workspace snapshot; restoring turn %d would delete files that turn created", e.Gap, e.Turn)
}

// skippedDir is where a chat's skip markers live, beside its turn folders.
func (s *Store) skippedDir(session string) string {
	return filepath.Join(s.Dir, session, "skipped")
}

// recordSkip writes a signed marker for a turn whose snapshot failed. The
// caller already logged the failure; a marker that cannot be written is
// ignored here because the undo freshness check still refuses to cross the
// turn when the app names the chat's current turn.
func (s *Store) recordSkip(session string, turn, attempt int, root, reason string) error {
	if s == nil || s.Dir == "" || session == "" || turn <= 0 {
		return errors.New("a skip marker needs a chat and a turn")
	}
	dir := s.skippedDir(session)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	k := Skip{Session: session, Turn: turn, Attempt: attempt, At: time.Now(), Reason: reason, Root: root}
	if err := signSkip(&k); err != nil {
		return err
	}
	data, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, attemptName(turn, attempt)+".json"), append(data, '\n'), 0o600)
}

// Skips returns the skipped snapshot turns of a chat, oldest turn and
// attempt first. Markers that do not verify or do not belong to the chat are
// ignored.
func (s *Store) Skips(session string) []Skip {
	if s == nil || s.Dir == "" || session == "" {
		return nil
	}
	entries, err := os.ReadDir(s.skippedDir(session))
	if err != nil {
		return nil
	}
	var out []Skip
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.skippedDir(session), de.Name()))
		if err != nil {
			continue
		}
		var k Skip
		if err := json.Unmarshal(data, &k); err != nil {
			continue
		}
		if !verifySkip(k) || k.Session != session || k.Turn <= 0 || k.Attempt < 0 {
			continue
		}
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Turn != out[j].Turn {
			return out[i].Turn < out[j].Turn
		}
		return out[i].Attempt < out[j].Attempt
	})
	return out
}

// skipAfter returns the oldest skip marker newer than the snapshot
// (turn, attempt), if any. A skip marker for the same turn and attempt as
// the snapshot does not block it; a newer attempt or a newer turn does.
func (s *Store) skipAfter(session string, turn, attempt int) (Skip, bool) {
	for _, k := range s.Skips(session) {
		if k.Turn > turn || (k.Turn == turn && k.Attempt > attempt) {
			return k, true
		}
	}
	return Skip{}, false
}

// skipReason returns the newest reason recorded for a turn, "" when none.
func (s *Store) skipReason(session string, turn int) string {
	reason := ""
	for _, k := range s.Skips(session) {
		if k.Turn == turn {
			reason = k.Reason
		}
	}
	return reason
}

// signSkip fills k.Sig with the HMAC of the skip without it.
func signSkip(k *Skip) error {
	sig := k.Sig
	k.Sig = ""
	raw, err := json.Marshal(k)
	if err != nil {
		return err
	}
	k.Sig = sig
	sig, err = seal.Sign(raw)
	if err != nil {
		return err
	}
	k.Sig = sig
	return nil
}

// verifySkip reports whether k carries the signature yy writes.
func verifySkip(k Skip) bool {
	sig := k.Sig
	k.Sig = ""
	raw, err := json.Marshal(k)
	if err != nil {
		return false
	}
	return seal.Verify(raw, sig)
}
