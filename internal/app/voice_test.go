package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/egoist/mygo/ui"
)

// fakeAudioBackend makes a synthetic microphone: a steady tone until closed.
type fakeAudioBackend struct{}

func (fakeAudioBackend) Devices() ([]audiocapture.Device, error) {
	return []audiocapture.Device{{ID: "fake", Name: "Fake Mic"}}, nil
}
func (fakeAudioBackend) Open(req audiocapture.StreamRequest) (audiocapture.Stream, error) {
	return &fakeAudioStream{f: req.Format}, nil
}

type fakeAudioStream struct {
	f      audiocapture.Format
	mu     sync.Mutex
	closed bool
}

func (s *fakeAudioStream) Format() audiocapture.Format { return s.f }
func (s *fakeAudioStream) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return nil
}
func (s *fakeAudioStream) Read(dst []float32) (int, error) {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return 0, io.EOF
	}
	for i := range dst {
		dst[i] = 0.1
	}
	return len(dst), nil
}

// TestVoiceInputRecordsAndFillsDraft checks the Voice action records from the
// microphone, stops on the second press, posts the WAV to the speech-to-text
// endpoint and puts the recognised text into the composer without sending it.
func TestVoiceInputRecordsAndFillsDraft(t *testing.T) {
	isolateProfile(t)
	var gotAuth, gotPath, gotModel, gotAudioType string
	var gotWAV []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Errorf("multipart: %v", err)
			http.Error(w, "bad form", 400)
			return
		}
		gotModel = r.FormValue("model")
		f, fh, err := r.FormFile("file")
		if err != nil {
			t.Errorf("file field: %v", err)
			http.Error(w, "no file", 400)
			return
		}
		defer f.Close()
		gotAudioType = fh.Header.Get("Content-Type")
		gotWAV, _ = io.ReadAll(f)
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "hello from voice"})
	}))
	defer srv.Close()

	cfg := config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark"}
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
	if !a.voiceOn.Peek() {
		t.Fatal("voiceOn is not set while recording")
	}
	time.Sleep(350 * time.Millisecond)
	a.startVoice()
	if a.voice != nil || a.voiceOn.Peek() {
		t.Fatal("recording did not stop on the second press")
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(a.draft.Peek(), "hello from voice") {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := a.draft.Peek(); got != "hello from voice" {
		t.Fatalf("draft = %q, want the recognised text", got)
	}
	if gotPath != "/v1/audio/transcriptions" {
		t.Errorf("endpoint path = %q", gotPath)
	}
	if gotAuth != "Bearer test" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotModel != "whisper-1" {
		t.Errorf("model = %q, want whisper-1", gotModel)
	}
	if gotAudioType != "audio/wav" {
		t.Errorf("file Content-Type = %q, want audio/wav", gotAudioType)
	}
	if len(gotWAV) < 44+minVoiceBytes || string(gotWAV[:4]) != "RIFF" || string(gotWAV[8:12]) != "WAVE" {
		t.Errorf("uploaded audio is not a WAV of the recording: %d bytes %q", len(gotWAV), gotWAV[:minInt(12, len(gotWAV))])
	}
	// The message was typed into the composer, not sent: no turns were created.
	if len(a.turns.Peek()) != 0 {
		t.Errorf("voice input sent the message: %d turns", len(a.turns.Peek()))
	}
}

// TestVoiceSTTSettings checks the configured STT endpoint and model are used.
func TestVoiceCustomSTTConfig(t *testing.T) {
	isolateProfile(t)
	var gotPath, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = r.ParseMultipartForm(8 << 20)
		gotModel = r.FormValue("model")
		_ = json.NewEncoder(w).Encode(map[string]string{"text": "custom"})
	}))
	defer srv.Close()
	cfg := defaultConfig()
	cfg.BaseURL = "http://127.0.0.1:1/v1"
	cfg.APIKey = "k"
	cfg.STT = sttConfig{BaseURL: srv.URL + "/stt", Model: "gpt-4o-mini-transcribe", ConfirmedURL: srv.URL + "/stt"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	text, err := a.transcribeVoice(make([]byte, 6400))
	if err != nil {
		t.Fatalf("transcribeVoice: %v", err)
	}
	if text != "custom" || gotPath != "/stt/audio/transcriptions" || gotModel != "gpt-4o-mini-transcribe" {
		t.Fatalf("text=%q path=%q model=%q", text, gotPath, gotModel)
	}
	// A failed endpoint is reported as an error, not a panic.
	cfg.STT.BaseURL = "http://127.0.0.1:1/off"
	cfg.STT.ConfirmedURL = cfg.STT.BaseURL
	a.cfg = cfg
	if _, err := a.transcribeVoice(make([]byte, 6400)); err == nil {
		t.Fatal("an unreachable endpoint returned no error")
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestVoiceButtonStartsAndStopsRecording checks the Voice button in the
// composer is wired to voice input: one click starts recording (and lights
// the button), the next stops it.
func TestVoiceButtonStartsAndStopsRecording(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark"})
	a.voiceBackend = fakeAudioBackend{}
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Voice"); err != nil {
		t.Fatalf("click Voice: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.voice == nil {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.voice == nil || !a.voiceOn.Peek() {
		t.Fatalf("the Voice button did not start recording: %q", tt.Texts())
	}
	time.Sleep(100 * time.Millisecond)
	if err := tt.Click("Voice"); err != nil {
		t.Fatalf("click Voice again: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.voice != nil {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.voice != nil || a.voiceOn.Peek() {
		t.Fatal("the second Voice click did not stop recording")
	}
}

// TestVoiceOpenErrorHintsMissingDevice checks the "no audio input device"
// error gets an actionable hint, while other errors are passed through.
func TestVoiceOpenErrorHintsMissingDevice(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	_ = a
	err := errors.New("audiocapture: no audio input device available (IMMDeviceEnumerator.GetDefaultAudioEndpoint)")
	hint := voiceOpenError(err)
	if strings.Contains(hint, "IMMDeviceEnumerator") || strings.Contains(hint, "audiocapture:") {
		t.Fatalf("the toast still leaks the technical error: %q", hint)
	}
	if !strings.Contains(hint, "麦克风") && !strings.Contains(hint, "microphone") {
		t.Fatalf("hint does not say no microphone was found: %q", hint)
	}
	if !strings.Contains(hint, "远程桌面") && !strings.Contains(hint, "Remote Desktop") {
		t.Fatalf("hint does not mention Remote Desktop: %q", hint)
	}
	denied := voiceOpenError(errors.New("audiocapture: access is denied"))
	if !strings.Contains(denied, "隐私") && !strings.Contains(denied, "Privacy") {
		t.Fatalf("permission error hint = %q", denied)
	}
	other := voiceOpenError(errors.New("device busy"))
	if !strings.Contains(other, "无法打开麦克风") && !strings.Contains(other, "Could not open the microphone") {
		t.Fatalf("other error changed: %q", other)
	}
}
