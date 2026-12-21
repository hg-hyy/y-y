package app

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestComposerFooterText checks the line under the composer: the fixed note
// that the answer is made by AI, with no send hint beside it, and no separate
// theme button at the sidebar's foot.
func TestComposerFooterText(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Content is AI-generated. Please verify.") {
		t.Fatalf("the composer lacks its footer note: %q", tt.Texts())
	}
	for _, gone := range []string{"Enter to send", "Shift+Enter for a new line", "new line"} {
		if tt.HasText(gone) {
			t.Fatalf("the composer still shows %q: %q", gone, tt.Texts())
		}
	}
	// The foot of the list holds the mark alone: the theme button is gone,
	// and the mark's own click opens the settings.
	if _, ok := tt.AccessNamed("Theme"); ok {
		t.Fatalf("the sidebar still has a Theme button: %q", tt.Texts())
	}
	if _, ok := tt.AccessNamed("Settings"); !ok {
		t.Fatalf("the sidebar has no settings mark: %q", tt.Texts())
	}
}

// TestSendShortcut checks the send shortcut: Enter sends by default, and
// choosing Ctrl+Enter in the settings makes Enter start a new line instead.
func TestSendShortcut(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: "second answer"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	// Enter sends by default.
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("first")
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 1 {
		t.Fatalf("Enter sent the message %d times, want once", got)
	}

	// Choose Ctrl+Enter in the settings dialog.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Send message"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Ctrl+Enter"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Shortcuts.sendKey() != shortcutSendCtrlEnter {
		t.Fatalf("send shortcut = %q, want ctrl+enter", a.cfg.Shortcuts.Send)
	}
	if cfg := loadConfig(); cfg.Shortcuts.sendKey() != shortcutSendCtrlEnter {
		t.Fatalf("saved send shortcut = %q", cfg.Shortcuts.Send)
	}

	// Enter starts a new line now, and Ctrl+Enter sends.
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("second")
	tt.Key(0, ui.KeyEnter)
	if got := fm.requests(); got != 1 {
		t.Fatalf("Enter sent under the Ctrl+Enter shortcut: %d requests", got)
	}
	if draft := a.draft.Peek(); !strings.Contains(draft, "\n") {
		t.Fatalf("Enter did not start a new line: draft %q", draft)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	waitTurnDone(t, tt, a, 4)
	if got := fm.requests(); got != 2 {
		t.Fatalf("Ctrl+Enter did not send: %d requests", got)
	}
}

// TestVoiceShortcut checks the voice shortcut: the default Ctrl+Shift+Space
// starts recording from the microphone, and one chosen in the settings takes
// over. A fake microphone backend makes the recording deterministic in tests.
func TestVoiceShortcut(t *testing.T) {
	const toast = "Recording… press the voice key again to stop"

	waitRecording := func(t *testing.T, a *app, tt *ui.Tester) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if a.voice != nil && tt.HasText(toast) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("voice recording did not start: %q", tt.Texts())
	}
	stopRecording := func(a *app) {
		if a.voice != nil {
			a.voice.cancel()
			_ = a.voice.rec.Close()
			a.voice = nil
		}
	}

	t.Run("default", func(t *testing.T) {
		isolateProfile(t)
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
		a.voiceBackend = fakeAudioBackend{}
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		tt.Key(ui.Cmd|ui.Shift, ui.KeySpace)
		waitRecording(t, a, tt)
		stopRecording(a)
	})

	t.Run("chosen", func(t *testing.T) {
		isolateProfile(t)
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
		a.voiceBackend = fakeAudioBackend{}
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		if err := tt.Click("Settings"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		// The shortcuts sit below the first screen of the page: scroll to them.
		tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 200)
		tt.Frame()
		if err := tt.Click("Voice input"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("F9"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Save"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.voiceHotkey.Peek() != shortcutVoiceF9 {
			t.Fatalf("voice shortcut in force = %q, want f9", a.voiceHotkey.Peek())
		}
		if cfg := loadConfig(); cfg.Shortcuts.voiceKey() != shortcutVoiceF9 {
			t.Fatalf("saved voice shortcut = %q", cfg.Shortcuts.Voice)
		}
		tt.Key(0, ui.KeyF9)
		waitRecording(t, a, tt)
		stopRecording(a)
	})
}

