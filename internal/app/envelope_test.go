package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"yy/internal/tools"
)

// TestEvidenceRefOfExtractsWhatWasRead checks the reference pulled out of each
// read-only tool's arguments: paths, search patterns, URLs, queries and
// memory names, and that tools without a named reference produce none.
func TestEvidenceRefOfExtractsWhatWasRead(t *testing.T) {
	cases := []struct {
		tool string
		args string
		want string
	}{
		{"read_file", `{"path":"note.txt"}`, "note.txt"},
		{"read_file", `{"path":" internal/app/chat.go ","offset":10}`, "internal/app/chat.go"},
		{"rg", `{"pattern":"func main","path":"internal/app"}`, "func main in internal/app"},
		{"rg", `{"pattern":"TODO"}`, "TODO"},
		{"fetch_url", `{"url":"https://example.com/a?b=1"}`, "https://example.com/a?b=1"},
		{"web_search", `{"query":"go release notes","max_results":3}`, "go release notes"},
		{"memory_read", `{"name":"prefs"}`, "memory:prefs"},
		{"memory_read", `{"scope":"global","name":"prefs"}`, "memory:global/prefs"},
		{"memory_search", `{"query":"deploy steps"}`, "memory search: deploy steps"},
		{"memory_list", `{}`, "memory list"},
		{"memory_list", `{"scope":"project"}`, "memory list: project"},
		{"calculate", `{"expression":"1+1"}`, ""},
		{"now", `{}`, ""},
		{"read_file", `not json`, ""},
		{"rg", `{"pattern":""}`, ""},
		{"fetch_url", `{}`, ""},
	}
	for _, tc := range cases {
		if got := evidenceRefOf(tc.tool, tc.args); got != tc.want {
			t.Errorf("evidenceRefOf(%s, %s) = %q, want %q", tc.tool, tc.args, got, tc.want)
		}
	}
}

// TestEvidenceCollectorDedupesCapsAndTimes checks one subagent run's
// collector: every executed call joins the tool list, repeated references are
// kept once with the time first read, the list is bounded, and a long
// reference is shortened with a marker.
func TestEvidenceCollectorDedupesCapsAndTimes(t *testing.T) {
	c := newEvidenceCollector()
	at := time.Date(2026, 12, 21, 10, 0, 1, 0, time.UTC)
	c.now = func() time.Time { return at }
	c.record("read_file", `{"path":"note.txt"}`)
	c.record("calculate", `{"expression":"1+1"}`)
	c.now = func() time.Time { return at.Add(5 * time.Second) }
	c.record("read_file", `{"path":"note.txt"}`)
	c.record("read_file", `{"path":"other.txt"}`)
	refs, calls := c.snapshot()
	if strings.Join(calls, ",") != "read_file,calculate,read_file,read_file" {
		t.Errorf("tool calls = %v, want every executed call in order", calls)
	}
	if len(refs) != 2 {
		t.Fatalf("evidence = %+v, want 2 deduped references", refs)
	}
	if refs[0].Tool != "read_file" || refs[0].Ref != "note.txt" || refs[0].At != "2026-12-21T10:00:01Z" {
		t.Errorf("first evidence = %+v, want note.txt kept with the first read time", refs[0])
	}
	if refs[1].Ref != "other.txt" || refs[1].At != "2026-12-21T10:00:06Z" {
		t.Errorf("second evidence = %+v, want other.txt at its own read time", refs[1])
	}

	many := newEvidenceCollector()
	for i := 0; i < evidenceCollectorMax+5; i++ {
		many.record("read_file", fmt.Sprintf(`{"path":"f%d.txt"}`, i))
	}
	if got, _ := many.snapshot(); len(got) != evidenceCollectorMax {
		t.Errorf("evidence kept = %d, want the collector cap %d", len(got), evidenceCollectorMax)
	}

	long := newEvidenceCollector()
	long.record("read_file", fmt.Sprintf(`{"path":%q}`, strings.Repeat("a", 300)))
	if got, _ := long.snapshot(); len(got) != 1 || !strings.HasSuffix(got[0].Ref, "…") || utf8.RuneCountInString(got[0].Ref) > evidenceRefMaxRunes+1 {
		t.Errorf("long reference = %+v, want it cut to %d runes with a marker", got, evidenceRefMaxRunes)
	}
}

