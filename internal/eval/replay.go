package eval

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ReplayExchange is one recorded model call: the request's hash and the raw
// response the model gave (SSE bytes for a stream, or a JSON error body).
type ReplayExchange struct {
	// RequestHash is the SHA-256 of the canonical request body, so a changed
	// system prompt, tool list or transcript shows up as a drift.
	RequestHash string `json:"request_hash"`
	// Request is the redacted request body of a generated fixture, so the
	// recorded failure can be replayed without a model; recordings made
	// through the Recorder leave it empty.
	Request     string `json:"request,omitempty"`
	Status      int    `json:"status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Body        string `json:"body"`
}

// ReplayFixture is one case's recorded conversation: the model, the prompt
// version it was recorded with, the exchanges in order, and what the recorded
// run did (the tool calls in order and the final answer), so a replay can say
// what changed.
type ReplayFixture struct {
	CaseID        string           `json:"case_id"`
	Model         string           `json:"model,omitempty"`
	PromptVersion string           `json:"prompt_version"`
	RecordedAt    string           `json:"recorded_at,omitempty"`
	Exchanges     []ReplayExchange `json:"exchanges"`
	Tools         []string         `json:"tools,omitempty"`
	Final         string           `json:"final,omitempty"`
	// Failure describes the production failure a generated fixture was made
	// from (a down-voted turn, a dead letter, a failed model request).
	Failure string `json:"failure,omitempty"`
}

// HashRequest is the hash of a request body: JSON is canonicalized (object
// keys sorted, whitespace dropped) and the volatile parts of the context
// (working directory, date, home, transcript and memory paths) are blanked,
// so the same conversation run from another folder, on another day or under
// another profile hashes the same, while a changed prompt, tool list or
// transcript still counts as a change. A body that is not JSON is hashed as
// is.
func HashRequest(body []byte) string {
	data := body
	var v any
	if json.Unmarshal(body, &v) == nil {
		vol := volatileOf(v)
		v = normalizeVolatile(v, vol)
		if canon, err := json.Marshal(v); err == nil {
			data = canon
		}
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// transcriptPathRe finds a transcript.json path in a prompt string.
var transcriptPathRe = regexp.MustCompile(`[^\s"'<>` + "`" + `]+transcript\.json`)

// dateLineRe matches the date line of an <environment> block.
var dateLineRe = regexp.MustCompile(`(?m)^(date:)[^\r\n]*`)

// cwdLineRe matches the cwd line of an <environment> block.
var cwdLineRe = regexp.MustCompile(`(?m)^(cwd:)[^\r\n]*`)

// memoryPathRe matches a <project path="..."> or <global path="..."> tag so
// the per-profile memory path does not count as a change.
var memoryPathRe = regexp.MustCompile(`(<(?:project|global) path=")[^"]*(")`)

// volatilePaths are the run-specific paths a request carries.
type volatilePaths struct {
	cwd        string
	home       string
	transcript string
}

// volatileOf collects the run-specific values a request carries: the
// working directory from the <environment> block, the transcript path from
// the instructions and the home folder that path lives under.
func volatileOf(v any) volatilePaths {
	var vol volatilePaths
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case string:
			if vol.cwd == "" {
				if m := cwdLineRe.FindStringSubmatch(t); m != nil {
					vol.cwd = strings.TrimSpace(strings.TrimPrefix(m[0], "cwd:"))
				}
			}
			if vol.transcript == "" {
				vol.transcript = transcriptPathRe.FindString(t)
				if vol.transcript != "" {
					vol.home = homeOf(vol.transcript)
				}
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		case map[string]any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(v)
	return vol
}

// homeOf returns the profile folder a transcript path lives under: the
// part before ~/.yy/sessions/.
func homeOf(transcript string) string {
	for _, marker := range []string{"/.yy/sessions/", `\.yy\sessions\`} {
		if i := strings.Index(transcript, marker); i > 0 {
			return strings.TrimRight(transcript[:i], `/\`)
		}
	}
	return ""
}

// normalizeVolatile returns a copy of v with the run-specific values
// replaced by fixed placeholders.
func normalizeVolatile(v any, vol volatilePaths) any {
	clean := func(s string) string {
		if vol.transcript != "" {
			s = strings.ReplaceAll(s, vol.transcript, "{transcript_path}")
		}
		if vol.cwd != "" {
			s = strings.ReplaceAll(s, vol.cwd, "<cwd>")
			s = strings.ReplaceAll(s, filepath.ToSlash(vol.cwd), "<cwd>")
		}
		if vol.home != "" {
			s = strings.ReplaceAll(s, vol.home, "<home>")
			s = strings.ReplaceAll(s, filepath.ToSlash(vol.home), "<home>")
		}
		s = cwdLineRe.ReplaceAllString(s, "${1} <cwd>")
		s = dateLineRe.ReplaceAllString(s, "${1} <date>")
		s = transcriptPathRe.ReplaceAllString(s, "{transcript_path}")
		s = memoryPathRe.ReplaceAllString(s, "${1}<memory>${2}")
		return s
	}
	switch t := v.(type) {
	case string:
		return clean(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = normalizeVolatile(e, vol)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = normalizeVolatile(e, vol)
		}
		return out
	default:
		return v
	}
}

// LoadReplayFixture reads a fixture file.
func LoadReplayFixture(path string) (ReplayFixture, error) {
	var f ReplayFixture
	data, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("replay fixture %s: %w", path, err)
	}
	return f, nil
}

// SaveReplayFixture writes a fixture as indented JSON, readable by its owner
// alone, in one replace so a crash mid-write leaves the old file whole.
func SaveReplayFixture(path string, f ReplayFixture) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReplaySeen is one request the replay server answered.
type ReplaySeen struct {
	Index        int    `json:"index"`
	RequestHash  string `json:"request_hash"`
	RecordedHash string `json:"recorded_hash,omitempty"`
	Drifted      bool   `json:"drifted,omitempty"`
	// Extra marks a request with no recorded answer (the run asked more
	// times than the recording did).
	Extra bool `json:"extra,omitempty"`
}

// ReplayLog records what the replay server saw, so a diff can say whether
// the replayed requests still match the recording.
type ReplayLog struct {
	mu   sync.Mutex
	seen []ReplaySeen
}

func (l *ReplayLog) add(s ReplaySeen) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen = append(l.seen, s)
}

// Seen returns a copy of the requests the replay server answered.
func (l *ReplayLog) Seen() []ReplaySeen {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]ReplaySeen(nil), l.seen...)
}

// ReplayServer serves a fixture's recorded responses in order to the model
// client and logs each request's hash. The first request whose hash differs
// from the recording is marked drifted: the replay still answers with the
// recorded bytes, so the run can finish and be diffed, and the drift names
// the exchange where behavior may have changed.
func ReplayServer(f ReplayFixture, log *ReplayLog) http.Handler {
	var mu sync.Mutex
	next := 0
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		hash := HashRequest(body)
		mu.Lock()
		n := next
		next++
		mu.Unlock()
		if n >= len(f.Exchanges) {
			log.add(ReplaySeen{Index: n + 1, RequestHash: hash, Extra: true})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, `{"error":{"message":"replay fixture %s has no exchange %d","type":"replay_error"}}`, f.CaseID, n+1)
			return
		}
		ex := f.Exchanges[n]
		drifted := ex.RequestHash != "" && ex.RequestHash != hash
		log.add(ReplaySeen{Index: n + 1, RequestHash: hash, RecordedHash: ex.RequestHash, Drifted: drifted})
		ct := ex.ContentType
		if ct == "" {
			ct = "text/event-stream"
		}
		w.Header().Set("Content-Type", ct)
		status := ex.Status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, ex.Body)
	})
}

// Recorder proxies model calls to a real upstream and records each request
// hash and raw response into a fixture, so a real run becomes a replayable
// recording. It is the recording half of the replay layer; ReplayServer is
// the replaying half.
type Recorder struct {
	Upstream string
	APIKey   string
	Client   *http.Client
	mu       sync.Mutex
	ex       []ReplayExchange
}

// Handler forwards every request to Upstream, records the exchange and
// returns the upstream's response unchanged.
func (rec *Recorder) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		up := strings.TrimRight(strings.TrimSpace(rec.Upstream), "/")
		req, err := http.NewRequestWithContext(r.Context(), r.Method, up+r.URL.RequestURI(), bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for k, vs := range r.Header {
			for _, v := range vs {
				req.Header.Add(k, v)
			}
		}
		if rec.APIKey != "" && req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", "Bearer "+rec.APIKey)
		}
		client := rec.Client
		if client == nil {
			client = http.DefaultClient
		}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "recorder upstream failed: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		ct := resp.Header.Get("Content-Type")
		rec.mu.Lock()
		rec.ex = append(rec.ex, ReplayExchange{
			RequestHash: HashRequest(body),
			Status:      resp.StatusCode,
			ContentType: ct,
			Body:        string(respBody),
		})
		rec.mu.Unlock()
		if ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
	})
}

// Fixture builds the recorded fixture for one case from what the run did:
// the exchanges the proxy recorded, the tool calls in order and the final
// answer.
func (rec *Recorder) Fixture(caseID, model, promptVersion string, o Outcome) ReplayFixture {
	rec.mu.Lock()
	ex := append([]ReplayExchange(nil), rec.ex...)
	rec.mu.Unlock()
	return ReplayFixture{
		CaseID:        caseID,
		Model:         model,
		PromptVersion: promptVersion,
		RecordedAt:    time.Now().UTC().Format(time.RFC3339),
		Exchanges:     ex,
		Tools:         append([]string(nil), o.Tools...),
		Final:         o.Final,
	}
}

// ReplayDiff says how a replayed run differs from its recording: which
// request first drifted from the recorded prompt/tool list, whether the tool
// call sequence changed, and whether the final answer changed.
type ReplayDiff struct {
	CaseID        string   `json:"case_id"`
	Changed       bool     `json:"changed"`
	Drifted       bool     `json:"drifted"`
	DriftAt       int      `json:"drift_at,omitempty"`
	Requests      int      `json:"requests"`
	ToolsRecorded []string `json:"tools_recorded,omitempty"`
	ToolsReplayed []string `json:"tools_replayed,omitempty"`
	ToolsChanged  bool     `json:"tools_changed"`
	FinalChanged  bool     `json:"final_changed"`
	Detail        string   `json:"detail,omitempty"`
}

// DiffReplay compares a replayed run with its fixture: the first request
// whose hash differs from the recording (or that had no recorded answer),
// the tool sequence and the final answer. Changed is true when any of them
// differs and Detail names what changed in one line, so a prompt change
// points at the cases whose behavior it moved.
func DiffReplay(f ReplayFixture, o Outcome, log *ReplayLog) ReplayDiff {
	d := ReplayDiff{
		CaseID:        f.CaseID,
		ToolsRecorded: f.Tools,
		ToolsReplayed: o.Tools,
		ToolsChanged:  !sameToolSeq(f.Tools, o.Tools),
		FinalChanged:  f.Final != "" && strings.TrimSpace(f.Final) != strings.TrimSpace(o.Final),
	}
	seen := log.Seen()
	d.Requests = len(seen)
	for _, s := range seen {
		if s.Drifted || s.Extra {
			d.Drifted = true
			if d.DriftAt == 0 {
				d.DriftAt = s.Index
			}
			break
		}
	}
	var parts []string
	if d.Drifted {
		if d.DriftAt <= len(f.Exchanges) {
			parts = append(parts, fmt.Sprintf("request %d differs from the recording (prompt, tools or transcript changed)", d.DriftAt))
		} else {
			parts = append(parts, fmt.Sprintf("request %d has no recorded answer (the run asked more often than the recording)", d.DriftAt))
		}
	}
	if d.ToolsChanged {
		parts = append(parts, fmt.Sprintf("tool sequence %v != recorded %v", o.Tools, f.Tools))
	}
	if d.FinalChanged {
		parts = append(parts, "final answer changed")
	}
	d.Changed = len(parts) > 0
	d.Detail = strings.Join(parts, "; ")
	return d
}

// sameToolSeq reports whether two tool-name sequences are identical.
func sameToolSeq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
