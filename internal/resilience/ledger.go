package resilience

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Ledger record phases.
const (
	// PhaseIntent is written before a side-effecting call runs.
	PhaseIntent = "intent"
	// PhaseOutcome is written after it finishes, with the result the model saw.
	PhaseOutcome = "outcome"
)

// Record is one line of the side-effect ledger: an intent before a
// side-effecting call runs, or its outcome after.
type Record struct {
	CallID     string    `json:"call_id"`
	Tool       string    `json:"tool"`
	ArgsDigest string    `json:"args_digest,omitempty"`
	Phase      string    `json:"phase"`
	Result     string    `json:"result,omitempty"`
	Failed     bool      `json:"failed,omitempty"`
	At         time.Time `json:"at"`
}

// Entry is one dead letter: a call that was not completed and was not
// retried, kept so the person can see what was left undone.
type Entry struct {
	At         time.Time `json:"at"`
	CallID     string    `json:"call_id"`
	Tool       string    `json:"tool"`
	ArgsDigest string    `json:"args_digest,omitempty"`
	Reason     string    `json:"reason"`
}

// Ledger is the per-chat side-effect journal. It appends JSON lines to a
// file (next to it, deadletter.jsonl holds the dead letters), keeps the
// latest record of every call id in memory, and loads what was written
// before, so a call id that already ran is never run again.
type Ledger struct {
	mu       sync.Mutex
	path     string
	deadPath string
	records  map[string]*Record
	order    []string
	file     *os.File
	deadFile *os.File
}

// OpenLedger opens (creating if needed) the ledger at path and loads the
// records already there.
func OpenLedger(path string) (*Ledger, error) {
	l := &Ledger{
		path:     path,
		deadPath: filepath.Join(filepath.Dir(path), "deadletter.jsonl"),
		records:  map[string]*Record{},
	}
	if err := l.load(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	l.file = f
	return l, nil
}

func (l *Ledger) load() error {
	data, err := os.ReadFile(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var r Record
		if err := json.Unmarshal([]byte(line), &r); err != nil || r.CallID == "" {
			continue
		}
		if _, seen := l.records[r.CallID]; !seen {
			l.order = append(l.order, r.CallID)
		}
		cp := r
		l.records[r.CallID] = &cp
	}
	return nil
}

// writeLocked appends one JSON line and flushes it to disk, so an intent
// survives a crash before the call runs.
func (l *Ledger) writeLocked(f *os.File, v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// Begin records the intent of a side-effecting call before it runs. It
// returns a non-nil prior record when the call id was seen before: an
// outcome means the call already ran (replay its result), an intent alone
// means an earlier attempt started it and its outcome is unknown. A nil
// record means this call is fresh and the intent was written.
func (l *Ledger) Begin(callID, tool, digest string, now time.Time) (*Record, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if prior := l.records[callID]; prior != nil {
		cp := *prior
		return &cp, nil
	}
	r := Record{CallID: callID, Tool: tool, ArgsDigest: digest, Phase: PhaseIntent, At: now}
	if err := l.writeLocked(l.file, r); err != nil {
		return nil, err
	}
	cp := r
	l.records[callID] = &cp
	l.order = append(l.order, callID)
	return nil, nil
}

// Complete records the outcome of a call started with Begin.
func (l *Ledger) Complete(callID, result string, failed bool, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.records[callID]
	if prev == nil {
		return fmt.Errorf("ledger: no intent recorded for call %s", callID)
	}
	r := Record{
		CallID:     callID,
		Tool:       prev.Tool,
		ArgsDigest: prev.ArgsDigest,
		Phase:      PhaseOutcome,
		Result:     result,
		Failed:     failed,
		At:         now,
	}
	if err := l.writeLocked(l.file, r); err != nil {
		return err
	}
	cp := r
	l.records[callID] = &cp
	return nil
}

// DeadLetter appends a dead letter to deadletter.jsonl.
func (l *Ledger) DeadLetter(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.deadFile == nil {
		f, err := os.OpenFile(l.deadPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		l.deadFile = f
	}
	return l.writeLocked(l.deadFile, e)
}

// Records returns the latest record of every call id, oldest first.
func (l *Ledger) Records() []Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Record, 0, len(l.order))
	for _, id := range l.order {
		if r := l.records[id]; r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// DeadLetters reads the dead letters written so far.
func (l *Ledger) DeadLetters() ([]Entry, error) {
	data, err := os.ReadFile(l.deadPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Entry
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// Close closes the ledger's files.
func (l *Ledger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var first error
	if l.file != nil {
		first = l.file.Close()
		l.file = nil
	}
	if l.deadFile != nil {
		if err := l.deadFile.Close(); err != nil && first == nil {
			first = err
		}
		l.deadFile = nil
	}
	return first
}

// ledgerKey carries the run's ledger through the context.
type ledgerKey struct{}

// WithLedger puts a ledger in the context for the tool middleware.
func WithLedger(ctx context.Context, l *Ledger) context.Context {
	return context.WithValue(ctx, ledgerKey{}, l)
}

// LedgerFrom returns the run's ledger, or nil when there is none.
func LedgerFrom(ctx context.Context) *Ledger {
	l, _ := ctx.Value(ledgerKey{}).(*Ledger)
	return l
}
