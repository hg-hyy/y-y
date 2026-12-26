package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestVoiceSessionCapturesLiveIntervalAtStart(t *testing.T) {
	isolateProfile(t)
	old := voiceLiveEvery
	t.Cleanup(func() { voiceLiveEvery = old })
	voiceLiveEvery = 75 * time.Millisecond
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.voiceBackend = fakeAudioBackend{}
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	a.startVoice()
	// Simulate test cleanup restoring the package global right after start.
	voiceLiveEvery = 2 * time.Second
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && a.voice == nil {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if a.voice == nil {
		t.Fatal("recording session did not attach within 3s")
	}
	if got := a.voice.liveEvery; got != 75*time.Millisecond {
		t.Fatalf("session liveEvery = %v, want captured 75ms despite global restore", got)
	}
	a.stopVoiceRecording()
	for range 20 {
		tt.Frame()
	}
}
