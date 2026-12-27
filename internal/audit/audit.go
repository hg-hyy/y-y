// Package audit keeps yy's append-only audit trail:
// %USERPROFILE%\.yy\audit.jsonl, one JSON line per event (tool calls,
// approval decisions, red-line refusals, file changes, hooks). Each line
// carries the previous line's hash and its own HMAC, keyed with a DPAPI
// sealed key kept outside ~/.yy, and the outside anchor records the last
// line, so editing, removing or trimming the trail breaks Verify. Details
// are short summaries with secrets masked, never full tool output or keys.
package audit

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	TypeVoice    = "voice"
)

// maxDetail bounds one detail string.
const maxDetail = 300

// ErrUnavailable reports that the audit trail's state could not be reached
// (its lock, key or trail file could not be opened or read), as opposed to a
// chain that does not verify. The two call for different messages: an
// environment or permission problem is not evidence of tampering.
var ErrUnavailable = errors.New("audit state is unavailable")

// Entry is one audit line.
type Entry struct {
	Seq     int       `json:"seq"`
	Time    time.Time `json:"time"`
	Type    string    `json:"type"`
	Session string    `json:"session,omitempty"`
	// TraceID ties the entry to the turn that caused it, the same id the
	// turn's journal lines and call log lines carry.
	TraceID string `json:"trace_id,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Action  string `json:"action,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Prev    string `json:"prev,omitempty"`
	Hash    string `json:"hash"`
}

// Path is %USERPROFILE%\.yy\audit.jsonl.
func Path() (string, error) {
	return yyhome.Path(FileName)
}

// hashEntry computes an entry's chain HMAC from the previous hash, its
// fields and the audit key.
func hashEntry(key []byte, e Entry) string {
	e.Hash = ""
	raw, _ := json.Marshal(e)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(e.Prev + "\n"))
	mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}

// secretToken masks token-like text: well-known key shapes (sk-, GitHub,
// Slack, AWS, JWT), a bearer token, an Authorization header and name=value /
// name: value pairs such as password=... or token: ...
var secretToken = regexp.MustCompile(`(?i)(` +
	`sk-[a-z0-9_-]{8,}` +
	`|gh[pousr]_[a-z0-9]{16,}` +
	`|github_pat_[a-z0-9_]{20,}` +
	`|xox[baprs]-[a-z0-9-]{10,}` +
	`|AKIA[0-9A-Z]{16}` +
	`|eyJ[a-z0-9_-]{8,}\.[a-z0-9_-]{8,}\.[a-z0-9_-]{4,}` +
	`|bearer\s+[a-z0-9._-]{8,}` +
	`|authorization\s*[:=]\s*(?:bearer\s+|basic\s+|token\s+)?\S+` +
	`|(api[_-]?key|access[_-]?key|secret[_-]?key|private[_-]?key|auth[_-]?token|access[_-]?token|refresh[_-]?token|passwd|password|token|secret|cookie)\s*[:=]\s*\S+` +
	`|--(api[_-]?key|token|password|passwd|secret|auth[_-]?token|access[_-]?token)\s+\S+` +
	`)`)