// TestLanguageSetting chooses the interface language on the language page:
// it is saved with Save and seeded again when the dialog opens.
func TestLanguageSetting(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if a.cfg.language() != languageEnglish {
		t.Fatalf("default language = %q, want en", a.cfg.language())
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Language"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"中文", "English"} {
		if !tt.HasText(want) {
			t.Fatalf("the language drop-down lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Language == languageChinese {
		t.Fatal("the dialog applied the language before Save")
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Language != languageChinese || a.cfg.language() != languageChinese {
		t.Fatalf("saved language = %q, want zh", a.cfg.Language)
	}
	if cfg := loadConfig(); cfg.Language != languageChinese || cfg.language() != languageChinese {
		t.Fatalf("config.json language = %q, want zh", cfg.Language)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The dialog is rebuilt in the new language as soon as Save applies it.
	if err := tt.Click("语言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.fLanguage.Peek() != languageChinese {
		t.Fatalf("the reopened dialog seeded language %q, want 中文", a.fLanguage.Peek())
	}
	// Cancel keeps the saved language when another is picked.
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Language != languageChinese {
		t.Fatalf("Cancel changed the language to %q", a.cfg.Language)
	}
}

// TestLanguageConfigDefaults checks that unknown language names fall back to
// English.
func TestLanguageConfigDefaults(t *testing.T) {
	for _, in := range []string{"", "bogus", "EN"} {
		if got := (config{Language: in}).language(); got != languageEnglish {
			t.Fatalf("language(%q) = %q, want en", in, got)
		}
	}
	for _, in := range []string{"zh", "zh-CN", "zh-hans", "中文"} {
		if got := (config{Language: in}).language(); got != languageChinese {
			t.Fatalf("language(%q) = %q, want zh", in, got)
		}
	}
}

// TestShortcutConfigDefaults checks that unknown shortcut names fall back to
// the defaults.
func TestShortcutConfigDefaults(t *testing.T) {
	var empty shortcutConfig
	if empty.sendKey() != shortcutSendEnter || empty.voiceKey() != shortcutVoiceDefault {
		t.Fatalf("defaults = %q / %q", empty.sendKey(), empty.voiceKey())
	}
	bad := shortcutConfig{Send: "bogus", Voice: "bogus"}
	if bad.sendKey() != shortcutSendEnter || bad.voiceKey() != shortcutVoiceDefault {
		t.Fatalf("unknown names = %q / %q", bad.sendKey(), bad.voiceKey())
	}
}

// TestApprovalLogAllowAndClear answers the approval dialog with Allow: the
// call is in the log, the log is on disk, and the security page shows it.
func TestApprovalLogAllowAndClear(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "read it")
	waitDialog(t, tt, a)
	// fetch_url is a medium-risk call, so the dialog starts on "Don't ask
	// again": choose "Only this once" for a plain allow that is not remembered.
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)

	recs := a.approvals.Peek()
	if len(recs) != 1 {
		t.Fatalf("approval log = %+v, want one record", recs)
	}
	rec := recs[0]
	if rec.Tool != "fetch_url" || rec.Decision != approvalDecisionAllowed || rec.Auto || rec.Remembered {
		t.Fatalf("record = %+v, want an allowed fetch_url from the dialog", rec)
	}
	if rec.Mode == "" || rec.Time.IsZero() {
		t.Fatalf("record lacks its mode or time: %+v", rec)
	}

	path, err := approvalsPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("approvals.json was not written: %v", err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("approvals.json mode = %o, want 600", perm)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stored []approvalRecord
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("approvals.json is not JSON: %v", err)
	}
	if len(stored) != 1 || stored[0].Decision != approvalDecisionAllowed {
		t.Fatalf("approvals.json = %+v", stored)
	}
	if got := loadApprovalRecords(); len(got) != 1 || got[0].Tool != "fetch_url" {
		t.Fatalf("loaded approval log = %+v", got)
	}

	// The security page lists it.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Approval log")
	for _, want := range []string{"Approval log", "fetch_url", "Allowed"} {
		if !tt.HasText(want) {
			t.Fatalf("the security page lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("No approval records yet.") {
		t.Fatalf("the security page shows the empty state with a record in the log: %q", tt.Texts())
	}

	// Clear log empties the page and the file.
	clickInSettings(t, tt, "Clear log")
	if !tt.HasText("No approval records yet.") {
		t.Fatalf("Clear log left records on the page: %q", tt.Texts())
	}
	if len(a.approvals.Peek()) != 0 {
		t.Fatalf("approval log after Clear = %+v", a.approvals.Peek())
	}
	if got := loadApprovalRecords(); len(got) != 0 {
		t.Fatalf("approvals.json after Clear = %+v", got)
	}
}

// TestApprovalLogDeny answers the approval dialog with Deny: the record says
// so, and the call never runs.
func TestApprovalLogDeny(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "read it")
	waitDialog(t, tt, a)
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)

	recs := a.approvals.Peek()
	if len(recs) != 1 {
		t.Fatalf("approval log = %+v, want one record", recs)
	}
	if recs[0].Decision != approvalDecisionDenied || recs[0].Auto {
		t.Fatalf("record = %+v, want a denied fetch_url", recs[0])
	}
	if got := loadApprovalRecords(); len(got) != 1 || got[0].Decision != approvalDecisionDenied {
		t.Fatalf("approvals.json = %+v", got)
	}
}

// TestApprovalLogAutoAllowed runs a tool call the mode lets through on its
// own: it is logged as an automatic allow, with no dialog.
func TestApprovalLogAutoAllowed(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "run it")
	waitTurnDone(t, tt, a, 2)
	if a.askOpen.Peek() {
		t.Fatal("the call asked for approval in auto mode")
	}
	recs := a.approvals.Peek()
	if len(recs) != 1 {
		t.Fatalf("approval log = %+v, want one record", recs)
	}
	if recs[0].Tool != "bash" || recs[0].Decision != approvalDecisionAllowed || !recs[0].Auto {
		t.Fatalf("record = %+v, want an automatic allow of bash", recs[0])
	}

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Approval log")
	if !tt.HasText("bash") || !tt.HasText("Allowed · auto") {
		t.Fatalf("the security page does not show the automatic allow: %q", tt.Texts())
	}
}

// TestUsagePage lists each chat's token use on the usage page: the totals
// at the top and one row per chat, the largest use first.
func TestUsagePage(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{text: "big answer", usage: &modelUsage{prompt: 5000, completion: 1000, cached: 800}},
		modelTurn{text: "small answer", usage: &modelUsage{prompt: 200, completion: 50}},
	)
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 2)

	rows := collectUsage(a.sessionRoot())
	if len(rows) != 2 {
		t.Fatalf("usage rows = %+v, want two", rows)
	}
	if rows[0].Title != "first question" || rows[0].tokens() != 6000 {
		t.Fatalf("the largest chat is not first: %+v", rows)
	}
	if rows[1].Title != "second question" || rows[1].tokens() != 250 {
		t.Fatalf("second row = %+v, want the second question's 250 tokens", rows[1])
	}
	if rows[0].InputTokens != 5000 || rows[0].OutputTokens != 1000 || rows[0].CachedTokens != 800 || !rows[0].CostKnown {
		t.Fatalf("big row = %+v", rows[0])
	}
	totals := totalUsage(rows)
	if totals.Chats != 2 || totals.InputTokens != 5200 || totals.OutputTokens != 1050 || totals.CachedTokens != 800 {
		t.Fatalf("totals = %+v", totals)
	}

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{
		"Token usage",
		"Total tokens",
		fmtTokens(totals.InputTokens+totals.OutputTokens) + " tokens",
		"first question",
		"second question",
		fmtTokens(rows[0].tokens()) + " tok",
		fmtTokens(rows[1].tokens()) + " tok",
		"in " + fmtTokens(totals.InputTokens) + " · out " + fmtTokens(totals.OutputTokens) + " · cached 800",
		fmtUsageCost(totals.CostMicros),
		"2 chats",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the usage page lacks %q: %q", want, tt.Texts())
		}
	}
	for _, want := range []string{"Input", "Output"} {
		if !tt.HasExactText(want) {
			t.Fatalf("the usage chart legend lacks %q: %q", want, tt.Texts())
		}
	}

	// A model without a price shows cost unknown.
	t.Run("unknown model price", func(t *testing.T) {
		isolateProfile(t)
		_, baseURL := newFakeModel(t, modelTurn{text: "hi", usage: &modelUsage{prompt: 300, completion: 20}})
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		if err := tt.Click("Settings"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Usage"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for _, want := range []string{"Token usage", "hello", "320 tok", "cost unknown", "1 chat"} {
			if !tt.HasText(want) {
				t.Fatalf("the usage page lacks %q: %q", want, tt.Texts())
			}
		}
	})
}

