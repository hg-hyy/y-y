package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
)

// TestVoiceCustomEndpointNeedsConfirmation checks a custom speech-to-text
// endpoint is not sent any recording until the person confirms it in the
// dialog, that the model key is never sent to it, that the confirmation is
// saved and audited, and that later recordings go straight through.
func TestVoiceCustomEndpointNeedsConfirmation(t *testing.T) {
	isolateProfile(t)
	var mu sync.Mutex
	var requests int
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		gotAuth = r.Header.Get("Authorization")
		mu.Unlock()
		_ = r.ParseMultipartForm(8 << 20)
		_, _ = io.Copy(io.Discard, r.Body)
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "confirmed voice"})
	}))
	defer srv.Close()
	endpoint := srv.URL + "/stt"
	cfg := config{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "model-key",
		Model:   "m",
		Theme:   "dark",
		STT:     sttConfig{BaseURL: endpoint},
	}
	a := newTestApp(t, cfg)
	a.voiceBackend = fakeAudioBackend{}
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	tt.Frame()

	recordAndStop := func() {
		a.startVoice()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && a.voice == nil {
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
		if a.voice == nil {
			t.Fatal("recording did not start")
		}
		time.Sleep(350 * time.Millisecond)
		a.startVoice()
	}

	recordAndStop()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !a.voiceAsk.open.Peek() {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.voiceAsk.open.Peek() {
		t.Fatal("an unconfirmed custom endpoint did not ask for confirmation")
	}
	mu.Lock()
	if requests != 0 {
		t.Fatalf("audio was sent before the endpoint was confirmed: %d requests", requests)
	}
	mu.Unlock()
	if strings.Contains(a.draft.Peek(), "confirmed voice") {
		t.Fatal("the draft was filled before the endpoint was confirmed")
	}
	if err := tt.Click("Confirm and send"); err != nil {
		t.Fatalf("click Confirm and send: %v", err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(a.draft.Peek(), "confirmed voice") {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(a.draft.Peek(), "confirmed voice") {
		t.Fatalf("draft = %q, want the recognised text after confirming", a.draft.Peek())
	}
	mu.Lock()
	if requests != 1 {
		t.Fatalf("requests after confirming = %d, want 1", requests)
	}
	if gotAuth != "" {
		t.Fatalf("the model key was sent to the custom endpoint: %q", gotAuth)
	}
	mu.Unlock()
	if a.voiceAsk.open.Peek() {
		t.Fatal("the confirmation dialog stayed open after confirming")
	}
	if got := loadConfig().STT.ConfirmedURL; got != endpoint {
		t.Fatalf("saved confirmed endpoint = %q, want %q", got, endpoint)
	}
	seen := map[string]string{}
	for _, e := range audit.Recent(50) {
		if e.Type == audit.TypeVoice {
			seen[e.Action] = e.Detail
		}
	}
	if seen["confirmed"] != endpoint {
		t.Errorf("audit confirmed = %q, want %q", seen["confirmed"], endpoint)
	}
	if !strings.Contains(seen["send"], endpoint) {
		t.Errorf("audit send = %q, want the endpoint", seen["send"])
	}

	// A second recording goes straight to the confirmed endpoint.
	recordAndStop()
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(a.draft.Peek(), "confirmed voice confirmed voice") {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := a.draft.Peek(); got != "confirmed voice confirmed voice" {
		t.Fatalf("draft after the second recording = %q", got)
	}
	if a.voiceAsk.open.Peek() {
		t.Fatal("a confirmed endpoint asked for confirmation again")
	}
	mu.Lock()
	if requests != 2 {
		t.Fatalf("requests after the second recording = %d, want 2", requests)
	}
	mu.Unlock()
}

// TestVoiceEndpointCancelSendsNothing checks cancelling the confirmation
// dialog discards the recording without sending it.
func TestVoiceEndpointCancelSendsNothing(t *testing.T) {
	isolateProfile(t)
	var mu sync.Mutex
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "should not happen"})
	}))
	defer srv.Close()
	cfg := config{
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "model-key",
		Model:   "m",
		Theme:   "dark",
		STT:     sttConfig{BaseURL: srv.URL + "/stt"},
	}
	a := newTestApp(t, cfg)
	a.voiceBackend = fakeAudioBackend{}
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	a.startVoice()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.voice == nil {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(350 * time.Millisecond)
	a.startVoice()
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !a.voiceAsk.open.Peek() {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.voiceAsk.open.Peek() {
		t.Fatal("an unconfirmed custom endpoint did not ask for confirmation")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	time.Sleep(100 * time.Millisecond)
	tt.Frame()
	if a.voiceAsk.open.Peek() {
		t.Fatal("the dialog stayed open after Cancel")
	}
	mu.Lock()
	defer mu.Unlock()
	if requests != 0 {
		t.Fatalf("cancelling still sent the recording: %d requests", requests)
	}
	if strings.Contains(a.draft.Peek(), "should not happen") {
		t.Fatal("cancelling still filled the draft")
	}
}

// TestVoiceEndpointMustUseHTTPS checks a remote speech-to-text endpoint is
// refused unless it uses https, while a loopback address may use http.
func TestVoiceEndpointMustUseHTTPS(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{
		BaseURL: "http://example.com/v1",
		APIKey:  "model-key",
		Model:   "m",
		Theme:   "dark",
	})
	if _, err := a.transcribeVoice(make([]byte, 6400)); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http remote endpoint err = %v, want an https refusal", err)
	}
	a.cfg.STT.BaseURL = "ftp://example.com/v1"
	if _, err := a.transcribeVoice(make([]byte, 6400)); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("non-http scheme err = %v, want an https refusal", err)
	}
	a.cfg.STT.BaseURL = "not a url"
	if _, err := a.transcribeVoice(make([]byte, 6400)); err == nil {
		t.Fatal("an invalid endpoint URL returned no error")
	}
	// Loopback over http stays allowed for a local model server.
	if base, _, err := voiceTarget(config{BaseURL: "http://localhost:8080/v1"}); err != nil || base != "http://localhost:8080/v1" {
		t.Fatalf("loopback http endpoint = %q, %v; want it allowed", base, err)
	}
	if base, _, err := voiceTarget(config{BaseURL: "http://127.0.0.1:11434/v1"}); err != nil || base != "http://127.0.0.1:11434/v1" {
		t.Fatalf("loopback IP endpoint = %q, %v; want it allowed", base, err)
	}
}

