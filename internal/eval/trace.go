// The per-chat model trace: when the person turns on "Record model requests",
// every model exchange of a turn (the full request body, including the
// transcript and tool results, and the raw response bytes) is appended to
// model-traces.jsonl in the chat's session folder. The file is capped: the
// oldest records are dropped when it grows past the limit, and it is deleted
// with the chat. Off by default; with the switch off nothing is written.
//
// The trace is also the raw material for the replay fixtures (generate.go):
// a down-voted turn or a dead letter can be turned into a redacted fixture
// that replays the same exchange.
package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TraceFile is the file name of the per-chat model trace.
const TraceFile = "model-traces.jsonl"

// DefaultTraceMaxBytes caps one chat's trace file; the oldest records are
// dropped once the file grows past it.
const DefaultTraceMaxBytes int64 = 8 << 20

// TraceRecord is one recorded model exchange: the request that was sent and
// the raw response that came back (SSE bytes for a stream, or a JSON error
// body).
type TraceRecord struct {
	At          time.Time `json:"at"`
	Turn        int       `json:"turn,omitempty"`
	Method      string    `json:"method,omitempty"`
	Path        string    `json:"path,omitempty"`
	Request     string    `json:"request"`
	Status      int       `json:"status"`
	ContentType string    `json:"content_type,omitempty"`
	Response    string    `json:"response,omitempty"`
	Error       string    `json:"error,omitempty"`
}

// TracePath is the trace file of a chat's session folder.
func TracePath(dir string) string {
	return filepath.Join(dir, TraceFile)
}

// traceMu serialises appends and trims of trace files across the requests of
// a turn.
var traceMu sync.Mutex

// AppendTrace appends one exchange to the chat's trace file, dropping the
// oldest records when the file exceeds DefaultTraceMaxBytes.
func AppendTrace(dir string, rec TraceRecord) error {
	return appendTraceLimit(dir, rec, DefaultTraceMaxBytes)
}

// appendTraceLimit is AppendTrace with an explicit size limit, so tests can
// exercise the cleanup without writing megabytes.
func appendTraceLimit(dir string, rec TraceRecord, limit int64) error {
	if dir == "" {
		return fmt.Errorf("trace directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if rec.At.IsZero() {
		rec.At = time.Now().UTC()
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	traceMu.Lock()
	defer traceMu.Unlock()
	path := TracePath(dir)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if limit > 0 {
		if err := trimTrace(path, limit); err != nil {
			return err
		}
	}
	return nil
}

// trimTrace keeps the newest records of path while the file is larger than
// limit: it drops whole lines from the oldest end until the kept records fit
// in half the limit (so trimming does not run on every append), always
// keeping the newest record even when that one record alone is over the
// limit.
func trimTrace(path string, limit int64) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() <= limit {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) == 0 {
		return nil
	}
	target := limit / 2
	if target <= 0 {
		target = limit
	}
	kept := make([]string, 0, len(lines))
	size := int64(0)
	for i := len(lines) - 1; i >= 0; i-- {
		lineSize := int64(len(lines[i]) + 1)
		if len(kept) > 0 && size+lineSize > target {
			break
		}
		kept = append(kept, lines[i])
		size += lineSize
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(kept, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadTrace reads the trace records of a file; a missing file is empty and a
// damaged line is skipped.
func ReadTrace(path string) ([]TraceRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []TraceRecord
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec TraceRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}
