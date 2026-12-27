package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Event is one line of a session's journal.jsonl: what happened, and when.
// The turn_start, tool and turn_end events also carry the fields the state
// index folds: the goal and plan of the turn, and the call id, tool, argument
// digest and outcome of each tool call, so a restart can list what already
// completed instead of starting the turn over.
type Event struct {
	At     time.Time `json:"at"`
	Type   string    `json:"type"`
	Turn   int       `json:"turn,omitempty"`
	Text   string    `json:"text,omitempty"`
	CallID string    `json:"call_id,omitempty"`
	Tool   string    `json:"tool,omitempty"`
	Digest string    `json:"digest,omitempty"`
	Failed bool      `json:"failed,omitempty"`
	Goal   string    `json:"goal,omitempty"`
	Plan   string    `json:"plan,omitempty"`
	// TraceID, SpanID, ParentID and DurationMS tie an event to the turn's
	// trace: the turn root span and the model, tool or remote child span
	// that produced it, and how long that span ran.
	TraceID    string `json:"trace_id,omitempty"`
	SpanID     string `json:"span_id,omitempty"`
	ParentID   string `json:"parent_id,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

// journalMu serialises appends across sessions, so two chats writing at once
// never interleave a line. Each chat has its own file; the lock is only to
// keep one file's appends whole.
var journalMu sync.Mutex

// JournalPath is a session folder's journal file.
func JournalPath(dir string) string {
	return filepath.Join(dir, journalFile)
}

// AppendEvent adds one event line to the session's journal. A missing folder
// is made; an empty dir is ignored.
func AppendEvent(dir string, ev Event) error {
	if dir == "" {
		return nil
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	journalMu.Lock()
	defer journalMu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(JournalPath(dir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(line); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// The state index follows the events it cares about: turn_start, tool,
	// turn_end and clear. Other events leave state.json untouched.
	if stateEventType(ev.Type) {
		return foldState(dir, ev)
	}
	return nil
}

// Events reads a session's journal in order. A missing journal is empty; a
// broken line is skipped so one bad write never hides the rest.
func Events(dir string) ([]Event, error) {
	f, err := os.Open(JournalPath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev Event
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		out = append(out, ev)
	}
	if err := sc.Err(); err != nil {
		return out, err
	}
	return out, nil
}
