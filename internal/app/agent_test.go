package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestStreamFromServer runs the real agent against a server that streams three
// tokens, as a provider does.
func TestStreamFromServer(t *testing.T) {
	isolateProfile(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		for _, tok := range []string{"Hello", " ", "there"} {
			fmt.Fprintf(w, `data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", tok)
			if fl != nil {
				fl.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		if fl != nil {
			fl.Flush()
		}
	}))
	defer srv.Close()

	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 960, 760)
	defer tt.Close()

	tt.Type("hello?")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		turns := a.turns.Peek()
		if len(turns) == 2 && turns[1].done.Peek() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	turns := a.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("%d turns", len(turns))
	}
	reply := turns[1]
	if e := reply.err.Peek(); e != "" {
		t.Fatalf("the run failed: %s", e)
	}
	if got := strings.TrimSpace(reply.text.Peek()); got != "Hello there" {
		t.Fatalf("reply %q, want %q", got, "Hello there")
	}
}

// chatTestServer returns a local server that streams a short answer one token
// at a time, with a pause between tokens so a run stays in flight long enough
// to be stopped. Tests use it instead of the removed demo mode to exercise
// the send / stop / new-chat flow against a real streaming reply.
func chatTestServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		for _, tok := range []string{"A ", "slow ", "answer."} {
			fmt.Fprintf(w, `data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", tok)
			if fl != nil {
				fl.Flush()
			}
			time.Sleep(120 * time.Millisecond)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		if fl != nil {
			fl.Flush()
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1"
}
