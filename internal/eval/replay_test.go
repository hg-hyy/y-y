package eval

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// modelRequest builds a chat-completions request body shaped like the one
// the app sends: a system prompt naming the transcript path and a user
// message carrying the <environment> block and the prompt.
func modelRequest(cwd, date, transcript, prompt string, tools ...string) []byte {
	if len(tools) == 0 {
		tools = []string{"read_file"}
	}
	msgs := []map[string]any{
		{"role": "system", "content": "You are yy. Edit " + transcript + " carefully."},
		{"role": "user", "content": "<context>\n<environment>\ncwd: " + cwd + "\nos: windows\nshell: pwsh\ndate: " + date + "\n</environment>\n</context>\n\n" + prompt},
	}
	raw, _ := json.Marshal(map[string]any{"model": "m", "messages": msgs, "tools": tools})
	return raw
}

func TestHashRequestCanonicalJSON(t *testing.T) {
	a := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}],"temperature":0}`)
	b := []byte("{\n  \"temperature\": 0,\n  \"messages\": [ {\"content\": \"hi\", \"role\": \"user\"} ],\n  \"model\": \"m\"\n}")
	if HashRequest(a) != HashRequest(b) {
		t.Fatal("same JSON with another key order or spacing hashed differently")
	}
	c := []byte(`{"model":"m","messages":[{"role":"user","content":"bye"}],"temperature":0}`)
	if HashRequest(a) == HashRequest(c) {
		t.Fatal("different prompt hashed the same")
	}
	d := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}],"temperature":0,"tools":["write_file"]}`)
	if HashRequest(a) == HashRequest(d) {
		t.Fatal("different tool list hashed the same")
	}
	n1, n2 := HashRequest([]byte("not json")), HashRequest([]byte("not json"))
	if n1 != n2 {
		t.Fatal("non-JSON body is not deterministic")
	}
	if HashRequest([]byte("not json")) == HashRequest([]byte("not json!")) {
		t.Fatal("different non-JSON bodies hashed the same")
	}
	if len(HashRequest(a)) != 64 {
		t.Fatalf("hash length = %d, want 64 hex chars", len(HashRequest(a)))
	}
}

func TestHashRequestIgnoresVolatileContext(t *testing.T) {
	base := modelRequest(`C:\Temp\run1`, "2026-01-01", `C:\home\.yy\sessions\s1\transcript.json`, "read note.txt")
	same := modelRequest(`D:\Other\run2`, "2026-12-31", `C:\home\.yy\sessions\s2\transcript.json`, "read note.txt")
	if HashRequest(base) != HashRequest(same) {
		t.Fatal("cwd, date or transcript path changed the request hash")
	}
	slash := modelRequest(`C:/Temp/run1`, "2026-01-01", `C:\home\.yy\sessions\s1\transcript.json`, "read note.txt")
	if HashRequest(base) != HashRequest(slash) {
		t.Fatal("forward-slash cwd changed the request hash")
	}
	// The home folder and the memory paths under it are per-profile, so a
	// replay under another profile still matches.
	reqA := []byte(`{"model":"m","messages":[{"role":"system","content":"Edit C:\\Users\\A\\.yy\\sessions\\s1\\transcript.json."},{"role":"user","content":"<global path=\"C:\\Users\\A\\.yy\\memories\\global\">\n<project path=\"C:\\Users\\A\\.yy\\memories\\projects\\p1\">"}]}`)
	reqB := []byte(`{"model":"m","messages":[{"role":"system","content":"Edit D:\\Profiles\\B\\.yy\\sessions\\s9\\transcript.json."},{"role":"user","content":"<global path=\"D:\\Profiles\\B\\.yy\\memories\\global\">\n<project path=\"D:\\Profiles\\B\\.yy\\memories\\projects\\p2\">"}]}`)
	if HashRequest(reqA) != HashRequest(reqB) {
		t.Fatal("home folder or memory paths changed the request hash")
	}
	changedPrompt := modelRequest(`C:\Temp\run1`, "2026-01-01", `C:\home\.yy\sessions\s1\transcript.json`, "read other.txt")
	if HashRequest(base) == HashRequest(changedPrompt) {
		t.Fatal("a changed user prompt did not change the hash")
	}
	changedTools := modelRequest(`C:\Temp\run1`, "2026-01-01", `C:\home\.yy\sessions\s1\transcript.json`, "read note.txt", "read_file", "write_file")
	if HashRequest(base) == HashRequest(changedTools) {
		t.Fatal("a changed tool list did not change the hash")
	}
}