// TestLanguageTranslatesUI switches the interface to Chinese and checks that
// the view is rebuilt in it: the composer, the sidebar, the panel and the
// settings dialog all follow the saved language, and Cancel keeps the one in
// force.
func TestLanguageTranslatesUI(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Language"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"内容由AI生成，请仔细核实", "新聊天", "发送", "设置"} {
		if !tt.HasText(want) {
			t.Fatalf("the Chinese interface lacks %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessNamed("发送"); !ok {
		t.Fatalf("the send button is not translated: %q", tt.Texts())
	}
	if _, ok := tt.AccessNamed("Settings"); !ok {
		t.Fatalf("the settings mark lost its stable label: %q", tt.Texts())
	}
	// The settings dialog opens in Chinese too.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"通用", "模型", "安全", "用量", "外观", "语言", "快捷键", "更新"} {
		if !tt.HasText(want) {
			t.Fatalf("the settings dialog lacks %q: %q", want, tt.Texts())
		}
	}
	// Cancelling does not put the old language back.
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.language() != languageChinese {
		t.Fatalf("language after Cancel = %q, want zh", a.cfg.language())
	}
	if !tt.HasText("内容由AI生成，请仔细核实") {
		t.Fatalf("Cancel switched the interface back: %q", tt.Texts())
	}
}

