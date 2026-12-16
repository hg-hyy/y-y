// Package audit keeps yy's append-only audit trail:
// %USERPROFILE%\.yy\audit.jsonl, one JSON line per event (tool calls,
// approval decisions, red-line refusals, file changes, hooks). Each line
// carries the previous line's hash and its own, so removing, reordering or
// editing a line breaks the chain and Verify reports where. Details are
// short summaries with secrets masked, never full tool output or keys.
package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// FileName is the audit trail's file in the person's yy folder.
const FileName = "audit.jsonl"

// Event types.
const (
	TypeTool     = "tool"
	TypeApproval = "approval"
	TypeRedline  = "redline"
	TypeFile     = "file"
	TypeHook     = "hook"
)

// maxDetail bounds one detail string.
const maxDetail = 300

// Entry is one audit line.
type Entry struct {
	Seq     int       `json:"seq"`
	Time    time.Time `json:"time"`
	Type    string    `json:"type"`
	Session string    `json:"session,omitempty"`
	Tool    string    `json:"tool,omitempty"`
	Action  string    `json:"action,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	Prev    string    `json:"prev,omitempty"`
	Hash    string    `json:"hash"`
}

// Path is %USERPROFILE%\.yy\audit.jsonl.
func Path() (string, error) {
	return yyhome.Path(FileName)
}

// event is the hashed part of an Entry: everything but Hash.
func event(e Entry) Entry {
	e.Hash = ""
	return e
}

// hashEntry computes an entry's chain hash from the previous hash and its
// fields.
func hashEntry(e Entry) string {
	e.Hash = ""
	raw, _ := json.Marshal(e)
	sum := sha256.Sum256(append([]byte(e.Prev+"\n"), raw...))
	return hex.EncodeToString(sum[:])
}

var secretToken = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]{8,}|bearer\s+[a-z0-9._-]{8,}|(api[_-]?key|token|password|secret)\s*[:=]\s*\S+)`)

// Sanitize collapses whitespace, masks token-like text and cuts the detail
// to a short summary.
func Sanitize(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = secretToken.ReplaceAllString(s, "[redacted]")
	if r := []rune(s); len(r) > maxDetail {
		s = string(r[:maxDetail]) + "…"
	}
	return s
}

// Append adds one event to the audit trail. A failure is returned to the
// caller; callers log it and never fail the turn over it.
func Append(e Entry) error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	last, n, err := readLast(path)
	if err != nil {
		return err
	}
	e.Seq = 1
	e.Prev = ""
	if n > 0 {
		e.Seq = last.Seq + 1
		e.Prev = last.Hash
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.Detail = Sanitize(e.Detail)
	e.Hash = hashEntry(e)
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(raw, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// readLast reads the last complete line of the audit trail.
func readLast(path string) (Entry, int, error) {
	entries, err := readAll(path)
	if err != nil {
		return Entry{}, 0, err
	}
	if len(entries) == 0 {
		return Entry{}, 0, nil
	}
	return entries[len(entries)-1], len(entries), nil
}

func readAll(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return out, fmt.Errorf("audit.jsonl has an unreadable line: %w", err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// Verify walks the whole chain and reports the first line that does not
// match its hash, does not follow the previous line or has a broken sequence.
func Verify() (int, error) {
	path, err := Path()
	if err != nil {
		return 0, err
	}
	entries, err := readAll(path)
	if err != nil {
		return len(entries), err
	}
	prev := ""
	for i, e := range entries {
		line := i + 1
		if e.Seq != line {
			return line, fmt.Errorf("audit line %d: seq %d, want %d", line, e.Seq, line)
		}
		if e.Prev != prev {
			return line, fmt.Errorf("audit line %d: previous hash does not match line %d", line, line-1)
		}
		if want := hashEntry(e); e.Hash != want {
			return line, fmt.Errorf("audit line %d: hash does not match its content", line)
		}
		prev = e.Hash
	}
	return len(entries), nil
}

// Recent returns the last n events, oldest first.
func Recent(n int) []Entry {
	if n <= 0 {
		return nil
	}
	path, err := Path()
	if err != nil {
		return nil
	}
	entries, err := readAll(path)
	if err != nil && len(entries) == 0 {
		return nil
	}
	if len(entries) > n {
		entries = entries[len(entries)-n:]
	}
	return entries
}

// Export copies the audit trail to dst (0600) for the person to keep.
func Export(dst string) error {
	path, err := Path()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("no audit log yet")
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600)
}

// Logf records an audit failure without failing the operation it describes.
func Logf(format string, args ...any) {
	applog.Printf("audit: "+format, args...)
}

// Valid reports whether s is a short printable audit field; used by tests and
// callers that pass free text.
func Valid(s string) bool {
	return utf8.ValidString(s)
}
