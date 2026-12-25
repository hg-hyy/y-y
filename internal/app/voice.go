// Voice input: the Voice button and the voice shortcut record from the
// default microphone, encode 16 kHz mono WAV and ask an OpenAI-compatible
// speech-to-text endpoint for the text, which is put into the composer (not
// sent). The endpoint defaults to the model endpoint and "whisper-1", and can
// be changed in the settings (stt.baseURL / stt.model); a custom endpoint
// must use https (localhost may use http), uses only its own key from
// auth.json (never the model key), must be confirmed before recordings are
// sent to it, and every send is written to the audit trail. Without a
// configured microphone or endpoint the failure is reported as a toast.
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
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/audit"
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
	// liveStop ends the live transcription loop and liveDone reports that
	// it has finished, so the final transcription always comes after it.
	liveStop  chan struct{}
	liveDone  chan struct{}
	liveOnce  sync.Once
	liveEvery time.Duration

	mu  sync.Mutex
	buf bytes.Buffer

	// The draft bookkeeping is touched on the main thread only: base is the
	// composer when the recording started, shown the live text written into
	// it last, and finalized is set once the final transcription landed.
	base      string
	shown     string
	wrote     bool
	finalized bool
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
	// Capture the live interval once on the main thread: background goroutines
	// never read the package variable (which tests may restore on cleanup).
	s := &voiceSession{readDone: make(chan struct{}), base: a.draft.Peek(), liveEvery: voiceLiveEvery}
	if s.liveEvery <= 0 {
		s.liveEvery = 1200 * time.Millisecond
	}
	go func() {
		opts := audiocapture.Options{Format: audiocapture.PresetSpeech}
		if a.voiceBackend != nil {
			opts.Backend = a.voiceBackend
		}
		rec, err := audiocapture.Open(opts)
		if err != nil {
			msg := voiceOpenError(err)
			a.post(func() { a.toast(msg) })
			return
		}
		if err := rec.Start(); err != nil {
			_ = rec.Close()
			msg := voiceOpenError(err)
			a.post(func() { a.toast(msg) })
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.rec = rec
		s.cancel = cancel
		go func() {
			defer close(s.readDone)
			_, _ = io.Copy(s.writer(), rec.PCM16Reader(ctx))
		}()
		s.liveStop = make(chan struct{})
		s.liveDone = make(chan struct{})
		go a.liveVoice(s)
		a.post(func() {
			if a.voice != nil {
				// Another press started a second recording meanwhile.
				s.stopLive()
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
		// The live loop stops before the final transcription starts, so no
		// live answer can land after the final text.
		s.waitLive()
		pcm := s.bytes()
		if len(pcm) < minVoiceBytes {
			a.post(func() {
				a.toast(tr("Too little audio was recorded; try again and speak a little longer.", "录音太短，请再试一次并多说一点。"))
			})
			return
		}
		// A custom endpoint that was never confirmed (or whose address
		// changed) gets the dialog first; no audio leaves the machine until
		// the person confirms it.
		if base, need := voicePendingConfirm(a.cfg); need {
			a.post(func() { a.askVoiceEndpoint(base, s, pcm) })
			return
		}
		a.finishVoice(s, pcm)
	}()
}

// finishVoice transcribes a finished recording and puts the text into the
// composer, replacing the live text of the same recording. It runs on a
// background goroutine.
func (a *app) finishVoice(s *voiceSession, pcm []byte) {
	text, err := a.transcribeVoice(pcm)
	if err != nil {
		a.post(func() {
			if s != nil {
				s.finalized = true
			}
			a.toast(tr("Voice input failed: ", "语音输入失败：") + err.Error())
		})
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		a.post(func() {
			if s != nil {
				s.finalized = true
				if s.wrote && a.draft.Peek() == joinDraft(s.base, s.shown) {
					a.draft.Set(joinDraft(s.base, ""))
				}
			}
			a.toast(tr("No speech was recognised.", "没有识别到语音内容。"))
		})
		return
	}
	a.post(func() {
		if s != nil {
			s.finalized = true
			if s.wrote && a.draft.Peek() == joinDraft(s.base, s.shown) {
				a.draft.Set(joinDraft(s.base, text))
				a.toast(tr("Voice input added to the message", "语音已填入输入框"))
				return
			}
		}
		old := strings.TrimSpace(a.draft.Peek())
		if old == "" {
			a.draft.Set(text)
		} else {
			a.draft.Set(old + " " + text)
		}
		a.toast(tr("Voice input added to the message", "语音已填入输入框"))
	})
}

// askVoiceEndpoint shows the confirmation dialog for a custom endpoint with
// the recording that waits for it. It runs on the main thread.
func (a *app) askVoiceEndpoint(base string, s *voiceSession, pcm []byte) {
	a.voiceAsk.url.Set(base)
	a.voiceAsk.pcm = pcm
	a.voiceAsk.session = s
	a.voiceAsk.open.Set(true)
}

// voiceAsk is the pending confirmation of a custom speech-to-text endpoint
// and the recording that waits for it.
type voiceAsk struct {
	open    *ui.Signal[bool]
	url     *ui.Signal[string]
	pcm     []byte
	session *voiceSession
}

// confirmVoiceEndpoint remembers the confirmed endpoint, saves the settings,
// audits the decision and sends the waiting recording. It runs on the main
// thread.
func (a *app) confirmVoiceEndpoint() {
	base := strings.TrimSpace(a.voiceAsk.url.Get())
	pcm := a.voiceAsk.pcm
	s := a.voiceAsk.session
	a.voiceAsk.pcm = nil
	a.voiceAsk.session = nil
	a.voiceAsk.open.Set(false)
	if base == "" || len(pcm) == 0 {
		return
	}
	a.cfgMu.Lock()
	a.cfg.STT.ConfirmedURL = base
	a.cfgMu.Unlock()
	a.auditCurrent(audit.TypeVoice, "stt", "confirmed", base)
	if err := a.cfg.save(); err != nil {
		applog.Printf("settings not saved: %v", err)
	}
	go a.finishVoice(s, pcm)
}

// voiceEndpointDialog asks before recordings are sent to a custom
// speech-to-text endpoint, the first time or after its address changes.
func (a *app) voiceEndpointDialog() {
	ui.Dialog(a.voiceAsk.open, func(panel ui.Element) {
		panel.Style(s.Width(430), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Send voice recordings to this endpoint?", "将语音录音发送到此端点？")).
			Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string { return a.voiceAsk.url.Get() }).
			Style(s.FontSize(12.5), s.Font("monospace"), s.TextColor(fgAccent))
		ui.Text(tr("Voice recordings are sent to this address to be transcribed. Only confirm an endpoint you trust; the choice is saved in the settings.",
			"语音录音会发送到该地址进行转写。请只确认你信任的端点；该选择会保存到设置中。")).
			Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(4))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() {
				a.voiceAsk.pcm = nil
				a.voiceAsk.session = nil
				a.voiceAsk.open.Set(false)
			})
			ui.PrimaryButton(tr("Confirm and send", "确认并发送")).OnClick(func() { a.confirmVoiceEndpoint() })
		})
	})
}

