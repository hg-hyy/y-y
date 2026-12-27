// Turning a production failure into a replay fixture: a turn the reader
// down-voted (feedback.json), a call left undone (deadletter.jsonl) or a
// failed model exchange (model-traces.jsonl) becomes a ReplayFixture that
// replays the recorded exchanges byte for byte. Everything written into the
// fixture is redacted first: the profile folder, user names in home paths,
// API keys and bearer tokens, and email addresses.
package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Failure sources a fixture can be generated from.
const (
	SourceFeedback   = "feedback"
	SourceDeadLetter = "deadletter"
	SourceTrace      = "trace"
)

// FailureSource names the failed turn to turn into a replay fixture.
type FailureSource struct {
	// Kind is SourceFeedback, SourceDeadLetter or SourceTrace.
	Kind string
	// Dir is the chat's session folder (the one holding the transcript,
	// feedback.json, deadletter.jsonl and model-traces.jsonl).
	Dir string
	// Turn selects the down-voted turn for SourceFeedback; 0 takes the first
	// down-voted turn.
	Turn int
	// CallID selects the dead letter for SourceDeadLetter; "" takes the
	// first one.
	CallID string
	// CaseID names the fixture; empty derives one from the source.
	CaseID string
	// Home is the profile folder to redact; empty uses the user's home.
	Home string
	// Extra are further literals to redact (workspace roots, user names).
	Extra []string
}

// GenerateFixture builds a replay fixture from one recorded failure in a
// chat's session folder. The fixture holds the redacted request and response
// of each exchange that took part in the failure, so ReplayServer can serve
// the same bytes back and reproduce it.
func GenerateFixture(src FailureSource) (ReplayFixture, error) {
	if strings.TrimSpace(src.Dir) == "" {
		return ReplayFixture{}, fmt.Errorf("generate fixture: session folder is empty")
	}
	traces, err := ReadTrace(TracePath(src.Dir))
	if err != nil {
		return ReplayFixture{}, err
	}
	if len(traces) == 0 {
		return ReplayFixture{}, fmt.Errorf("generate fixture: no model trace in %s (turn on \"Record model requests\" first)", src.Dir)
	}
	var selected []TraceRecord
	var failure string
	switch src.Kind {
	case SourceFeedback:
		turn, err := pickDownTurn(src.Dir, src.Turn)
		if err != nil {
			return ReplayFixture{}, err
		}
		selected = tracesForTurn(traces, turn)
		failure = fmt.Sprintf("down-voted turn %d", turn)
	case SourceDeadLetter:
		entry, err := pickDeadLetter(src.Dir, src.CallID)
		if err != nil {
			return ReplayFixture{}, err
		}
		selected = tracesForDeadLetter(traces, entry.CallID, entry.Tool)
		failure = fmt.Sprintf("dead letter %s (%s): %s", entry.Tool, entry.CallID, entry.Reason)
	case SourceTrace:
		for _, rec := range traces {
			if rec.Error != "" || rec.Status == 0 || rec.Status >= 400 {
				selected = []TraceRecord{rec}
				if rec.Error != "" {
					failure = "model request failed: " + rec.Error
				} else {
					failure = fmt.Sprintf("model request failed with status %d", rec.Status)
				}
				break
			}
		}
		if len(selected) == 0 {
			return ReplayFixture{}, fmt.Errorf("generate fixture: no failed model exchange in %s", src.Dir)
		}
	default:
		return ReplayFixture{}, fmt.Errorf("generate fixture: unknown source %q", src.Kind)
	}
	if len(selected) == 0 {
		return ReplayFixture{}, fmt.Errorf("generate fixture: no model trace matches the failure in %s", src.Dir)
	}
	home := src.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	f := ReplayFixture{
		CaseID:        src.CaseID,
		PromptVersion: "generated",
		RecordedAt:    selected[len(selected)-1].At.UTC().Format("2006-01-02T15:04:05Z07:00"),
		Failure:       failure,
	}
	if f.CaseID == "" {
		f.CaseID = generatedCaseID(src.Kind, failure)
	}
	for _, rec := range selected {
		req := Redact(rec.Request, home, src.Extra...)
		body := Redact(rec.Response, home, src.Extra...)
		f.Exchanges = append(f.Exchanges, ReplayExchange{
			RequestHash: HashRequest([]byte(req)),
			Request:     req,
			Status:      rec.Status,
			ContentType: rec.ContentType,
			Body:        body,
		})
		if f.Model == "" {
			f.Model = modelOfRequest(rec.Request)
		}
	}
	return f, nil
}

// generatedCaseID names a generated fixture after its source and failure,
// made safe for a file name.
func generatedCaseID(kind, failure string) string {
	s := kind + "-" + failure
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 48 {
		out = strings.TrimRight(out[:48], "-")
	}
	if out == "" {
		return "generated-case"
	}
	return out
}

// modelOfRequest reads the "model" field of a recorded request body.
func modelOfRequest(body string) string {
	var v struct {
		Model string `json:"model"`
	}
	if json.Unmarshal([]byte(body), &v) == nil {
		return strings.TrimSpace(v.Model)
	}
	return ""
}

