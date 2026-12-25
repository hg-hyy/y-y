package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestSameModelRetryRecoversFrom5xx checks a model request that gets a 5xx is
// resent on the same model after the jittered backoff, with the same body.
func TestSameModelRetryRecoversFrom5xx(t *testing.T) {
	waits := recordRetryWait(t)
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(body))
		n := len(bodies)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"busy"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	tr := &sameModelRetryTransport{base: http.DefaultTransport, rand: func() float64 { return 0.5 }}
	client := &http.Client{Transport: tr}
	req, _ := http.NewRequest("POST", srv.URL, strings.NewReader(`{"model":"main","messages":[]}`))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(data) != `{"ok":true}` {
		t.Fatalf("answer = %d %q, want the retried 200", resp.StatusCode, data)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] {
		t.Fatalf("bodies = %v, want the same request sent twice", bodies)
	}
	if len(*waits) != 1 || (*waits)[0] != 1400*time.Millisecond {
		t.Fatalf("waits = %v, want one 1.4s jittered wait (rand 0.5)", *waits)
	}
}

// TestSameModelRetryGivesUpAfterAttempts checks a request that keeps failing
// transiently is tried modelRetryAttempts+1 times and the last answer is
// handed back whole.
func TestSameModelRetryGivesUpAfterAttempts(t *testing.T) {
	waits := recordRetryWait(t)
	calls := 0
	stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(`{"error":"still busy"}`)), Header: http.Header{}}, nil
	})
	tr := &sameModelRetryTransport{base: stub, rand: func() float64 { return 0 }}
	req, _ := http.NewRequest("POST", "http://x/v1/chat/completions", strings.NewReader(`{"model":"main"}`))
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if calls != modelRetryAttempts+1 {
		t.Fatalf("calls = %d, want %d", calls, modelRetryAttempts+1)
	}
	if resp.StatusCode != 503 || !strings.Contains(string(data), "still busy") {
		t.Fatalf("final answer = %d %q, want the last 503 body", resp.StatusCode, data)
	}
	if len(*waits) != modelRetryAttempts {
		t.Fatalf("waits = %v, want %d", *waits, modelRetryAttempts)
	}
}

// TestSameModelRetryFailureClasses checks the retry classes: rate-limit 429s
// and 5xx are retried with Retry-After (capped at 30s) or the short backoff,
// a 4xx whose body is not the API's error object is treated as a transient
// gateway failure, while quota 429s, well-formed 400/401/403 and requests
// without a model field are handed back untouched.
func TestSameModelRetryFailureClasses(t *testing.T) {
	wellFormed := `{"model":"main","error":{"message":"no"}}`
	cases := []struct {
		name       string
		body       string
		status     int
		retryAfter string
		wantCalls  int
		wantWait   func(time.Duration) bool
	}{
		{"429 with Retry-After", `{"model":"main"}`, 429, "3", 2, func(d time.Duration) bool { return d == 3*time.Second }},
		{"429 Retry-After capped", `{"model":"main"}`, 429, "60", 2, func(d time.Duration) bool { return d == 30*time.Second }},
		{"429 without header", `{"model":"main"}`, 429, "", 2, withinBackoff},
		{"quota 429", `{"model":"main","error":"insufficient_quota"}`, 429, "1", 1, nil},
		{"400", wellFormed, 400, "", 1, nil},
		{"401", wellFormed, 401, "", 1, nil},
		{"403", wellFormed, 403, "", 1, nil},
		{"400 with string error body", `{"model":"main","error":"gateway refused"}`, 400, "", 2, withinBackoff},
		{"401 with string error body", `{"model":"main","error":"bad key"}`, 401, "", 1, nil},
		{"403 with string error body", `{"model":"main","error":"forbidden"}`, 403, "", 1, nil},
		{"no model field", `{"input":"hello"}`, 503, "", 1, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			waits := recordRetryWait(t)
			calls := 0
			stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				h := http.Header{}
				if c.retryAfter != "" {
					h.Set("Retry-After", c.retryAfter)
				}
				return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(c.body)), Header: h}, nil
			})
			tr := &sameModelRetryTransport{base: stub, attempts: 1, rand: func() float64 { return 0.5 }}
			req, _ := http.NewRequest("POST", "http://x/v1/chat/completions", strings.NewReader(c.body))
			resp, err := tr.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if calls != c.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, c.wantCalls)
			}
			if c.wantWait == nil {
				if len(*waits) != 0 {
					t.Fatalf("waits = %v, want none", *waits)
				}
				return
			}
			if len(*waits) != 1 || !c.wantWait((*waits)[0]) {
				t.Fatalf("waits = %v, want one wait of the expected length", *waits)
			}
		})
	}
}

// TestSameModelRetryStopsWhenCancelled checks a retry wait cancelled with the
// request is not followed by another attempt.
func TestSameModelRetryStopsWhenCancelled(t *testing.T) {
	calls := 0
	stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(`{}`)), Header: http.Header{}}, nil
	})
	tr := &sameModelRetryTransport{base: stub, sleep: func(context.Context, time.Duration) error { return context.Canceled }}
	req, _ := http.NewRequest("POST", "http://x/v1/chat/completions", strings.NewReader(`{"model":"main"}`))
	resp, err := tr.RoundTrip(req)
	if !errors.Is(err, context.Canceled) || resp != nil {
		t.Fatalf("RoundTrip = %v, %v; want the cancellation error", resp, err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (no resend after cancellation)", calls)
	}
}

// TestSameModelRetryEndToEnd runs the real agent with no retry_model: the
// first model answer is a 503, the transport waits and resends the same
// request on the same model, and the turn finishes on that answer.
func TestSameModelRetryEndToEnd(t *testing.T) {
	isolateProfile(t)
	waits := recordRetryWait(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{status: 503, errBody: `{"error":{"message":"overloaded"}}`},
		modelTurn{text: "answered after retry"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (503 then the same model again)", got)
	}
	if fm.bodyAt(0)["model"] != "m" || fm.bodyAt(1)["model"] != "m" {
		t.Fatalf("models = %v then %v, want m both times", fm.bodyAt(0)["model"], fm.bodyAt(1)["model"])
	}
	if len(*waits) != 1 || !withinBackoff((*waits)[0]) {
		t.Fatalf("waits = %v, want one wait in 800ms..2s", *waits)
	}
	if got := lastReplyText(a); !strings.Contains(got, "answered after retry") {
		t.Fatalf("reply = %q, want the retried answer", got)
	}
}