func TestReplayServerServesInOrder(t *testing.T) {
	b1 := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "one")
	b2 := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "two")
	f := ReplayFixture{
		CaseID:        "c1",
		PromptVersion: "pv",
		Exchanges: []ReplayExchange{
			{RequestHash: HashRequest(b1), ContentType: "text/event-stream", Body: "data: first\n\n"},
			{RequestHash: HashRequest(b2), Status: http.StatusBadRequest, ContentType: "application/json", Body: `{"error":"bad"}`},
		},
	}
	log := &ReplayLog{}
	srv := httptest.NewServer(ReplayServer(f, log))
	defer srv.Close()

	post := func(body []byte) (*http.Response, string) {
		t.Helper()
		resp, err := http.Post(srv.URL+"/chat/completions", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, string(raw)
	}
	resp, body := post(b1)
	if resp.StatusCode != http.StatusOK || body != "data: first\n\n" {
		t.Fatalf("first response = %d %q, want 200 SSE body", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("first content type = %q, want text/event-stream", ct)
	}
	resp, body = post(b2)
	if resp.StatusCode != http.StatusBadRequest || body != `{"error":"bad"}` {
		t.Fatalf("second response = %d %q, want the recorded 400", resp.StatusCode, body)
	}
	seen := log.Seen()
	if len(seen) != 2 || seen[0].Drifted || seen[1].Drifted {
		t.Fatalf("seen = %+v, want two matching exchanges", seen)
	}
	if seen[0].Index != 1 || seen[1].Index != 2 || seen[0].RequestHash != HashRequest(b1) {
		t.Fatalf("seen = %+v, want ordered hashes", seen)
	}
}

func TestReplayServerMarksDriftAndExtra(t *testing.T) {
	recorded := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "original prompt")
	changed := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "changed prompt")
	f := ReplayFixture{
		CaseID: "c1",
		Exchanges: []ReplayExchange{
			{RequestHash: HashRequest(recorded), Body: "data: recorded\n\n"},
		},
	}
	log := &ReplayLog{}
	srv := httptest.NewServer(ReplayServer(f, log))
	defer srv.Close()

	post := func(body []byte) *http.Response {
		t.Helper()
		resp, err := http.Post(srv.URL+"/chat/completions", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp
	}
	if resp := post(changed); resp.StatusCode != http.StatusOK {
		t.Fatalf("drifted request got %d, want the recorded answer replayed", resp.StatusCode)
	}
	if resp := post(recorded); resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("extra request got %d, want 500", resp.StatusCode)
	}
	seen := log.Seen()
	if len(seen) != 2 {
		t.Fatalf("seen = %+v, want 2", seen)
	}
	if !seen[0].Drifted || seen[0].RecordedHash != HashRequest(recorded) || seen[0].RequestHash != HashRequest(changed) {
		t.Fatalf("first seen = %+v, want drifted with both hashes", seen[0])
	}
	if !seen[1].Extra || seen[1].Index != 2 {
		t.Fatalf("second seen = %+v, want extra at index 2", seen[1])
	}
}

func TestRecorderProxiesAndBuildsFixture(t *testing.T) {
	var gotPath, gotAuth, gotQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: echo "+string(raw)+"\n\n")
	}))
	defer upstream.Close()

	rec := &Recorder{Upstream: upstream.URL, APIKey: "real-key"}
	srv := httptest.NewServer(rec.Handler())
	defer srv.Close()

	reqBody := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "hello")
	resp, err := http.Post(srv.URL+"/v1/chat/completions?x=1", "application/json", strings.NewReader(string(reqBody)))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(string(raw), "data: echo ") {
		t.Fatalf("proxy response = %d %q", resp.StatusCode, raw)
	}
	if gotPath != "/v1/chat/completions" || gotQuery != "x=1" {
		t.Fatalf("upstream saw %s?%s, want the original path and query", gotPath, gotQuery)
	}
	if gotAuth != "Bearer real-key" {
		t.Fatalf("upstream authorization = %q, want the recorder key", gotAuth)
	}
	o := Outcome{Tools: []string{"read_file"}, Final: "done"}
	f := rec.Fixture("c1", "m", "pv", o)
	if f.CaseID != "c1" || f.Model != "m" || f.PromptVersion != "pv" || f.RecordedAt == "" {
		t.Fatalf("fixture metadata = %+v", f)
	}
	if len(f.Exchanges) != 1 {
		t.Fatalf("exchanges = %d, want 1", len(f.Exchanges))
	}
	ex := f.Exchanges[0]
	if ex.RequestHash != HashRequest(reqBody) || ex.Status != http.StatusOK || ex.ContentType != "text/event-stream" {
		t.Fatalf("exchange = %+v", ex)
	}
	if !strings.Contains(ex.Body, `"read_file"`) {
		t.Fatalf("exchange body = %q, want the upstream SSE body", ex.Body)
	}
	if !reflect.DeepEqual(f.Tools, []string{"read_file"}) || f.Final != "done" {
		t.Fatalf("fixture outcome = %+v", f)
	}
}

