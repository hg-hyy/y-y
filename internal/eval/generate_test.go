package eval

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSessionTrace writes a trace file with the given records to a fresh
// session folder.
func writeSessionTrace(t *testing.T, recs ...TraceRecord) string {
	t.Helper()
	dir := t.TempDir()
	for _, rec := range recs {
		if err := AppendTrace(dir, rec); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestGenerateFixtureFromDownVote checks a down-voted turn becomes a replay
// fixture holding that turn's exchanges, with the profile folder, keys and
// email redacted, and that replaying it serves the recorded failure back.
func TestGenerateFixtureFromDownVote(t *testing.T) {
	home := `C:\Users\alice`
	dir := writeSessionTrace(t,
		TraceRecord{
			Turn: 1, Method: "POST", Path: "/v1/chat/completions",
			Request:  `{"model":"m","messages":[{"role":"user","content":"first, cwd ` + `C:\\Users\\alice\\proj` + `"}]}`,
			Status:   200,
			Response: "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n",
		},
		TraceRecord{
			Turn: 2, Method: "POST", Path: "/v1/chat/completions",
			Request:     `{"model":"m","messages":[{"role":"user","content":"read C:\\Users\\alice\\notes.txt, key sk-secret1234567890, mail alice@example.com"}]}`,
			Status:      500,
			ContentType: "application/json",
			Response:    `{"error":{"message":"upstream failed for C:\\Users\\alice\\notes.txt (alice@example.com)","key":"sk-secret1234567890"}}`,
		},
	)
	if err := os.WriteFile(filepath.Join(dir, "feedback.json"), []byte(`{"1":"up","2":"down"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if f.CaseID != "feedback-down-voted-turn-2" {
		t.Errorf("case id = %q, want feedback-down-voted-turn-2", f.CaseID)
	}
	if f.Failure != "down-voted turn 2" {
		t.Errorf("failure = %q, want the down-voted turn 2", f.Failure)
	}
	if f.Model != "m" {
		t.Errorf("model = %q, want m", f.Model)
	}
	if len(f.Exchanges) != 1 {
		t.Fatalf("exchanges = %d, want just the down-voted turn", len(f.Exchanges))
	}
	ex := f.Exchanges[0]
	for _, leak := range []string{"alice", "sk-secret1234567890", "alice@example.com", `C:\Users\`} {
		if strings.Contains(ex.Request, leak) || strings.Contains(ex.Body, leak) {
			t.Errorf("fixture leaks %q: request %q body %q", leak, ex.Request, ex.Body)
		}
	}
	for _, want := range []string{"<home>", "<redacted>", "<email>"} {
		if !strings.Contains(ex.Request, want) && !strings.Contains(ex.Body, want) {
			t.Errorf("fixture lacks the %q placeholder: request %q body %q", want, ex.Request, ex.Body)
		}
	}
	if ex.RequestHash != HashRequest([]byte(ex.Request)) {
		t.Error("request hash does not match the redacted request it carries")
	}
	if ex.Status != 500 || !strings.Contains(ex.Body, "upstream failed") {
		t.Errorf("recorded failure = status %d body %q, want the upstream 500", ex.Status, ex.Body)
	}

	// The fixture survives a save and load and replays the same failure.
	path := filepath.Join(t.TempDir(), f.CaseID+".json")
	if err := SaveReplayFixture(path, f); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadReplayFixture(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Failure != f.Failure || len(loaded.Exchanges) != 1 || loaded.Exchanges[0].Request != ex.Request {
		t.Fatalf("loaded fixture = %+v, want the generated one", loaded)
	}
	var log ReplayLog
	srv := httptest.NewServer(ReplayServer(loaded, &log))
	defer srv.Close()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(loaded.Exchanges[0].Request))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 500 || string(body) != loaded.Exchanges[0].Body {
		t.Fatalf("replay = status %d body %q, want the recorded 500 %q", resp.StatusCode, body, loaded.Exchanges[0].Body)
	}
	if seen := log.Seen(); len(seen) != 1 || seen[0].Drifted {
		t.Fatalf("replay log = %+v, want one matching request", seen)
	}
}

// TestGenerateFixtureFromDeadLetter checks a dead letter picks the trace
// exchange that mentions its call id and names the tool and reason.
func TestGenerateFixtureFromDeadLetter(t *testing.T) {
	dir := writeSessionTrace(t,
		TraceRecord{Turn: 1, Request: `{"messages":[{"content":"hello"}]}`, Status: 200, Response: "ok"},
		TraceRecord{Turn: 2, Request: `{"messages":[{"content":"call call-9 write_file"}]}`, Status: 200, Response: "data: done\n\n"},
	)
	dead := `{"at":"2026-12-27T01:02:03Z","call_id":"call-9","tool":"write_file","reason":"outcome unknown"}`
	if err := os.WriteFile(filepath.Join(dir, "deadletter.jsonl"), []byte(dead+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := GenerateFixture(FailureSource{Kind: SourceDeadLetter, Dir: dir, CallID: "call-9", Home: `C:\Users\alice`})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Exchanges) != 1 || !strings.Contains(f.Exchanges[0].Request, "call-9") {
		t.Fatalf("exchanges = %+v, want only the one mentioning call-9", f.Exchanges)
	}
	for _, want := range []string{"write_file", "call-9", "outcome unknown"} {
		if !strings.Contains(f.Failure, want) {
			t.Errorf("failure %q lacks %q", f.Failure, want)
		}
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceDeadLetter, Dir: dir, CallID: "missing"}); err == nil {
		t.Fatal("a missing dead letter generated a fixture, want an error")
	}
}

// TestGenerateFixtureFromFailedExchange checks a failed model exchange is
// picked from the trace, and that a clean trace has nothing to generate.
func TestGenerateFixtureFromFailedExchange(t *testing.T) {
	dir := writeSessionTrace(t,
		TraceRecord{Turn: 1, Request: `{"model":"m"}`, Status: 200, Response: "ok"},
		TraceRecord{Turn: 2, Request: `{"model":"m"}`, Status: 502, ContentType: "application/json", Response: `{"error":"bad gateway"}`},
	)
	f, err := GenerateFixture(FailureSource{Kind: SourceTrace, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Exchanges) != 1 || f.Exchanges[0].Status != 502 {
		t.Fatalf("exchanges = %+v, want the 502 exchange", f.Exchanges)
	}
	if !strings.Contains(f.Failure, "502") {
		t.Errorf("failure = %q, want the status 502", f.Failure)
	}
	clean := writeSessionTrace(t, TraceRecord{Turn: 1, Request: `{"model":"m"}`, Status: 200, Response: "ok"})
	if _, err := GenerateFixture(FailureSource{Kind: SourceTrace, Dir: clean}); err == nil {
		t.Fatal("a clean trace generated a fixture, want an error")
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: clean}); err == nil {
		t.Fatal("a session without feedback.json generated a fixture, want an error")
	}
}

// TestRedactCoversPathsKeysAndEmails checks each pattern Redact promises to
// remove, in plain text and in JSON-escaped form, and that extra literals
// are removed too.
func TestRedactCoversPathsKeysAndEmails(t *testing.T) {
	cases := []struct{ in, want string }{
		{`open C:\Users\alice\proj\a.txt`, `open <home>\proj\a.txt`},
		{`open C:\\Users\\alice\\proj\\a.txt`, `open <home>\\proj\\a.txt`},
		{`open /home/alice/proj`, `open <home>/proj`},
		{`open /Users/alice/proj`, `open <home>/proj`},
		{`Authorization: Bearer abc.def-123`, `Authorization: Bearer <redacted>`},
		{`key sk-proj-ABCDEF123456`, `key <redacted>`},
		{`token ghp_ABCDEF1234567890`, `token <redacted>`},
		{`{"api_key":"hunter2","model":"m"}`, `{"api_key":"<redacted>","model":"m"}`},
		{`{"password":"p@ss"}`, `{"password":"<redacted>"}`},
		{`mail alice@example.com now`, `mail <email> now`},
		{`workspace D:\work\secret at /srv/private`, `workspace <home> at <home>`},
	}
	for _, tc := range cases {
		got := Redact(tc.in, `C:\Users\alice`, `D:\work\secret`, `/srv/private`)
		if got != tc.want {
			t.Errorf("Redact(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	// The home folder itself, its slash form and its JSON-escaped form are
	// all replaced.
	for _, in := range []string{`C:\Users\alice`, `C:/Users/alice`, `C:\\Users\\alice`} {
		if got := Redact(in, `C:\Users\alice`); strings.Contains(strings.ToLower(got), "alice") {
			t.Errorf("Redact(%q) = %q still names the user", in, got)
		}
	}
}

// TestGenerateFixtureErrorsAndSources checks the remaining ways a fixture is
// asked for: an empty folder, an unknown source, a failed exchange recorded
// as an error, a down-voted turn with no matching trace, damaged feedback,
// a missing or damaged dead letter, and the trace fallbacks when records
// carry no turn or no record mentions the dead letter.
func TestGenerateFixtureErrorsAndSources(t *testing.T) {
	home := `C:\Users\alice`
	if _, err := GenerateFixture(FailureSource{Kind: SourceTrace, Dir: " "}); err == nil {
		t.Error("an empty session folder generated a fixture, want an error")
	}
	empty := t.TempDir()
	if _, err := GenerateFixture(FailureSource{Kind: SourceTrace, Dir: empty}); err == nil {
		t.Error("a folder without a trace generated a fixture, want an error")
	}
	bad := t.TempDir()
	if err := os.Mkdir(TracePath(bad), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceTrace, Dir: bad}); err == nil {
		t.Error("a trace path that is a directory generated a fixture, want an error")
	}

	dir := writeSessionTrace(t,
		TraceRecord{Turn: 1, Request: `{"model":"m"}`, Status: 200, Response: "ok"},
		TraceRecord{Turn: 2, Request: `{"model":"m"}`, Error: "connection reset"},
	)
	if _, err := GenerateFixture(FailureSource{Kind: "bogus", Dir: dir}); err == nil {
		t.Error("an unknown failure source generated a fixture, want an error")
	}
	f, err := GenerateFixture(FailureSource{Kind: SourceTrace, Dir: dir, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.Failure, "connection reset") || len(f.Exchanges) != 1 || f.Exchanges[0].Status != 0 {
		t.Fatalf("error exchange = %+v, want the recorded connection reset", f)
	}
	if f.CaseID == "" || strings.ContainsAny(f.CaseID, " :") {
		t.Errorf("case id = %q, want a safe file name", f.CaseID)
	}

	feedback := `{"2":"down","9":"down","x":"down","0":"down"}`
	if err := os.WriteFile(filepath.Join(dir, "feedback.json"), []byte(feedback), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err = GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir, Turn: 2, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if f.Failure != "down-voted turn 2" || len(f.Exchanges) != 1 {
		t.Fatalf("explicit turn = %+v, want turn 2", f)
	}
	f, err = GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if f.Failure != "down-voted turn 2" {
		t.Fatalf("first down vote = %+v, want turn 2", f)
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir, Turn: 1}); err == nil {
		t.Error("a turn that is not rated down generated a fixture, want an error")
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir, Turn: 9}); err == nil {
		t.Error("a down-voted turn without a trace generated a fixture, want an error")
	}

	dir2 := writeSessionTrace(t, TraceRecord{Turn: 1, Request: `{"model":"m"}`, Status: 200, Response: "ok"})
	if err := os.WriteFile(filepath.Join(dir2, "feedback.json"), []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir2}); err == nil {
		t.Error("damaged feedback.json generated a fixture, want an error")
	}
	if err := os.WriteFile(filepath.Join(dir2, "feedback.json"), []byte(`{"1":"up"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir2}); err == nil {
		t.Error("feedback without a down vote generated a fixture, want an error")
	}

	dir3 := writeSessionTrace(t, TraceRecord{Turn: 1, Request: `{"model":"m","messages":[{"content":"call call-1"}]}`, Status: 200, Response: "ok"})
	if _, err := GenerateFixture(FailureSource{Kind: SourceDeadLetter, Dir: dir3}); err == nil {
		t.Error("a folder without deadletter.jsonl generated a fixture, want an error")
	}
	dead := "not json\n" + `{"call_id":"call-1","tool":"write_file","reason":"unknown outcome"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir3, "deadletter.jsonl"), []byte(dead), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err = GenerateFixture(FailureSource{Kind: SourceDeadLetter, Dir: dir3, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Exchanges) != 1 || !strings.Contains(f.Failure, "write_file") {
		t.Fatalf("dead letter fixture = %+v, want the call-1 exchange", f)
	}

	dir4 := writeSessionTrace(t,
		TraceRecord{Request: `{"model":"m","messages":[{"content":"one"}]}`, Status: 200, Response: "ok"},
		TraceRecord{Request: `{"model":"m","messages":[{"content":"two"}]}`, Status: 200, Response: "ok"},
	)
	if err := os.WriteFile(filepath.Join(dir4, "feedback.json"), []byte(`{"1":"down"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err = GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir4, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Exchanges) != 2 {
		t.Fatalf("turn-less trace = %d exchanges, want both records", len(f.Exchanges))
	}
	if err := os.WriteFile(filepath.Join(dir4, "deadletter.jsonl"), []byte(`{"call_id":"call-none","tool":"bash","reason":"x"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err = GenerateFixture(FailureSource{Kind: SourceDeadLetter, Dir: dir4, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Exchanges) != 2 {
		t.Fatalf("unmatched dead letter = %d exchanges, want the whole trace", len(f.Exchanges))
	}

	if got := generatedCaseID("", "!!!"); got != "generated-case" {
		t.Errorf("generatedCaseID(empty) = %q, want generated-case", got)
	}
	if got := generatedCaseID("feedback", strings.Repeat("x", 60)); len(got) != 48 {
		t.Errorf("generatedCaseID long = %q, want 48 chars", got)
	}
	if got := modelOfRequest("not json"); got != "" {
		t.Errorf("modelOfRequest(damaged) = %q, want empty", got)
	}
	if got := Redact("a b", "", " "); got != "a b" {
		t.Errorf("Redact with empty literals = %q, want unchanged", got)
	}
}

// TestGeneratedFixtureJSONIsRedacted checks the saved file itself, not just
// the loaded struct, carries no user folder, key or email.
func TestGeneratedFixtureJSONIsRedacted(t *testing.T) {
	dir := writeSessionTrace(t, TraceRecord{
		Turn: 1, Request: `{"messages":[{"content":"C:\\Users\\bob\\secret sk-live-0123456789 bob@example.org"}]}`,
		Status: 500, Response: `{"error":"C:\\Users\\bob\\secret bob@example.org"}`,
	})
	if err := os.WriteFile(filepath.Join(dir, "feedback.json"), []byte(`{"1":"down"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := GenerateFixture(FailureSource{Kind: SourceFeedback, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"bob", "sk-live-0123456789", "bob@example.org", "Users\\\\bob"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("fixture JSON leaks %q: %s", leak, raw)
		}
	}
}
