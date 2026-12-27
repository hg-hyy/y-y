package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	ev "yy/internal/eval"
)

// TestModelTraceTransportOffIsPassThrough checks a request whose context
// carries no trace folder reaches the server unchanged and writes nothing.
func TestModelTraceTransportOffIsPassThrough(t *testing.T) {
	dir := t.TempDir()
	const want = `{"model":"m","messages":[{"role":"user","content":"hi"}]}`
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	client := &http.Client{Transport: &modelTraceTransport{base: http.DefaultTransport}}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(want))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if gotBody != want {
		t.Errorf("server got body %q, want %q", gotBody, want)
	}
	if string(body) != `{"ok":true}` {
		t.Errorf("client got body %q, want the server's reply", body)
	}
	if _, err := os.Stat(ev.TracePath(dir)); !os.IsNotExist(err) {
		t.Errorf("trace file exists with the switch off: %v", err)
	}
}

// TestModelTraceTransportRecordsExchange checks a request whose context
// carries the chat's folder writes the request and the whole streamed
// response into model-traces.jsonl.
func TestModelTraceTransportRecordsExchange(t *testing.T) {
	dir := t.TempDir()
	const wantReq = `{"model":"m","stream":true}`
	const wantResp = "data: {\"delta\":\"hi\"}\n\ndata: [DONE]\n\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, wantResp)
	}))
	defer srv.Close()
	client := &http.Client{Transport: &modelTraceTransport{base: http.DefaultTransport}}
	ctx := withModelTrace(context.Background(), dir)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(wantReq))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != wantResp {
		t.Fatalf("client got %q, want the full stream", body)
	}
	recs, err := ev.ReadTrace(ev.TracePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("trace records = %d, want 1", len(recs))
	}
	rec := recs[0]
	if rec.Request != wantReq {
		t.Errorf("recorded request = %q, want %q", rec.Request, wantReq)
	}
	if rec.Response != wantResp {
		t.Errorf("recorded response = %q, want %q", rec.Response, wantResp)
	}
	if rec.Status != 200 || !strings.Contains(rec.ContentType, "text/event-stream") || rec.Method != http.MethodPost || rec.Path != "/v1/chat/completions" {
		t.Errorf("recorded metadata = status %d, type %q, %s %s", rec.Status, rec.ContentType, rec.Method, rec.Path)
	}
}

// TestModelTraceRecordedWhenOn checks that with "Record model requests" on
// the chat's session folder gets model-traces.jsonl holding the exchange of
// the turn: the request with the prompt and the response with the reply.
func TestModelTraceRecordedWhenOn(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "first reply"})
	on := true
	cfg := plainChatConfig(baseURL)
	cfg.RecordModelTraces = &on
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "remember this prompt")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	recs, err := ev.ReadTrace(ev.TracePath(c.store.Dir()))
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) == 0 {
		t.Fatal("no model trace written with the switch on")
	}
	if !strings.Contains(recs[0].Request, "remember this prompt") {
		t.Errorf("recorded request lacks the prompt: %.200q", recs[0].Request)
	}
	if !strings.Contains(recs[len(recs)-1].Response, "first reply") {
		t.Errorf("recorded response lacks the reply: %.200q", recs[len(recs)-1].Response)
	}
	if recs[0].Status != 200 {
		t.Errorf("recorded status = %d, want 200", recs[0].Status)
	}
	if recs[0].Turn != 1 {
		t.Errorf("recorded turn = %d, want 1", recs[0].Turn)
	}
}

// TestModelTraceOffWritesNothing checks that with the switch off (the
// default) a turn leaves no model-traces.jsonl in the chat's session folder.
func TestModelTraceOffWritesNothing(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "quiet reply"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "no trace please")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if _, err := os.Stat(ev.TracePath(c.store.Dir())); !os.IsNotExist(err) {
		t.Errorf("trace file exists with the switch off: %v", err)
	}
}

// TestRecordModelTracesSettingSaves checks the "Record model requests"
// switch of the General page is found by search, writes record_model_traces
// to config.json on Save, and reopening the settings shows the saved state.
func TestRecordModelTracesSettingSaves(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Record model requests") {
		t.Fatalf("the general page lacks the trace switch: %q", tt.Texts())
	}
	if spots := settingsSearch("model requests"); len(spots) != 1 || spots[0].title[0] != "Record model requests" {
		t.Fatalf("settings search for the trace switch = %v", spots)
	}
	if loadConfig().recordModelTraces() {
		t.Fatal("record_model_traces is on by default, want off")
	}
	clickInSettings(t, tt, "Record model requests")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.RecordModelTraces == nil || !*a.cfg.RecordModelTraces {
		t.Fatalf("saved record model traces = %v, want on", a.cfg.RecordModelTraces)
	}
	if !loadConfig().recordModelTraces() {
		t.Fatal("config.json record_model_traces = off, want on")
	}
	// Reopening the settings shows the saved state, and turning it off
	// writes the off state back.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Record model requests")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.RecordModelTraces == nil || *a.cfg.RecordModelTraces {
		t.Fatalf("saved record model traces = %v, want off", a.cfg.RecordModelTraces)
	}
	if loadConfig().recordModelTraces() {
		t.Fatal("config.json record_model_traces = on after turning it off")
	}
}
