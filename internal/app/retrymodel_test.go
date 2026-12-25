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

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// recordRetryWait records the waits before fallback retries instead of
// sleeping, and restores the real sleep when the test ends.
func recordRetryWait(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	old := retryModelSleep
	retryModelSleep = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	t.Cleanup(func() { retryModelSleep = old })
	return &waits
}

// withinBackoff reports whether a wait is inside the jittered short backoff
// used when a failed answer carries no Retry-After: 800ms up to 2s.
func withinBackoff(d time.Duration) bool {
	return d >= 800*time.Millisecond && d < 2*time.Second
}

// TestRetryModelTransportSwitchesOn5xx checks a main-model request that gets
// a 5xx is resent once with retry_model after the jittered backoff, the next
// request starts on the main model again (pinned except for the retry), and
// a request for another model (the summarizer, say) is left untouched.
func TestRetryModelTransportSwitchesOn5xx(t *testing.T) {
	waits := recordRetryWait(t)
	var mu sync.Mutex
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m := modelInBody(body)
		mu.Lock()
		models = append(models, m)
		mu.Unlock()
		if m == "backup" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"busy"}`))
	}))
	defer srv.Close()
	tr := &retryModelTransport{base: http.DefaultTransport, mainModel: "main", retryModel: "backup", rand: func() float64 { return 0.5 }}
	client := &http.Client{Transport: tr}
	do := func(model string) (int, string) {
		t.Helper()
		req, err := http.NewRequest("POST", srv.URL, strings.NewReader(`{"model":"`+model+`","messages":[]}`))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	if code, body := do("main"); code != 200 || body != `{"ok":true}` {
		t.Fatalf("main request = %d %q, want the retry model's 200", code, body)
	}
	if got := strings.Join(models, ","); got != "main,backup" {
		t.Fatalf("models seen = %s, want main,backup", got)
	}
	if len(*waits) != 1 || (*waits)[0] != 1400*time.Millisecond {
		t.Fatalf("waits = %v, want one 1.4s jittered wait (rand 0.5)", *waits)
	}
	models = nil
	do("main")
	if got := strings.Join(models, ","); got != "main,backup" {
		t.Fatalf("second request models = %s, want main,backup (the main model stays pinned)", got)
	}
	if len(*waits) != 2 {
		t.Fatalf("waits = %v, want one per retried request", *waits)
	}
	models = nil
	if code, _ := do("other"); code != 503 {
		t.Fatalf("other model = %d, want its own 503 untouched", code)
	}
	if got := strings.Join(models, ","); got != "other" {
		t.Fatalf("other model requests = %s, want other only", got)
	}
	if len(*waits) != 2 {
		t.Fatalf("waits = %v, want none for the other model", *waits)
	}
}

// TestRetryModelTransportRetriesTransportError checks a transport error is
// retried once with the retry model after a wait inside the jittered short
// backoff.
func TestRetryModelTransportRetriesTransportError(t *testing.T) {
	waits := recordRetryWait(t)
	calls := 0
	var models []string
	stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		models = append(models, modelInBody(body))
		if calls == 1 {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}}, nil
	})
	tr := &retryModelTransport{base: stub, mainModel: "main", retryModel: "backup"}
	req, _ := http.NewRequest("POST", "http://x/v1/chat/completions", strings.NewReader(`{"model":"main","stream":true}`))
	resp, err := tr.RoundTrip(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("RoundTrip = %v, %v; want the retry's 200", resp, err)
	}
	_ = resp.Body.Close()
	if calls != 2 || strings.Join(models, ",") != "main,backup" {
		t.Fatalf("calls=%d models=%v, want 2 and main,backup", calls, models)
	}
	if len(*waits) != 1 || !withinBackoff((*waits)[0]) {
		t.Fatalf("waits = %v, want one wait in 800ms..2s", *waits)
	}
}

// TestRetryModelTransportFailureClasses covers the retry classes: a
// rate-limit 429 is retried once on the retry model with the Retry-After
// wait (capped at 30s) or a jittered 800ms–2s backoff; a second failure is
// returned, never retried again; quota 429s and 400/401/403 answers are
// handed back untouched; and a 503 is retried.
func TestRetryModelTransportFailureClasses(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		retryAfter string
		body       string
		wantModels string
		wantWait   func(time.Duration) bool
		wantStatus int
		wantBody   string
	}{
		{"429 with Retry-After", 429, "1", `{"error":{"type":"rate_limit_error"}}`,
			"main,backup", func(d time.Duration) bool { return d == time.Second }, 200, `{"ok":true}`},
		{"429 without header", 429, "", `{"error":{"type":"rate_limit_error"}}`,
			"main,backup", withinBackoff, 200, `{"ok":true}`},
		{"429 Retry-After capped at 30s", 429, "60", `{"error":{"type":"rate_limit_error"}}`,
			"main,backup", func(d time.Duration) bool { return d == 30*time.Second }, 200, `{"ok":true}`},
		{"429 Retry-After zero waits nothing", 429, "0", `{"error":{"type":"rate_limit_error"}}`,
			"main,backup", func(d time.Duration) bool { return d == 0 }, 200, `{"ok":true}`},
		{"second 429 is returned", 429, "0", `{"error":{"type":"rate_limit_error"}}`,
			"main,backup", func(d time.Duration) bool { return d == 0 }, 429, "rate_limit_error"},
		{"quota 429 is not retried", 429, "1", `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota, please check your plan and billing details."}}`,
			"main", nil, 429, "insufficient_quota"},
		{"400 is not retried", 400, "", `{"error":{"message":"bad request"}}`,
			"main", nil, 400, "bad request"},
		{"401 is not retried", 401, "", `{"error":{"message":"bad key"}}`,
			"main", nil, 401, "bad key"},
		{"403 is not retried", 403, "", `{"error":{"message":"forbidden"}}`,
			"main", nil, 403, "forbidden"},
		{"503 is retried", 503, "", `{"error":{"message":"busy"}}`,
			"main,backup", withinBackoff, 200, `{"ok":true}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			waits := recordRetryWait(t)
			var mu sync.Mutex
			var models []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				m := modelInBody(body)
				mu.Lock()
				models = append(models, m)
				mu.Unlock()
				if m == "backup" && c.wantStatus == 200 {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"ok":true}`))
					return
				}
				if c.retryAfter != "" {
					w.Header().Set("Retry-After", c.retryAfter)
				}
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			tr := &retryModelTransport{base: http.DefaultTransport, mainModel: "main", retryModel: "backup", rand: func() float64 { return 0.5 }}
			client := &http.Client{Transport: tr}
			req, err := http.NewRequest("POST", srv.URL, strings.NewReader(`{"model":"main","messages":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			data, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != c.wantStatus || !strings.Contains(string(data), c.wantBody) {
				t.Fatalf("answer = %d %q, want %d containing %q", resp.StatusCode, data, c.wantStatus, c.wantBody)
			}
			if got := strings.Join(models, ","); got != c.wantModels {
				t.Fatalf("models = %s, want %s", got, c.wantModels)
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

// TestRetryModelTransportPinsModelAfterRateLimit checks a rate-limit retry
// does not move the next request off the main model: each new request starts
// on main again and only its own failure uses the backup.
func TestRetryModelTransportPinsModelAfterRateLimit(t *testing.T) {
	waits := recordRetryWait(t)
	var mu sync.Mutex
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m := modelInBody(body)
		mu.Lock()
		models = append(models, m)
		n := len(models)
		mu.Unlock()
		if n == 2 || n == 4 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"type":"rate_limit_error"}}`))
	}))
	defer srv.Close()
	tr := &retryModelTransport{base: http.DefaultTransport, mainModel: "main", retryModel: "backup"}
	client := &http.Client{Transport: tr}
	do := func() {
		t.Helper()
		req, _ := http.NewRequest("POST", srv.URL, strings.NewReader(`{"model":"main","messages":[]}`))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("status = %d, want 200 after the retry", resp.StatusCode)
		}
	}
	do()
	do()
	if got := strings.Join(models, ","); got != "main,backup,main,backup" {
		t.Fatalf("models = %s, want main,backup,main,backup", got)
	}
	if len(*waits) != 2 {
		t.Fatalf("waits = %v, want one per retried request", *waits)
	}
}

