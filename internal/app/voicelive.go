// Live voice transcription: while a recording is in progress the words
// appear in the composer every voiceLiveEvery, and the final transcription
// replaces them. Nothing is sent while a custom endpoint still waits for
// its confirmation, and writing stops once the person edits the draft.
package app

import (
	"strings"
	"time"

	"yy/internal/applog"
)

// voiceLiveEvery is how often a recording in progress is sent for a live
// transcription that updates the composer while the person is still
// speaking. It is a variable so tests can shorten the wait.
var voiceLiveEvery = 1200 * time.Millisecond

// voiceLiveWindow is how much of the recording a live transcription sends:
// the last 30 seconds, so a long recording does not grow every request.
const voiceLiveWindow = voiceSampleRate * 2 * 30

// stopLive ends the live transcription loop; calling it more than once is
// safe.
func (s *voiceSession) stopLive() {
	s.liveOnce.Do(func() {
		if s.liveStop != nil {
			close(s.liveStop)
		}
	})
}

// waitLive waits for the live loop to finish after stopLive.
func (s *voiceSession) waitLive() {
	s.stopLive()
	if s.liveDone != nil {
		<-s.liveDone
	}
}

// liveVoice transcribes a recording in progress every voiceLiveEvery so the
// composer shows the words while the person is still speaking. It is silent
// about failures (the final transcription reports them) and sends nothing
// while a custom endpoint still waits for its confirmation.
func (a *app) liveVoice(s *voiceSession) {
	defer close(s.liveDone)
	every := s.liveEvery
	if every <= 0 {
		every = 1200 * time.Millisecond
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	lastLen := 0
	for {
		select {
		case <-s.liveStop:
			return
		case <-tick.C:
		}
		pcm := s.bytes()
		if len(pcm) < minVoiceBytes || len(pcm) <= lastLen {
			continue
		}
		if _, need := voicePendingConfirm(a.cfgCopy()); need {
			continue
		}
		if len(pcm) > voiceLiveWindow {
			pcm = pcm[len(pcm)-voiceLiveWindow:]
		}
		text, err := a.transcribeVoice(pcm)
		if err != nil {
			applog.Printf("live voice transcription skipped: %v", err)
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		lastLen = len(s.bytes())
		a.post(func() { a.showLiveVoice(s, text) })
	}
}

// joinDraft puts a transcription after the text already in the composer.
func joinDraft(base, text string) string {
	base = strings.TrimSpace(base)
	text = strings.TrimSpace(text)
	if base == "" {
		return text
	}
	if text == "" {
		return base
	}
	return base + " " + text
}

// showLiveVoice writes a live transcription into the composer, replacing the
// live text it wrote before. It stops writing once the person edits the
// draft or the final transcription has landed.
func (a *app) showLiveVoice(s *voiceSession, text string) {
	if s.finalized {
		return
	}
	cur := a.draft.Peek()
	if !s.wrote {
		if strings.TrimSpace(cur) != strings.TrimSpace(s.base) {
			return
		}
	} else if cur != joinDraft(s.base, s.shown) {
		return
	}
	s.shown = text
	s.wrote = true
	a.draft.Set(joinDraft(s.base, text))
}