// voicePendingConfirm reports whether a custom speech-to-text endpoint still
// needs the person's confirmation before recordings are sent to it.
func voicePendingConfirm(cfg config) (string, bool) {
	if strings.TrimSpace(cfg.STT.BaseURL) == "" {
		return "", false
	}
	base, _, err := voiceTarget(cfg)
	if err != nil {
		// An invalid or non-https address is refused by transcribeVoice.
		return "", false
	}
	if strings.TrimSpace(cfg.STT.ConfirmedURL) == base {
		return "", false
	}
	return base, true
}

// voiceTarget resolves the speech-to-text endpoint and the key sent with
// it. A custom endpoint uses only its own key from auth.json, never the
// model key; the default endpoint falls back to the model key. The address
// must be https, except for a loopback address.
func voiceTarget(cfg config) (base, key string, err error) {
	if strings.TrimSpace(cfg.STT.BaseURL) != "" {
		base = strings.TrimSpace(cfg.STT.BaseURL)
		key = strings.TrimSpace(cfg.STT.APIKey)
	} else {
		base = strings.TrimSpace(cfg.BaseURL)
		key = strings.TrimSpace(cfg.STT.APIKey)
		if key == "" {
			key = strings.TrimSpace(cfg.APIKey)
		}
	}
	if base == "" {
		return "", "", errors.New("no speech-to-text endpoint is configured")
	}
	base, err = checkVoiceURL(base)
	if err != nil {
		return "", "", err
	}
	return base, key, nil
}

// checkVoiceURL enforces https for the speech-to-text endpoint; plain http
// is only allowed for a loopback address (a local model server).
func checkVoiceURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("the speech-to-text endpoint %q is not a valid URL", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return "", errors.New("the speech-to-text endpoint must use https (plain http is only allowed for localhost)")
		}
	default:
		return "", fmt.Errorf("the speech-to-text endpoint must use https, not %s", u.Scheme)
	}
	return strings.TrimRight(raw, "/"), nil
}

// isLoopbackHost reports whether host is localhost or a loopback IP.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// transcribeVoice encodes pcm as 16 kHz mono WAV and asks the speech-to-text
// endpoint for its text.
func (a *app) transcribeVoice(pcm []byte) (string, error) {
	cfg := a.cfg
	base, key, err := voiceTarget(cfg)
	if err != nil {
		return "", err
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
	endpoint := base + "/audio/transcriptions"
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	a.auditEvent(context.Background(), audit.TypeVoice, "stt", "send", "audio sent to "+base)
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

// voiceOpenError turns the audio backend's technical errors into what the
// person can act on: no input device (no microphone plugged in, or a Remote
// Desktop session without microphone redirection), blocked permission, or
// the raw error as a last resort.
func voiceOpenError(err error) string {
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "no audio input device"):
		return tr("No microphone was found. Plug in a microphone; for Remote Desktop, turn on \"Record from this computer\" in Remote audio settings and reconnect.",
			"没有检测到可用的麦克风。请插入麦克风；使用远程桌面时，请在“本地资源 › 远程音频 › 设置”里勾选“录制来自此计算机的声音”后重新连接。")
	case strings.Contains(text, "access is denied") || strings.Contains(text, "permission") || strings.Contains(text, "not allowed"):
		return tr("Windows blocked access to the microphone. Allow desktop apps to use the microphone in Settings > Privacy & security > Microphone.",
			"Windows 阻止了麦克风访问。请在“设置 › 隐私和安全性 › 麦克风”里允许桌面应用使用麦克风。")
	}
	return tr("Could not open the microphone: ", "无法打开麦克风：") + err.Error()
}