// TestRetryModelTransportStopsWhenCancelled checks a request cancelled while
// waiting is not resent: the wait's error is returned and only one request
// was made.
func TestRetryModelTransportStopsWhenCancelled(t *testing.T) {
	calls := 0
	stub := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"rate_limit_error"}}`)), Header: http.Header{}}, nil
	})
	tr := &retryModelTransport{base: stub, mainModel: "main", retryModel: "backup",
		sleep: func(context.Context, time.Duration) error { return context.Canceled }}
	req, _ := http.NewRequest("POST", "http://x/v1/chat/completions", strings.NewReader(`{"model":"main"}`))
	resp, err := tr.RoundTrip(req)
	if !errors.Is(err, context.Canceled) || resp != nil {
		t.Fatalf("RoundTrip = %v, %v; want the cancellation error", resp, err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (no resend after cancellation)", calls)
	}
}

// TestRetryAfterDelay checks Retry-After parsing: whole seconds, zero, a
// missing or unreadable header, and the 30s cap.
func TestRetryAfterDelay(t *testing.T) {
	cases := []struct {
		header string
		want   time.Duration
		ok     bool
	}{
		{"", 0, false},
		{"3", 3 * time.Second, true},
		{"0", 0, true},
		{"60", 30 * time.Second, true},
		{"soon", 0, false},
		{"-2", 0, false},
	}
	for _, c := range cases {
		h := http.Header{}
		if c.header != "" {
			h.Set("Retry-After", c.header)
		}
		got, ok := retryAfterDelay(h)
		if got != c.want || ok != c.ok {
			t.Errorf("retryAfterDelay(%q) = %s, %v; want %s, %v", c.header, got, ok, c.want, c.ok)
		}
	}
}

// TestRetryWaitJitter checks the fallback wait without a Retry-After scales
// from 800ms to 2s with the random draw, clamping draws outside [0, 1].
func TestRetryWaitJitter(t *testing.T) {
	cases := []struct {
		r    float64
		want time.Duration
	}{
		{0, 800 * time.Millisecond},
		{0.5, 1400 * time.Millisecond},
		{1, 2 * time.Second},
		{-1, 800 * time.Millisecond},
		{2, 2 * time.Second},
	}
	for _, c := range cases {
		if got := retryWait(nil, c.r); got != c.want {
			t.Errorf("retryWait(nil, %v) = %s, want %s", c.r, got, c.want)
		}
	}
}

// TestRetryModelEndToEnd runs the real agent with retry_model configured: the
// first model answer is a 503, the transport waits and resends the same
// request with the retry model, and the turn finishes on that answer.
func TestRetryModelEndToEnd(t *testing.T) {
	isolateProfile(t)
	waits := recordRetryWait(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{status: 503, errBody: `{"error":{"message":"overloaded"}}`},
		modelTurn{text: "answered by backup"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.RetryModel = "backup"
	})
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (main then retry_model)", got)
	}
	if got := fm.bodyAt(0)["model"]; got != "m" {
		t.Fatalf("first request model = %v, want m", got)
	}
	if got := fm.bodyAt(1)["model"]; got != "backup" {
		t.Fatalf("retry request model = %v, want backup", got)
	}
	if len(*waits) != 1 || !withinBackoff((*waits)[0]) {
		t.Fatalf("waits = %v, want one wait in 800ms..2s", *waits)
	}
	if got := lastReplyText(a); !strings.Contains(got, "answered by backup") {
		t.Fatalf("reply = %q, want the retry model's answer", got)
	}
	if a.cfg.RetryModel != "backup" {
		t.Fatalf("config retry_model = %q, want backup kept", a.cfg.RetryModel)
	}
}
