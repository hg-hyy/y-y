// Voice input: the Voice button and the voice shortcut record from the
// default microphone, encode 16 kHz mono WAV and ask an OpenAI-compatible
// speech-to-text endpoint for the text, which is put into the composer (not
// sent). The endpoint defaults to the model endpoint and "whisper-1", and can
// be changed in the settings (stt.baseURL / stt.model). Without a configured
// microphone or endpoint the failure is reported as a toast.
package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

const (
	voiceSampleRate = 16000
	// minVoiceBytes is about 0.2 s of 16 kHz mono 16-bit audio: shorter
	// recordings are treated as an accidental tap.
	minVoiceBytes = 6400
	// maxVoiceBytes caps one recording at about 5 minutes.
	maxVoiceBytes = 16000 * 2 * 300
)

// voiceSession is one recording in progress.
type voiceSession struct {
	rec      *audiocapture.Recorder
	cancel   context.CancelFunc
	readDone chan struct{}

	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *voiceSession) writer() io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.buf.Len()+len(p) > maxVoiceBytes {
			p = p[:maxVoiceBytes-s.buf.Len()]
			if len(p) == 0 {
				return 0, io.ErrShortWrite
			}
		}
		return s.buf.Write(p)
	})
}

func (s *voiceSession) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.buf.Bytes()...)
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// startVoice is the Voice button and the voice shortcut: the first press
// starts recording, the second stops, transcribes and puts the text into the
// composer. It runs on the main thread.
func (a *app) startVoice() {
	if a.voice != nil {
		a.stopVoiceRecording()
		return
	}
	a.beginVoiceRecording()
}

// beginVoiceRecording opens the microphone and starts reading audio.
func (a *app) beginVoiceRecording() {
	s := &voiceSession{readDone: make(chan struct{})}
	go func() {
		opts := audiocapture.Options{Format: audiocapture.PresetSpeech}
		if a.voiceBackend != nil {
			opts.Backend = a.voiceBackend
		}
		rec, err := audiocapture.Open(opts)
		if err != nil {
			msg := voiceOpenError(err)
			a.post(func() { a.toast(tr("Could not start the microphone: ", "无法打开麦克风：") + msg) })
			return
		}
		if err := rec.Start(); err != nil {
			_ = rec.Close()
			msg := voiceOpenError(err)
			a.post(func() { a.toast(tr("Could not start the microphone: ", "无法打开麦克风：") + msg) })
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.rec = rec
		s.cancel = cancel
		go func() {
			defer close(s.readDone)
			_, _ = io.Copy(s.writer(), rec.PCM16Reader(ctx))
		}()
		a.post(func() {
			if a.voice != nil {
				// Another press started a second recording meanwhile.
				cancel()
				_ = rec.Stop()
				_ = rec.Close()
				return
			}
			a.voice = s
			if a.voiceOn != nil {
				a.voiceOn.Set(true)
			}
			a.toast(tr("Recording… press the voice key again to stop", "正在录音… 再按一次语音键停止"))
		})
	}()
}

// stopVoiceRecording stops the recorder and transcribes in the background.
func (a *app) stopVoiceRecording() {
	s := a.voice
	a.voice = nil
	if a.voiceOn != nil {
		a.voiceOn.Set(false)
	}
	go func() {
		if s.rec != nil {
			_ = s.rec.Stop()
		}
		if s.cancel != nil {
			s.cancel()
		}
		if s.rec != nil {
			_ = s.rec.Close()
		}
		select {
		case <-s.readDone:
		case <-time.After(2 * time.Second):
		}
		pcm := s.bytes()
		if len(pcm) < minVoiceBytes {
			a.post(func() {
				a.toast(tr("Too little audio was recorded; try again and speak a little longer.", "录音太短，请再试一次并多说一点。"))
			})
			return
		}
		text, err := a.transcribeVoice(pcm)
		if err != nil {
			a.post(func() { a.toast(tr("Voice input failed: ", "语音输入失败：") + err.Error()) })
			return
		}
		text = strings.TrimSpace(text)
		if text == "" {
			a.post(func() { a.toast(tr("No speech was recognised.", "没有识别到语音内容。")) })
			return
		}
		a.post(func() {
			old := strings.TrimSpace(a.draft.Peek())
			if old == "" {
				a.draft.Set(text)
			} else {
				a.draft.Set(old + " " + text)
			}
			a.toast(tr("Voice input added to the message", "语音已填入输入框"))
		})
	}()
}

// transcribeVoice encodes pcm as 16 kHz mono WAV and asks the speech-to-text
// endpoint for its text.
func (a *app) transcribeVoice(pcm []byte) (string, error) {
	cfg := a.cfg
	base := strings.TrimSpace(cfg.STT.BaseURL)
	if base == "" {
		base = strings.TrimSpace(cfg.BaseURL)
	}
	if base == "" {
		return "", errors.New("no speech-to-text endpoint is configured")
	}
	model := strings.TrimSpace(cfg.STT.Model)
	if model == "" {
		model = "whisper-1"
	}
	wav := encodeWAV(pcm, voiceSampleRate, 1)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("model", model)
	_ = mw.WriteField("response_format", "json")
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="audio.wav"`)
	h.Set("Content-Type", "audio/wav")
	part, err := mw.CreatePart(h)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(wav); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	url := strings.TrimRight(base, "/") + "/audio/transcriptions"
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if strings.TrimSpace(cfg.APIKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.APIKey))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		if msg == "" {
			msg = resp.Status
		}
		return "", fmt.Errorf("the transcription endpoint answered %s: %s", resp.Status, msg)
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("the transcription endpoint answered something that is not JSON: %v", err)
	}
	return out.Text, nil
}

// encodeWAV wraps PCM16 little-endian samples in a RIFF/WAVE header.
func encodeWAV(pcm []byte, sampleRate, channels int) []byte {
	byteRate := sampleRate * channels * 2
	blockAlign := channels * 2
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVE")
	b.WriteString("fmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(byteRate))
	_ = binary.Write(&b, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16)) // bits per sample
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

// voiceOpenError adds an actionable hint to the audio backend's "no input
// device" error: Windows reports no default capture endpoint when no
// microphone is plugged in, or in a Remote Desktop session whose audio
// settings do not record from the client.
func voiceOpenError(err error) string {
	text := err.Error()
	if strings.Contains(strings.ToLower(text), "no audio input device") {
		return text + tr(" (No recording device is available in this Windows session: plug in a microphone, or enable \"Record from this computer\" in the Remote Desktop client's Local Resources > Remote audio settings.)",
			"（当前 Windows 会话里没有可用的录音设备：请插入麦克风；如果通过远程桌面连接，请在远程桌面客户端的“本地资源 › 远程音频 › 设置”里勾选“录制来自此计算机的声音”。）")
	}
	return text
}
