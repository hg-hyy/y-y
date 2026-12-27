// Checkpoint: the in-flight turn's prompt and partial answer, written after
// each model reply and tool result so a crash mid-turn leaves more than the
// list of completed calls. state.json says the turn is open; the checkpoint
// says what the person asked and what the model had already written, and the
// next turn's recovery note quotes both. A finished turn removes the file.
package session

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const checkpointFile = "turn-checkpoint.json"

// Checkpoint is one turn's progress saved mid-flight.
type Checkpoint struct {
	Turn      int       `json:"turn,omitempty"`
	Prompt    string    `json:"prompt,omitempty"`
	Text      string    `json:"text,omitempty"`
	ToolCalls int       `json:"tool_calls,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// CheckpointPath is a session folder's turn checkpoint file.
func CheckpointPath(dir string) string {
	return filepath.Join(dir, checkpointFile)
}

// SaveCheckpoint writes the checkpoint atomically (temp file then rename),
// so a crash never leaves a half-written checkpoint behind.
func SaveCheckpoint(dir string, cp *Checkpoint) error {
	if dir == "" || cp == nil {
		return nil
	}
	if cp.UpdatedAt.IsZero() {
		cp.UpdatedAt = time.Now()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	path := CheckpointPath(dir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadCheckpoint reads a session's turn checkpoint. A missing file is
// (nil, nil); a damaged one is reported as an error so callers can ignore it.
func LoadCheckpoint(dir string) (*Checkpoint, error) {
	if dir == "" {
		return nil, nil
	}
	data, err := os.ReadFile(CheckpointPath(dir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, err
	}
	return &cp, nil
}

// RemoveCheckpoint deletes a session's turn checkpoint; a missing file is
// not an error.
func RemoveCheckpoint(dir string) error {
	if dir == "" {
		return nil
	}
	err := os.Remove(CheckpointPath(dir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