// TestEvidenceLineShowsFewAndCountsTheRest checks the readable evidence line:
// at most evidenceTextMax references, shortened clock times, and a "(+N
// more)" tail; no references means no line.
func TestEvidenceLineShowsFewAndCountsTheRest(t *testing.T) {
	if got := evidenceLine(nil); got != "" {
		t.Errorf("empty evidence line = %q, want none", got)
	}
	var refs []evidenceRef
	for i := 0; i < evidenceTextMax+2; i++ {
		refs = append(refs, evidenceRef{
			Tool: "read_file",
			Ref:  fmt.Sprintf("file-%d.go", i),
			At:   "2026-12-21T10:00:01Z",
		})
	}
	got := evidenceLine(refs)
	if !strings.HasPrefix(got, "evidence: read_file file-0.go @ 10:00:01Z; ") {
		t.Errorf("evidence line = %q, want tool, reference and clock time", got)
	}
	if !strings.Contains(got, "(+2 more)") {
		t.Errorf("evidence line = %q, want the (+2 more) tail", got)
	}
	if strings.Contains(got, fmt.Sprintf("file-%d.go", evidenceTextMax)) {
		t.Errorf("evidence line shows more than %d references: %q", evidenceTextMax, got)
	}
}

// TestResearchResultCarriesEnvelope runs the real agent over the fake model:
// the research tool result handed to the main agent starts with the readable
// envelope (status, model, tool calls, evidence count, usage), names the file
// the subagent actually read with its clock time, then carries the report;
// the saved record holds the same envelope as JSON.
func TestResearchResultCarriesEnvelope(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("SUBSECRET-1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"where is the loader?"}`}},
		modelTurn{call: &modelCall{id: "sub-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "Report: the loader is in note.txt.", usage: &modelUsage{prompt: 120, completion: 15}},
		modelTurn{text: "The loader is in note.txt."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "find the loader")

	results := strings.Join(fm.lastToolResults(), "\n")
	wantHeader := "[research] status: ok · model: m · tool calls: 1 · evidence: 1 · usage: 120 in / 15 out tokens · "
	if !strings.Contains(results, wantHeader) {
		t.Fatalf("main tool results missing the envelope header %q:\n%s", wantHeader, results)
	}
	if !strings.Contains(results, "evidence: read_file note.txt @ ") {
		t.Errorf("main tool results missing the evidence line:\n%s", results)
	}
	if !strings.HasSuffix(strings.TrimSpace(results), "\n\nReport: the loader is in note.txt.") {
		t.Errorf("report is not the body under the envelope:\n%s", results)
	}
	if strings.Contains(results, "SUBSECRET-1234") {
		t.Errorf("the envelope leaks the subagent's tool output:\n%s", results)
	}

	rec := readResearchRecord(t, a)
	env := rec.Envelope
	if env == nil {
		t.Fatalf("record has no envelope: %+v", rec)
	}
	if env.Kind != "research" || env.Status != "ok" || env.Model != "m" || env.ToolCalls != 1 || len(env.Errors) != 0 {
		t.Errorf("envelope = %+v, want an ok research envelope with 1 tool call", env)
	}
	if len(env.Tools) != 1 || env.Tools[0] != "read_file" {
		t.Errorf("envelope tools = %v, want [read_file]", env.Tools)
	}
	if len(env.Evidence) != 1 || env.Evidence[0].Tool != "read_file" || env.Evidence[0].Ref != "note.txt" {
		t.Fatalf("envelope evidence = %+v, want the read_file reference", env.Evidence)
	}
	if at, err := time.Parse(time.RFC3339, env.Evidence[0].At); err != nil || at.IsZero() {
		t.Errorf("evidence time = %q, want RFC 3339: %v", env.Evidence[0].At, err)
	}
	if env.Usage.InputTokens != 120 || env.Usage.OutputTokens != 15 || env.Usage.ModelCalls != 1 {
		t.Errorf("envelope usage = %+v, want 120 in / 15 out over 1 call", env.Usage)
	}
	if env.Chars == 0 || env.ElapsedMS < 0 || env.Truncated {
		t.Errorf("envelope size/timing = %+v", env)
	}
}

// envelopeSSE writes one scripted model answer in the fake model's stream
// format, for tests that route requests by question instead of by turn order.
func envelopeSSE(w http.ResponseWriter, turn modelTurn) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	write := func(format string, args ...any) {
		fmt.Fprintf(w, format, args...)
		if fl != nil {
			fl.Flush()
		}
	}
	if turn.call != nil {
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":%q,"type":"function","function":{"name":%q,"arguments":%q}}]},"finish_reason":null}]}`+"\n\n",
			turn.call.id, turn.call.name, turn.call.args)
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n")
	} else {
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", turn.text)
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n")
	}
	if u := turn.usage; u != nil {
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[],"usage":{"prompt_tokens":%d,"completion_tokens":%d,"total_tokens":%d}}`+"\n\n",
			u.prompt, u.completion, u.prompt+u.completion)
	}
	write("data: [DONE]\n\n")
}

// TestFanoutResultCarriesEnvelope runs a real fanout over a routing model:
// branch 1 reads a file and answers, branch 2 answers without tools. The
// assembled result starts with the fanout envelope (status, ok/failed counts,
// summed tool calls, evidence and usage), each item header carries its own
// status, time, tool calls and usage, only the branch that read something has
// an evidence line, and each branch record holds its envelope with its
// question ordinal.
func TestFanoutResultCarriesEnvelope(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha-content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		bodies = append(bodies, req)
		mu.Unlock()
		toolText := strings.Join(toolResultsOf(req), "\n")
		switch {
		case strings.Contains(toolText, "[fanout]"):
			envelopeSSE(w, modelTurn{text: "Combined answer"})
		case questionOf(req) == "Q1:" && !strings.Contains(toolText, "alpha-content"):
			envelopeSSE(w, modelTurn{call: &modelCall{id: "sub-1", name: "read_file", args: `{"path":"a.txt"}`}, usage: &modelUsage{prompt: 100, completion: 20}})
		case questionOf(req) == "Q1:":
			envelopeSSE(w, modelTurn{text: "Report for Q1", usage: &modelUsage{prompt: 10, completion: 5}})
		case questionOf(req) == "Q2:":
			envelopeSSE(w, modelTurn{text: "Report for Q2", usage: &modelUsage{prompt: 50, completion: 10}})
		default:
			envelopeSSE(w, modelTurn{call: &modelCall{id: "call-1", name: "fanout", args: `{"questions":["Q1: read a","Q2: no tools"]}`}})
		}
	}))
	defer srv.Close()
	trusted := true
	a, tt := projectAppWithEdit(t, dir, srv.URL+"/v1", &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "fan out")

	mu.Lock()
	var main string
	for _, b := range bodies {
		if s := strings.Join(toolResultsOf(b), "\n"); strings.Contains(s, "[fanout]") {
			main = s
		}
	}
	mu.Unlock()
	if main == "" {
		t.Fatal("the main agent never received the fanout result")
	}
	wantTop := "[fanout] status: ok · 2 question(s): 2 ok, 0 failed · tool calls: 1 · evidence: 1 · usage: 160 in / 35 out tokens · "
	if !strings.Contains(main, wantTop) {
		t.Fatalf("fanout result missing the top envelope %q:\n%s", wantTop, main)
	}
	if !strings.Contains(main, "1) Q1: read a — ok · ") || !strings.Contains(main, "tool calls: 1 · usage: 110 in / 25 out tokens") {
		t.Errorf("item 1 header lacks its envelope:\n%s", main)
	}
	if !strings.Contains(main, "evidence: read_file a.txt @ ") {
		t.Errorf("item 1 lacks the evidence line:\n%s", main)
	}
	if !strings.Contains(main, "2) Q2: no tools — ok · ") || !strings.Contains(main, "tool calls: 0 · usage: 50 in / 10 out tokens") {
		t.Errorf("item 2 header lacks its envelope:\n%s", main)
	}
	lines := 0
	for _, line := range strings.Split(main, "\n") {
		if strings.HasPrefix(line, "evidence: ") {
			lines++
		}
	}
	if lines != 1 {
		t.Errorf("fanout result has %d evidence lines, want 1 (only the branch that read something):\n%s", lines, main)
	}
	if !strings.Contains(main, "Report for Q1") || !strings.Contains(main, "Report for Q2") {
		t.Errorf("fanout result lost a report:\n%s", main)
	}

	rcdir := filepath.Join(a.cur.store.Dir(), "research")
	ents, err := os.ReadDir(rcdir)
	if err != nil {
		t.Fatalf("research records folder: %v", err)
	}
	seen := map[int]resultEnvelope{}
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(rcdir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var rec researchRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Envelope == nil {
			t.Errorf("record %s has no envelope", e.Name())
			continue
		}
		seen[rec.Item] = *rec.Envelope
	}
	if len(seen) != 2 {
		t.Fatalf("branch records = %v, want 2 envelopes", seen)
	}
	if env := seen[1]; env.Kind != "research" || env.Status != "ok" || len(env.Evidence) != 1 || env.Evidence[0].Ref != "a.txt" || env.Usage.InputTokens != 110 {
		t.Errorf("branch 1 envelope = %+v, want ok with a.txt evidence and 110 input tokens", env)
	}
	if env := seen[2]; env.Kind != "research" || env.Status != "ok" || len(env.Evidence) != 0 || env.Usage.InputTokens != 50 || env.ToolCalls != 0 {
		t.Errorf("branch 2 envelope = %+v, want ok with no evidence and 50 input tokens", env)
	}
}

// TestResearchFailureEnvelopeIsRecorded checks a failed subagent still
// records its envelope: status failed, the error, the usage spent and no
// report.
func TestResearchFailureEnvelopeIsRecorded(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"anything"}`}},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom","type":"invalid_request_error"}}`},
		modelTurn{text: "The research failed, so I will say so."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "look into it")
	if fm.requests() != 3 {
		t.Fatalf("model requests = %d, want 3", fm.requests())
	}
	rec := readResearchRecord(t, a)
	if rec.Envelope == nil {
		t.Fatalf("failed record has no envelope: %+v", rec)
	}
	if rec.Envelope.Status != "failed" || len(rec.Envelope.Errors) == 0 || rec.Envelope.Kind != "research" {
		t.Errorf("failed envelope = %+v, want status failed with an error", rec.Envelope)
	}
	if rec.Envelope.Chars != 0 || rec.Envelope.Truncated {
		t.Errorf("failed envelope claims a report: %+v", rec.Envelope)
	}
}

