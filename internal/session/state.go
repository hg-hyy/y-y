// State: a queryable snapshot of the current (or last) turn kept beside the
// journal in state.json. The journal is the append-only trace; the state
// index folds the turn_start, tool, turn_end and clear events into one small
// document: what the turn was asked to do, whether it is still open (a crash
// or a kill leaves it open), and which tool calls already completed. A turn
// that starts while the state is open reads it (and reconciles it with the
// side-effect ledger) to tell the model what already ran instead of starting
// the turn over.
package session

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const stateFile = "state.json"

// Step is one completed tool call of the turn.
type Step struct {
	CallID string    `json:"call_id,omitempty"`
	Tool   string    `json:"tool"`
	Digest string    `json:"digest,omitempty"`
	OK     bool      `json:"ok"`
	At     time.Time `json:"at,omitempty"`
}

// State is the folded view of the journal: the open turn, its goal and plan,
// and the tool calls that already completed. Open is true from turn_start
// until turn_end; a process that dies mid-turn leaves it true.
type State struct {
	SessionID string    `json:"session_id,omitempty"`
	Turn      int       `json:"turn"`
	Goal      string    `json:"goal,omitempty"`
	Plan      string    `json:"plan,omitempty"`
	Open      bool      `json:"open,omitempty"`
	StartedAt time.Time `json:"started_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Completed []Step    `json:"completed,omitempty"`
}

// StatePath is a session folder's state index file.
func StatePath(dir string) string {
	return filepath.Join(dir, stateFile)
}

// LoadState reads a session's state index. A missing file is (nil, nil); a
// damaged one is reported as an error so callers can fall back to the journal.
func LoadState(dir string) (*State, error) {
	if dir == "" {
		return nil, nil
	}
	data, err := os.ReadFile(StatePath(dir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// SaveState writes the state index atomically (temp file then rename), so a
// crash never leaves a half-written state.json.
func SaveState(dir string, st *State) error {
	if dir == "" || st == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	path := StatePath(dir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// stateEventType reports whether a journal event is folded into state.json.
func stateEventType(t string) bool {
	switch t {
	case "turn_start", "tool", "turn_end", "clear":
		return true
	}
	return false
}

// foldState folds one journal event into state.json. The caller holds
// journalMu, so appends and state writes stay in the same order.
func foldState(dir string, ev Event) error {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	st, err := LoadState(dir)
	if err != nil || st == nil {
		st = &State{SessionID: filepath.Base(dir)}
	}
	switch ev.Type {
	case "turn_start":
		// A turn that starts while the previous one is still open carries
		// its completed steps forward: the recovery note names them, and a
		// second crash before any new tool call keeps the list.
		var carried []Step
		if st.Open {
			carried = st.Completed
		}
		*st = State{
			SessionID: st.SessionID,
			Turn:      ev.Turn,
			Goal:      ev.Goal,
			Plan:      ev.Plan,
			Open:      true,
			StartedAt: ev.At,
			UpdatedAt: ev.At,
			Completed: carried,
		}
	case "tool":
		if !st.Open {
			*st = State{SessionID: st.SessionID, Turn: ev.Turn, Open: true, StartedAt: ev.At}
		}
		if st.Turn == 0 {
			st.Turn = ev.Turn
		}
		st.Completed = append(st.Completed, Step{
			CallID: ev.CallID, Tool: ev.Tool, Digest: ev.Digest, OK: !ev.Failed, At: ev.At,
		})
		st.UpdatedAt = ev.At
	case "turn_end":
		if st.Open {
			st.Open = false
		}
		if ev.Turn != 0 {
			st.Turn = ev.Turn
		}
		st.UpdatedAt = ev.At
	case "clear":
		*st = State{SessionID: st.SessionID, UpdatedAt: ev.At}
	}
	if st.SessionID == "" {
		st.SessionID = filepath.Base(dir)
	}
	return SaveState(dir, st)
}