// TestStopButtonIsHighlighted checks the send button while a run is in
// flight: it turns into a 32px stop button with an accent background and a
// larger icon, and a click cancels the run.
func TestStopButtonIsHighlighted(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	send, ok := tt.Find("Send")
	if !ok {
		t.Fatalf("no send button: %q", tt.Texts())
	}
	if send.W != sendButtonSize || send.H != sendButtonSize {
		t.Fatalf("send button = %vx%v, want %v", send.W, send.H, sendButtonSize)
	}
	// A run in flight swaps in the stop button.
	stopped := false
	a.setCancel(a.cur.id, func() { stopped = true })
	a.busy.Set(true)
	tt.Frame()
	stop, ok := tt.Find("Stop")
	if !ok {
		t.Fatalf("no stop button while busy: %q", tt.Texts())
	}
	if stop.W != sendButtonSize || stop.H != sendButtonSize {
		t.Fatalf("stop button = %vx%v, want %v", stop.W, stop.H, sendButtonSize)
	}
	if _, ok := tt.Find("Send"); ok {
		t.Fatal("the send button is still shown while busy")
	}
	// The button's background is the accent, not the plain text colour of
	// the send button: sample a pixel just inside its left edge, away from
	// the icon in the middle.
	img := tt.Image()
	scale := float32(img.Rect.Dx()) / 1120
	px := img.RGBAAt(int((stop.X+5)*scale), int((stop.Y+stop.H/2)*scale))
	if px.B < 150 || px.B <= px.R {
		t.Fatalf("stop button background = %v, want the accent highlight", px)
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	if !stopped {
		t.Fatal("clicking Stop did not cancel the run")
	}
	a.busy.Set(false)
	tt.Frame()
	if _, ok := tt.Find("Send"); !ok {
		t.Fatal("the send button did not come back")
	}
}