// urlCredentials matches user:password@ in a URL (https://, postgres://, ...)
// so the password is masked while the scheme and host stay readable.
var urlCredentials = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s:@]+:[^/\s@]+@`)

// Sanitize collapses whitespace, masks token-like text and URL credentials
// and cuts the detail to a short summary.
func Sanitize(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = RedactSecrets(s)
	if r := []rune(s); len(r) > maxDetail {
		s = string(r[:maxDetail]) + "…"
	}
	return s
}

// RedactSecrets masks token-like text and URL credentials while keeping the
// text's line breaks and length, for documents written out of a chat.
func RedactSecrets(s string) string {
	s = urlCredentials.ReplaceAllString(s, "${1}[redacted]@")
	return secretToken.ReplaceAllString(s, "[redacted]")
}

// trail is what one scan of audit.jsonl found.
type trail struct {
	entries      []Entry // parseable entries, in file order
	bad          []int   // 1-based line numbers that are not valid JSON
	total        int     // non-empty lines seen
	needsNewline bool    // the file does not end with a newline
}

// Append adds one event to the audit trail. A failure is returned to the
// caller; callers log it and never fail the turn over it. Appends are
// serialized across goroutines and processes, and unreadable lines do not
// stall later writes.
func Append(e Entry) error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	appendMu.Lock()
	defer appendMu.Unlock()
	return withLock(func() error { return appendLocked(path, e) })
}

func appendLocked(path string, e Entry) error {
	t, err := scan(path)
	if err != nil {
		return err
	}
	if len(t.bad) > 0 {
		Logf("%d unreadable line(s) in %s (first at line %d); writing after the last good entry", len(t.bad), filepath.Base(path), t.bad[0])
	}
	key, err := loadOrCreateKey()
	if err != nil {
		return err
	}
	e.Seq = 1
	e.Prev = ""
	if n := len(t.entries); n > 0 {
		last := t.entries[n-1]
		e.Seq = last.Seq + 1
		e.Prev = last.Hash
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.Detail = Sanitize(e.Detail)
	e.Hash = hashEntry(key, e)
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	line := append(raw, '\n')
	if t.needsNewline {
		line = append([]byte{'\n'}, line...)
	}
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
	if err := writeAnchor(anchor{Seq: e.Seq, Hash: e.Hash}); err != nil {
		Logf("audit anchor not updated: %v", err)
	}
	return nil
}

// scan reads the trail, keeping parseable lines and noting unreadable ones
// instead of failing the whole read.
func scan(path string) (trail, error) {
	var t trail
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		var last [1]byte
		if _, err := f.ReadAt(last[:], info.Size()-1); err == nil && last[0] != '\n' {
			t.needsNewline = true
		}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return t, err
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		t.total++
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.bad = append(t.bad, t.total)
			continue
		}
		t.entries = append(t.entries, e)
	}
	if err := sc.Err(); err != nil {
		return t, err
	}
	return t, nil
}

// Verify walks the whole chain, checks each line's HMAC and compares the end
// with the outside anchor. It returns how many entries were checked and the
// first problem found.
func Verify() (int, error) {
	path, err := Path()
	if err != nil {
		return 0, err
	}
	appendMu.Lock()
	defer appendMu.Unlock()
	var n int
	locked := false
	err = withLock(func() error {
		locked = true
		var verr error
		n, verr = verifyLocked(path)
		return verr
	})
	if err != nil {
		if !locked {
			return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		return n, err
	}
	return n, nil
}

func verifyLocked(path string) (int, error) {
	t, err := scan(path)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(t.bad) > 0 {
		return t.bad[0] - 1, fmt.Errorf("audit line %d is unreadable", t.bad[0])
	}
	if len(t.entries) == 0 {
		a, ok, aerr := readAnchor()
		if aerr != nil {
			return 0, aerr
		}
		if ok && a.Seq > 0 {
			return 0, fmt.Errorf("audit trail is empty but the anchor records line %d (trail removed)", a.Seq)
		}
		return 0, nil
	}
	key, err := loadKey()
	if errors.Is(err, fs.ErrNotExist) {
		return 0, errors.New("audit key is missing; the trail cannot be verified")
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	prev := ""
	for i, e := range t.entries {
		line := i + 1
		if e.Seq != line {
			return line, fmt.Errorf("audit line %d: seq %d, want %d", line, e.Seq, line)
		}
		if e.Prev != prev {
			return line, fmt.Errorf("audit line %d: previous hash does not match line %d", line, line-1)
		}
		if want := hashEntry(key, e); e.Hash != want {
			return line, fmt.Errorf("audit line %d: hash does not match its content", line)
		}
		prev = e.Hash
	}
	a, ok, aerr := readAnchor()
	if aerr != nil {
		return len(t.entries), aerr
	}
	if !ok {
		return len(t.entries), errors.New("audit anchor is missing; the end of the trail cannot be trusted")
	}
	if a.Seq > len(t.entries) {
		return len(t.entries), fmt.Errorf("audit trail ends at line %d but the anchor records line %d (tail removed)", len(t.entries), a.Seq)
	}
	if a.Seq < 1 || t.entries[a.Seq-1].Hash != a.Hash {
		return a.Seq, fmt.Errorf("audit line %d does not match the anchor (trail rewritten)", a.Seq)
	}
	return len(t.entries), nil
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
	t, err := scan(path)
	if err != nil && len(t.entries) == 0 {
		return nil
	}
	entries := t.entries
	if len(entries) > n {
		entries = entries[len(entries)-n:]
	}
	return entries
}

// Export copies the audit trail to dst (0600) for the person to keep. It
// verifies the trail first and refuses to export a broken one.
func Export(dst string) error {
	path, err := Path()
	if err != nil {
		return err
	}
	var data []byte
	appendMu.Lock()
	locked := false
	err = withLock(func() error {
		locked = true
		if _, verr := verifyLocked(path); verr != nil {
			if errors.Is(verr, ErrUnavailable) {
				return verr
			}
			return fmt.Errorf("audit trail failed verification: %w", verr)
		}
		raw, rerr := os.ReadFile(path)
		if errors.Is(rerr, fs.ErrNotExist) {
			return errors.New("no audit log yet")
		}
		if rerr != nil {
			return rerr
		}
		data = raw
		return nil
	})
	appendMu.Unlock()
	if err != nil {
		if !locked {
			err = fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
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
