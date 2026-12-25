package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestNormalizeErrorBody checks a failed answer whose body is not the API's
// error object is rewritten into that shape, keeping the upstream message,
// while a body that already carries an error object is left alone.
func TestNormalizeErrorBody(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantMsg  string
		wantSame bool
	}{
		{"error object untouched", `{"error":{"message":"bad request","type":"invalid_request_error"}}`, "bad request", true},
		{"string error", `{"error":"gateway timeout"}`, "gateway timeout", false},
		{"top-level message", `{"message":"model overloaded","type":"server_error"}`, "model overloaded", false},
		{"plain text", `<html>502 Bad Gateway</html>`, `<html>502 Bad Gateway</html>`, false},
		{"empty body", ``, "the model service returned an empty error", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeErrorBody([]byte(c.body))
			if c.wantSame {
				if string(got) != c.body {
					t.Fatalf("normalizeErrorBody(%q) = %q, want it unchanged", c.body, got)
				}
				return
			}
			var out struct {
				Error struct {
					Message string `json:"message"`
					Type    string `json:"type"`
					Code    string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(got, &out); err != nil {
				t.Fatalf("normalized body %q is not JSON: %v", got, err)
			}
			if out.Error.Message != c.wantMsg || out.Error.Type != "upstream_error" || out.Error.Code != "upstream_error" {
				t.Fatalf("normalized error = %+v, want message %q typed upstream_error", out.Error, c.wantMsg)
			}
		})
	}
}

// TestErrorBodyTransportNormalizesFailedAnswer checks the transport rewrites
// a failed answer's string error body and leaves a successful one untouched.
func TestErrorBodyTransportNormalizesFailedAnswer(t *testing.T) {
	stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"error":"upstream down"}`
		status := http.StatusBadGateway
		if r.URL.Path == "/ok" {
			body, status = `{"error":"not a failure"}`, http.StatusOK
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})
	tr := &errorBodyTransport{base: stub}
	get := func(path string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", "http://x"+path, strings.NewReader(`{"model":"main"}`))
		resp, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp, string(data)
	}
	resp, body := get("/fail")
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(body, `"message":"upstream down"`) {
		t.Fatalf("failed answer = %d %q, want the rewritten error object", resp.StatusCode, body)
	}
	if _, body := get("/ok"); body != `{"error":"not a failure"}` {
		t.Fatalf("successful answer body = %q, want it untouched", body)
	}
}

// TestStringErrorBodyIsRetried checks a 400 whose body is a string error is
// treated as a transient gateway failure: the request is sent again and the
// turn finishes on the retried answer.
func TestStringErrorBodyIsRetried(t *testing.T) {
	isolateProfile(t)
	recordRetryWait(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{status: 400, errBody: `{"error":"gateway hiccup"}`},
		modelTurn{text: "recovered after the gateway hiccup"},
	)
	yes := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (400 string body then the retry)", got)
	}
	if got := lastReplyText(a); !strings.Contains(got, "recovered after the gateway hiccup") {
		t.Fatalf("reply = %q, want the retried answer", got)
	}
	if e := a.turns.Peek()[1].err.Peek(); e != "" {
		t.Fatalf("turn error = %q, want none after the retry succeeded", e)
	}
}

// TestStringErrorBodyFailureShowsUpstreamMessage checks a turn that keeps
// getting a string error body fails with the upstream message instead of the
// SDK's JSON decode error, after all same-model retries.
func TestStringErrorBodyFailureShowsUpstreamMessage(t *testing.T) {
	isolateProfile(t)
	recordRetryWait(t)
	refused := modelTurn{status: 400, errBody: `{"error":"the gateway refused this"}`}
	fm, baseURL := newFakeModel(t, refused, refused, refused, refused, refused)
	yes := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != modelRetryAttempts+1 {
		t.Fatalf("model requests = %d, want %d", got, modelRetryAttempts+1)
	}
	msg := a.turns.Peek()[1].err.Peek()
	if !strings.Contains(msg, "the gateway refused this") {
		t.Fatalf("turn error = %q, want the upstream message", msg)
	}
	if strings.Contains(msg, "cannot unmarshal") || strings.Contains(msg, "apierror") {
		t.Fatalf("turn error = %q, want no SDK decode error", msg)
	}
}

// TestRateLimitRetryShowsInTurnNote checks a 429 retry shows in the turn's
// note line while it waits, and the line is cleared once the retry answers.
func TestRateLimitRetryShowsInTurnNote(t *testing.T) {
	isolateProfile(t)
	waits := recordRetryWait(t)
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	fm, baseURL := newFakeModel(t,
		modelTurn{status: 429, errBody: `{"error":{"message":"rate limited","type":"rate_limit_error"}}`},
		modelTurn{text: "answer after the retry", gate: gate},
	)
	yes := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitRequests(t, tt, fm, 2)
	for i := 0; i < 5; i++ {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	note := a.turns.Peek()[1].note.Peek()
	if !strings.Contains(note, "retrying in") || !strings.Contains(note, "(attempt 1/4)") {
		t.Fatalf("turn note during the retry = %q, want the retry status", note)
	}
	open()
	waitTurnDone(t, tt, a, 2)
	if got := lastReplyText(a); !strings.Contains(got, "answer after the retry") {
		t.Fatalf("reply = %q, want the retried answer", got)
	}
	if note := a.turns.Peek()[1].note.Peek(); note != "" {
		t.Fatalf("turn note after the retry = %q, want cleared", note)
	}
	if len(*waits) != 1 || !withinBackoff((*waits)[0]) {
		t.Fatalf("waits = %v, want one wait in 800ms..2s", *waits)
	}
}

// TestSameModelRetryBacksOffExponentially checks the wait before each
// same-model retry doubles when the answer carries no Retry-After, and stops
// at the cap.
func TestSameModelRetryBacksOffExponentially(t *testing.T) {
	waits := recordRetryWait(t)
	stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"busy"}}`)), Header: http.Header{}}, nil
	})
	tr := &sameModelRetryTransport{base: stub, rand: func() float64 { return 0 }}
	req, _ := http.NewRequest("POST", "http://x/v1/chat/completions", strings.NewReader(`{"model":"main"}`))
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	want := []time.Duration{800 * time.Millisecond, 1600 * time.Millisecond, 3200 * time.Millisecond, 6400 * time.Millisecond}
	if len(*waits) != len(want) {
		t.Fatalf("waits = %v, want %d waits", *waits, len(want))
	}
	for i, w := range want {
		if (*waits)[i] != w {
			t.Fatalf("wait %d = %s, want %s (all: %v)", i+1, (*waits)[i], w, *waits)
		}
	}
	if got := retryWaitFor(nil, 5, 1); got != retryBackoffCap {
		t.Fatalf("wait before retry 5 = %s, want the %s cap", got, retryBackoffCap)
	}
}