// pickDownTurn returns the turn rated "down" in feedback.json: the requested
// one, or the first down-voted turn.
func pickDownTurn(dir string, want int) (int, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "feedback.json"))
	if err != nil {
		return 0, fmt.Errorf("generate fixture: no feedback.json in %s", dir)
	}
	all := map[string]string{}
	if json.Unmarshal(raw, &all) != nil {
		return 0, fmt.Errorf("generate fixture: feedback.json is not valid JSON")
	}
	if want > 0 {
		if all[fmt.Sprintf("%d", want)] != "down" {
			return 0, fmt.Errorf("generate fixture: turn %d is not rated down", want)
		}
		return want, nil
	}
	best := 0
	for k, v := range all {
		if v != "down" {
			continue
		}
		n := 0
		if _, err := fmt.Sscanf(k, "%d", &n); err != nil || n <= 0 {
			continue
		}
		if best == 0 || n < best {
			best = n
		}
	}
	if best == 0 {
		return 0, fmt.Errorf("generate fixture: no turn is rated down in %s", dir)
	}
	return best, nil
}

// deadLetter is one line of deadletter.jsonl, as far as generation needs it.
type deadLetter struct {
	CallID string `json:"call_id"`
	Tool   string `json:"tool"`
	Reason string `json:"reason"`
}

// pickDeadLetter returns the dead letter with the given call id, or the
// first one.
func pickDeadLetter(dir, callID string) (deadLetter, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "deadletter.jsonl"))
	if err != nil {
		return deadLetter{}, fmt.Errorf("generate fixture: no deadletter.jsonl in %s", dir)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e deadLetter
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if callID == "" || e.CallID == callID {
			return e, nil
		}
	}
	return deadLetter{}, fmt.Errorf("generate fixture: no dead letter %q in %s", callID, dir)
}

// tracesForTurn picks the trace records of one turn; records without a turn
// number (older traces) are taken as a whole.
func tracesForTurn(traces []TraceRecord, turn int) []TraceRecord {
	var out []TraceRecord
	anyTurn := false
	for _, rec := range traces {
		if rec.Turn > 0 {
			anyTurn = true
			if rec.Turn == turn {
				out = append(out, rec)
			}
		}
	}
	if !anyTurn {
		return append([]TraceRecord(nil), traces...)
	}
	return out
}

// tracesForDeadLetter picks the trace records that mention the dead
// letter's call id or tool; when none does, the whole trace is taken.
func tracesForDeadLetter(traces []TraceRecord, callID, tool string) []TraceRecord {
	var out []TraceRecord
	for _, rec := range traces {
		if (callID != "" && (strings.Contains(rec.Request, callID) || strings.Contains(rec.Response, callID))) ||
			(tool != "" && (strings.Contains(rec.Request, tool) || strings.Contains(rec.Response, tool))) {
			out = append(out, rec)
		}
	}
	if len(out) == 0 {
		return append([]TraceRecord(nil), traces...)
	}
	return out
}

var (
	// homePathRe finds a profile folder in a path: C:\Users\<name> or
	// C:\\Users\\<name> in JSON, /Users/<name>, /home/<name>.
	homePathRe = regexp.MustCompile(`(?i)(?:[a-z]:[\\/]+users[\\/]+|/users/|/home/)[^\\/"'\s]+`)
	// bearerRe finds the token after a Bearer prefix.
	bearerRe = regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._\-]+`)
	// secretKeyRe finds OpenAI-style keys and GitHub/Slack tokens.
	secretKeyRe = regexp.MustCompile(`\b(?:sk|pk|rk|ghp|gho|ghs|ghu|xoxb|xoxp)[-_][A-Za-z0-9_\-]{8,}`)
	// secretFieldRe finds JSON fields whose value is a credential.
	secretFieldRe = regexp.MustCompile(`(?i)("(?:api_?key|authorization|access_?token|refresh_?token|password|secret)"\s*:\s*")[^"]*(")`)
	// emailRe finds an email address.
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// Redact replaces the values in s that identify the person or carry a
// credential: the profile folder (including the user name in any home path),
// Bearer tokens, API keys and JSON credential fields, email addresses and
// any extra literals given.
func Redact(s, home string, extra ...string) string {
	for _, lit := range append([]string{home}, extra...) {
		lit = strings.TrimSpace(lit)
		if lit == "" {
			continue
		}
		for _, form := range []string{lit, filepath.ToSlash(lit), strings.ReplaceAll(lit, `\`, `\\`)} {
			if form == "" {
				continue
			}
			s = strings.ReplaceAll(s, form, "<home>")
		}
	}
	s = homePathRe.ReplaceAllString(s, "<home>")
	s = bearerRe.ReplaceAllString(s, "${1}<redacted>")
	s = secretFieldRe.ReplaceAllString(s, "${1}<redacted>${2}")
	s = secretKeyRe.ReplaceAllString(s, "<redacted>")
	s = emailRe.ReplaceAllString(s, "<email>")
	return s
}