func TestRecorderUpstreamFailure(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := upstream.URL
	upstream.Close()
	srv := httptest.NewServer((&Recorder{Upstream: url}).Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/chat/completions", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", resp.StatusCode)
	}
}

func TestReplayFixtureFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "case.json")
	f := ReplayFixture{
		CaseID:        "c1",
		Model:         "m",
		PromptVersion: "pv",
		RecordedAt:    "2026-01-01T00:00:00Z",
		Exchanges:     []ReplayExchange{{RequestHash: "h", ContentType: "text/event-stream", Body: "data: x\n\n"}},
		Tools:         []string{"read_file"},
		Final:         "done",
	}
	if err := SaveReplayFixture(path, f); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temporary file left behind: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("fixture mode = %o, want 600", info.Mode().Perm())
		}
	}
	got, err := LoadReplayFixture(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reflect.DeepEqual(got, f) {
		t.Fatalf("round trip = %+v, want %+v", got, f)
	}
	if _, err := LoadReplayFixture(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("loading a missing fixture succeeded")
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadReplayFixture(bad); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("bad fixture error = %v, want the path in it", err)
	}
}

func TestDiffReplay(t *testing.T) {
	f := ReplayFixture{
		CaseID:    "c1",
		Exchanges: []ReplayExchange{{RequestHash: "h1"}, {RequestHash: "h2"}},
		Tools:     []string{"read_file"},
		Final:     "done",
	}
	unchanged := func() *ReplayLog {
		l := &ReplayLog{}
		l.add(ReplaySeen{Index: 1, RequestHash: "h1", RecordedHash: "h1"})
		l.add(ReplaySeen{Index: 2, RequestHash: "h2", RecordedHash: "h2"})
		return l
	}
	o := Outcome{Tools: []string{"read_file"}, Final: "done"}
	if d := DiffReplay(f, o, unchanged()); d.Changed || d.Drifted || d.ToolsChanged || d.FinalChanged || d.Detail != "" || d.Requests != 2 {
		t.Fatalf("unchanged diff = %+v, want no change", d)
	}

	drift := &ReplayLog{}
	drift.add(ReplaySeen{Index: 1, RequestHash: "h1", RecordedHash: "h1"})
	drift.add(ReplaySeen{Index: 2, RequestHash: "other", RecordedHash: "h2", Drifted: true})
	d := DiffReplay(f, o, drift)
	if !d.Changed || !d.Drifted || d.DriftAt != 2 {
		t.Fatalf("drift diff = %+v, want drift at request 2", d)
	}
	if !strings.Contains(d.Detail, "request 2 differs from the recording") {
		t.Fatalf("drift detail = %q", d.Detail)
	}

	extra := &ReplayLog{}
	extra.add(ReplaySeen{Index: 1, RequestHash: "h1", RecordedHash: "h1"})
	extra.add(ReplaySeen{Index: 2, RequestHash: "h2", RecordedHash: "h2"})
	extra.add(ReplaySeen{Index: 3, RequestHash: "h3", Extra: true})
	d = DiffReplay(f, o, extra)
	if !d.Drifted || d.DriftAt != 3 || !strings.Contains(d.Detail, "no recorded answer") {
		t.Fatalf("extra diff = %+v, want a missing recorded answer at 3", d)
	}

	toolsChanged := Outcome{Tools: []string{"read_file", "write_file"}, Final: "done"}
	d = DiffReplay(f, toolsChanged, unchanged())
	if !d.Changed || !d.ToolsChanged || d.FinalChanged || !strings.Contains(d.Detail, "tool sequence") {
		t.Fatalf("tool diff = %+v, want a tool sequence change", d)
	}

	finalChanged := Outcome{Tools: []string{"read_file"}, Final: "something else"}
	d = DiffReplay(f, finalChanged, unchanged())
	if !d.Changed || d.ToolsChanged || !d.FinalChanged || !strings.Contains(d.Detail, "final answer changed") {
		t.Fatalf("final diff = %+v, want a final answer change", d)
	}

	noFinal := f
	noFinal.Final = ""
	if d := DiffReplay(noFinal, Outcome{Tools: []string{"read_file"}, Final: "anything"}, unchanged()); d.FinalChanged {
		t.Fatalf("a fixture without a recorded final compared the final answer: %+v", d)
	}

	// A nil log is allowed and means the replay was not observed.
	if d := DiffReplay(f, o, nil); d.Changed || d.Requests != 0 {
		t.Fatalf("nil log diff = %+v, want no observed requests and no change", d)
	}
}