// TestVoiceCustomEndpointUsesOwnKey checks a custom endpoint sends its own
// key from auth.json rather than the model key, and that the key is saved
// sealed in auth.json, not config.json.
func TestVoiceCustomEndpointUsesOwnKey(t *testing.T) {
	isolateProfile(t)
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = r.ParseMultipartForm(8 << 20)
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "ok"})
	}))
	defer srv.Close()
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", APIKey: "model-key", Model: "m", Theme: "dark"})
	a.cfg.APIKey = "model-key"
	a.fSTTKey.Set("sk-stt-only")
	a.fSTTBase.Set(srv.URL + "/stt")
	a.saveSettings()
	if gotAuth != "" {
		t.Fatalf("settings save should not send audio: %q", gotAuth)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(auth)
	if err != nil || strings.Contains(string(data), "sk-stt-only") {
		t.Fatalf("auth.json = %q, %v; want the speech key sealed", data, err)
	}
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil || strings.Contains(string(raw), "sk-stt-only") {
		t.Fatalf("config.json = %q, %v; want no speech key", raw, err)
	}
	cfg := loadConfig()
	if cfg.STT.APIKey != "sk-stt-only" {
		t.Fatalf("loadConfig STT key = %q, want the auth.json key", cfg.STT.APIKey)
	}
	cfg.STT.ConfirmedURL = srv.URL + "/stt"
	a.cfg = cfg
	if _, err := a.transcribeVoice(make([]byte, 6400)); err != nil {
		t.Fatalf("transcribeVoice: %v", err)
	}
	if gotAuth != "Bearer sk-stt-only" {
		t.Fatalf("Authorization = %q, want the speech-to-text key", gotAuth)
	}
}
