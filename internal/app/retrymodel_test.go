package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRetryModelTransportSwitchesOn5xx checks a main-model request that gets
// a 5xx is resent once with retry_model, the next request starts on the main
// model again (pinned except for the retry), and a request for another model
// (the summarizer, say) is left untouched.
func TestRetryModelTransportSwitchesOn5xx(t *testing.T) {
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
	tr := &retryModelTransport{base: http.DefaultTransport, mainModel: "main", retryModel: "backup"}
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
	models = nil
	do("main")
	if got := strings.Join(models, ","); got != "main,backup" {
		t.Fatalf("second request models = %s, want main,backup (the main model stays pinned)", got)
	}
	models = nil
	if code, _ := do("other"); code != 503 {
		t.Fatalf("other model = %d, want its own 503 untouched", code)
	}
	if got := strings.Join(models, ","); got != "other" {
		t.Fatalf("other model requests = %s, want other only", got)
	}
}

// TestRetryModelTransportRetriesTransportError checks a transport error is
// retried once with the retry model.
func TestRetryModelTransportRetriesTransportError(t *testing.T) {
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
}

// TestRetryModelEndToEnd runs the real agent with retry_model configured: the
// first model answer is a 503, the transport resends the same request with
// the retry model, and the turn finishes on that answer.
func TestRetryModelEndToEnd(t *testing.T) {
	isolateProfile(t)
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
	if got := lastReplyText(a); !strings.Contains(got, "answered by backup") {
		t.Fatalf("reply = %q, want the retry model's answer", got)
	}
	if a.cfg.RetryModel != "backup" {
		t.Fatalf("config retry_model = %q, want backup kept", a.cfg.RetryModel)
	}
}