// TestFanoutPartialStatusInHeader checks a fanout where one branch fails
// reports status partial and the ok/failed counts on its top line.
func TestFanoutPartialStatusInHeader(t *testing.T) {
	isolateProfile(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		switch questionOf(req) {
		case "Q1:":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"boom","type":"invalid_request_error"}}`)
		case "Q2:":
			envelopeSSE(w, modelTurn{text: "Report for Q2", usage: &modelUsage{prompt: 20, completion: 5}})
		default:
			envelopeSSE(w, modelTurn{text: "Report for Q3", usage: &modelUsage{prompt: 30, completion: 5}})
		}
	}))
	defer srv.Close()
	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	ctx := withTurnLimits(context.Background(), newTurnLimits(30))
	out := a.fanout(ctx, tools.FanoutInput{Questions: []string{"Q1: broken?", "Q2: ok one?", "Q3: ok two?"}})
	if !strings.HasPrefix(out, "[fanout] status: partial · 3 question(s): 2 ok, 1 failed · ") {
		t.Fatalf("fanout result header = %q, want a partial envelope", firstLine(out))
	}
	if !strings.Contains(out, "1) Q1: broken? — failed · ") {
		t.Errorf("failed item header does not say failed:\n%s", out)
	}
	if !strings.Contains(out, "2) Q2: ok one? — ok · ") {
		t.Errorf("ok item header does not say ok:\n%s", out)
	}
}

// TestEnvelopeHeaderFormatsUsageAndFlags checks the readable header: usage
// with tokens and cost, "not reported" when the provider sent no usage, the
// truncated marker, and the status/model/time fields.
func TestEnvelopeHeaderFormatsUsageAndFlags(t *testing.T) {
	if got := usageText(envelopeUsage{}); got != "not reported" {
		t.Errorf("zero usage = %q, want not reported", got)
	}
	if got := usageText(envelopeUsage{ModelCalls: 1, InputTokens: 120, OutputTokens: 15}); got != "120 in / 15 out tokens" {
		t.Errorf("token usage = %q", got)
	}
	if got := usageText(envelopeUsage{ModelCalls: 1, InputTokens: 120, OutputTokens: 15, CostMicros: 250}); !strings.HasPrefix(got, "120 in / 15 out tokens, $") {
		t.Errorf("costed usage = %q, want the cost after the tokens", got)
	}
	env := resultEnvelope{
		Status:    "ok",
		Model:     "m",
		ToolCalls: 2,
		Evidence:  []evidenceRef{{Tool: "read_file", Ref: "a.go", At: "2026-12-21T10:00:01Z"}},
		Usage:     envelopeUsage{ModelCalls: 1, InputTokens: 10, OutputTokens: 5},
		ElapsedMS: 1500,
		Truncated: true,
	}
	got := envelopeHeader(env)
	want := "status: ok · model: m · tool calls: 2 · evidence: 1 · usage: 10 in / 5 out tokens · 1.5s · truncated"
	if got != want {
		t.Errorf("envelopeHeader = %q, want %q", got, want)
	}
}

// firstLine returns the first line of s (for failure messages).
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
