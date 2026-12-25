package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestVoiceLiveTranscriptionReplacesLiveTextOnFinal checks a recording in
// progress is transcribed while it runs, the composer shows those words,
// and the final transcription replaces them instead of adding a second copy.
func TestVoiceLiveTranscriptionReplacesLiveTextOnFinal(t *testing.T) {
	isolateProfile(t)
	oldEvery := voiceLiveEvery
	voiceLiveEvery = 60 * time.Millisecond
	t.Cleanup(func() { voiceLiveEvery = oldEvery })

	var count atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			http.Error(w, "bad form", 400)
			return
		}
		n := count.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]string{"text": fmt.Sprintf("words %d", n)})
	}))
	defer srv.Close()

	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark"})
	a.voiceBackend = fakeAudioBackend{}
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	a.draft.Set("my note")

	a.startVoice()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.voice == nil {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.voice == nil {
		t.Fatal("recording did not start")
	}
	// Wait for a live transcription to reach the composer while recording.
	deadline = time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(a.draft.Peek(), "words ") {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	live := a.draft.Peek()
	if !strings.HasPrefix(live, "my note words ") {
		t.Fatalf("draft during recording = %q, want the live words after the typed text", live)
	}
	liveCount := count.Load()
	if liveCount == 0 {
		t.Fatal("no live transcription request was made while recording")
	}

	a.startVoice()
	if a.voice != nil {
		t.Fatal("recording did not stop on the second press")
	}
	// The final transcription lands after the live loop stopped: wait until
	// the draft equals the newest answer, with the typed text kept once.
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		n := count.Load()
		want := "my note words " + strconv.FormatInt(n, 10)
		if n > liveCount && a.draft.Peek() == want {
			if strings.Count(a.draft.Peek(), "words") != 1 {
				t.Fatalf("draft = %q, want one transcription, not the live text plus the final one", a.draft.Peek())
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("draft = %q after stop, requests %d (live %d), want the final transcription in place of the live one",
		a.draft.Peek(), count.Load(), liveCount)
}

// TestVoiceLiveWaitsForEndpointConfirmation checks no live request leaves the
// machine while a custom speech-to-text endpoint is still unconfirmed: the
// recording waits for the confirmation dialog as before.
func TestVoiceLiveWaitsForEndpointConfirmation(t *testing.T) {
	isolateProfile(t)
	oldEvery := voiceLiveEvery
	voiceLiveEvery = 60 * time.Millisecond
	t.Cleanup(func() { voiceLiveEvery = oldEvery })

	var count atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "must not be sent"})
	}))
	defer srv.Close()

	cfg := defaultConfig()
	cfg.BaseURL = "http://127.0.0.1:1/v1"
	cfg.APIKey = "k"
	cfg.STT = sttConfig{BaseURL: srv.URL + "/stt"}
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
	if a.voice == nil {
		t.Fatal("recording did not start")
	}
	time.Sleep(400 * time.Millisecond)
	tt.Frame()
	if n := count.Load(); n != 0 {
		t.Fatalf("live voice sent %d request(s) to an unconfirmed endpoint", n)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("draft = %q, want no live text from an unconfirmed endpoint", got)
	}

	a.startVoice()
	deadline = time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && !a.voiceAsk.open.Peek() {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.voiceAsk.open.Peek() {
		t.Fatalf("the confirmation dialog did not open: %q", tt.Texts())
	}
	if n := count.Load(); n != 0 {
		t.Fatalf("%d request(s) were sent before the endpoint was confirmed", n)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("draft = %q, want nothing before confirmation", got)
	}
}