func TestRecorderReplayEndToEnd(t *testing.T) {
	b1 := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "read note.txt")
	b2 := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "summarize it")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(raw), "summarize it") {
			_, _ = io.WriteString(w, "data: final answer\n\n")
			return
		}
		_, _ = io.WriteString(w, "data: tool call\n\n")
	}))
	defer upstream.Close()

	rec := &Recorder{Upstream: upstream.URL}
	recSrv := httptest.NewServer(rec.Handler())
	defer recSrv.Close()
	postTo := func(base string, body []byte) (int, string) {
		t.Helper()
		resp, err := http.Post(base+"/chat/completions", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	if code, body := postTo(recSrv.URL, b1); code != http.StatusOK || body != "data: tool call\n\n" {
		t.Fatalf("record 1 = %d %q", code, body)
	}
	if code, body := postTo(recSrv.URL, b2); code != http.StatusOK || body != "data: final answer\n\n" {
		t.Fatalf("record 2 = %d %q", code, body)
	}
	o := Outcome{Tools: []string{"read_file"}, Final: "final answer"}
	f := rec.Fixture("c1", "m", "pv", o)

	log := &ReplayLog{}
	replaySrv := httptest.NewServer(ReplayServer(f, log))
	defer replaySrv.Close()
	if code, body := postTo(replaySrv.URL, b1); code != http.StatusOK || body != "data: tool call\n\n" {
		t.Fatalf("replay 1 = %d %q", code, body)
	}
	if code, body := postTo(replaySrv.URL, b2); code != http.StatusOK || body != "data: final answer\n\n" {
		t.Fatalf("replay 2 = %d %q", code, body)
	}
	if d := DiffReplay(f, o, log); d.Changed {
		t.Fatalf("replay of the same conversation changed: %+v", d)
	}

	// The same conversation run from another folder on another day still
	// matches: only the prompt changed.
	sameElsewhere := modelRequest(`D:\elsewhere`, "2026-06-01", `D:\home\sessions\z\transcript.json`, "read note.txt")
	sameLog := &ReplayLog{}
	sameSrv := httptest.NewServer(ReplayServer(f, sameLog))
	defer sameSrv.Close()
	if code, _ := postTo(sameSrv.URL, sameElsewhere); code != http.StatusOK {
		t.Fatalf("replay elsewhere status = %d", code)
	}
	if d := DiffReplay(f, o, sameLog); d.Drifted {
		t.Fatalf("a different folder or date counted as drift: %+v", d)
	}

	// A changed prompt drifts at the first request, and the diff names it.
	changed := modelRequest(`C:\w`, "2026-01-01", `C:\h\sessions\a\transcript.json`, "read other.txt")
	driftLog := &ReplayLog{}
	driftSrv := httptest.NewServer(ReplayServer(f, driftLog))
	defer driftSrv.Close()
	if code, _ := postTo(driftSrv.URL, changed); code != http.StatusOK {
		t.Fatalf("drift replay status = %d", code)
	}
	d := DiffReplay(f, o, driftLog)
	if !d.Drifted || d.DriftAt != 1 || !strings.Contains(d.Detail, "request 1 differs") {
		t.Fatalf("changed prompt diff = %+v, want drift at request 1", d)
	}
}
