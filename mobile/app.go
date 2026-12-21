package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/remoteclient"
)

// chatLine is one row of the chat: what the person typed, yy's reply (the
// last one grows as text_delta arrives), a tool step, or an error.
type chatLine struct {
	kind string // user, yy, tool, error
	text string
}

// approvalView is the pending approval card.
type approvalView struct {
	ID, Tool, Summary, Impact string
	ExpiresIn                 int
}

// askView is the pending ask_user card.
type askView struct {
	ID       string
	Question string
	Options  []string
	Multi    bool
}

// savedState is what the app keeps between runs: the desktop address, the
// device identity and the pinned certificate fingerprint.
type savedState struct {
	BaseURL     string `json:"base_url"`
	DeviceID    string `json:"device_id"`
	Token       string `json:"token"`
	Fingerprint string `json:"fingerprint"`
	Name        string `json:"name"`
	// Key is the base64 Ed25519 seed this phone pairs with. Keeping it lets
	// the desktop recognise the same phone on a re-pair and update its
	// existing device entry instead of adding a second one.
	Key string `json:"key,omitempty"`
	// RelayURL and RelayHostKey are yy's blind relay route (empty when the
	// phone only reaches the desktop directly); RelayToken is the relay's
	// shared token when it has one.
	RelayURL     string `json:"relay_url,omitempty"`
	RelayHostKey string `json:"host_key,omitempty"`
	RelayToken   string `json:"relay_token,omitempty"`
	// Theme is the appearance the person picked: "light", "dark", or empty
	// to follow the phone's system setting.
	Theme string `json:"theme,omitempty"`
}

// savedKey decodes the saved Ed25519 seed, or returns nil to make a new key.
func savedKey(b64 string) ed25519.PrivateKey {
	if b64 == "" {
		return nil
	}
	seed, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil
	}
	return ed25519.NewKeyFromSeed(seed)
}

type app struct {
	win  *mygo.Window
	ctx  *ui.Context
	mu   sync.RWMutex
	cli  *remoteclient.Client
	save savedState

	screen  *ui.Signal[string] // pair | sessions | chat
	theme   *ui.Signal[string] // system | light | dark
	status  *ui.Signal[string]
	busy    *ui.Signal[bool]
	fAddr   *ui.Signal[string]
	fCode   *ui.Signal[string]
	fName   *ui.Signal[string]
	fpLabel *ui.Signal[string]
	// The optional relay route, filled in when the phone is not on the
	// desktop's network (or adopted from the desktop's pairing response).
	fRelayURL     *ui.Signal[string]
	fRelayHostKey *ui.Signal[string]
	fRelayToken   *ui.Signal[string]

	sessions   *ui.Signal[[]remoteclient.Session]
	deviceLine *ui.Signal[string]

	sessionID    *ui.Signal[string]
	sessionTitle *ui.Signal[string]
	lines        *ui.Signal[[]chatLine]
	draft        *ui.Signal[string]
	turnBusy     *ui.Signal[bool]
	streaming    bool // UI thread only: the last yy line is still growing

	ap         *ui.Signal[*approvalView]
	apSending  *ui.Signal[bool]
	ask        *ui.Signal[*askView]
	askPicked  *ui.Signal[[]string]
	askCustom  *ui.Signal[string]
	askSending *ui.Signal[bool]

	shot     *ui.Signal[[]byte]
	shotNote *ui.Signal[string]
}

func newApp() *app {
	return &app{
		screen:        ui.NewSignal("pair"),
		theme:         ui.NewSignal("system"),
		status:        ui.NewSignal(""),
		busy:          ui.NewSignal(false),
		fAddr:         ui.NewSignal(""),
		fCode:         ui.NewSignal(""),
		fName:         ui.NewSignal("我的手机"),
		fpLabel:       ui.NewSignal(""),
		fRelayURL:     ui.NewSignal(""),
		fRelayHostKey: ui.NewSignal(""),
		fRelayToken:   ui.NewSignal(""),
		sessions:      ui.NewSignalFunc[[]remoteclient.Session](nil, nil),
		deviceLine:    ui.NewSignal(""),
		sessionID:     ui.NewSignal(""),
		sessionTitle:  ui.NewSignal(""),
		lines:         ui.NewSignalFunc[[]chatLine](nil, nil),
		draft:         ui.NewSignal(""),
		turnBusy:      ui.NewSignal(false),
		ap:            ui.NewSignal[*approvalView](nil),
		apSending:     ui.NewSignal(false),
		ask:           ui.NewSignal[*askView](nil),
		askPicked:     ui.NewSignalFunc[[]string](nil, nil),
		askCustom:     ui.NewSignal(""),
		askSending:    ui.NewSignal(false),
		shot:          ui.NewSignalFunc[[]byte](nil, nil),
		shotNote:      ui.NewSignal(""),
	}
}

// post runs fn on the window's thread, whichever goroutine called it.
func (a *app) post(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	if a.ctx != nil {
		a.ctx.Post(fn)
		return
	}
	fn()
}

func stateFile() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "remote.json")
}

func (a *app) loadState() {
	// The saved appearance applies whether or not a pairing was saved.
	defer a.applyTheme()
	p := stateFile()
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var st savedState
	if json.Unmarshal(data, &st) == nil {
		a.save = st
		a.fAddr.Set(st.BaseURL)
		a.fpLabel.Set(st.Fingerprint)
		if st.Name != "" {
			a.fName.Set(st.Name)
		}
		a.fRelayURL.Set(st.RelayURL)
		a.fRelayHostKey.Set(st.RelayHostKey)
		a.fRelayToken.Set(st.RelayToken)
		switch st.Theme {
		case "light", "dark":
			a.theme.Set(st.Theme)
		default:
			a.theme.Set("system")
		}
	}
}

// themeSource maps the picked appearance to MyGo's appearance source.
func themeSource(mode string) mygo.ThemeSource {
	switch mode {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// applyTheme gives the app the appearance the person picked: follow the
// phone, or hold light or dark whatever the phone does. Before the window
// is up (and in tests that build the view without one) there is no app
// loop to apply it on, so the choice waits in the theme signal and the
// window shows it as it opens.
func (a *app) applyTheme() {
	if a.win == nil {
		return
	}
	mygo.Theme.SetSource(themeSource(a.theme.Peek()))
}

// cycleTheme moves to the next appearance (system, light, dark), applies it
// and saves the choice beside the pairing.
func (a *app) cycleTheme() {
	next := "light"
	switch a.theme.Peek() {
	case "light":
		next = "dark"
	case "dark":
		next = "system"
	}
	a.theme.Set(next)
	a.save.Theme = ""
	if next != "system" {
		a.save.Theme = next
	}
	a.applyTheme()
	a.persistState()
}

func (a *app) persistState() {
	p := stateFile()
	if p == "" {
		return
	}
	data, err := json.MarshalIndent(a.save, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, data, 0o600)
}

func (a *app) client() *remoteclient.Client {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cli
}

func (a *app) setClient(c *remoteclient.Client) {
	a.mu.Lock()
	a.cli = c
	a.mu.Unlock()
}

// connectSaved reconnects with the saved device when there is one; it
// returns false when the app has to show the pairing screen.
func (a *app) connectSaved() bool {
	if a.save.Token == "" || a.save.BaseURL == "" || a.save.DeviceID == "" {
		return false
	}
	c, err := remoteclient.New(remoteclient.Options{
		BaseURL:      a.save.BaseURL,
		Fingerprint:  a.save.Fingerprint,
		DeviceID:     a.save.DeviceID,
		Token:        a.save.Token,
		RelayURL:     a.save.RelayURL,
		RelayHostKey: a.save.RelayHostKey,
		RelayToken:   a.save.RelayToken,
	})
	if err != nil {
		return false
	}
	a.setClient(c)
	a.fAddr.Set(a.save.BaseURL)
	a.fpLabel.Set(a.save.Fingerprint)
	name := a.save.Name
	if name == "" {
		name = "我的手机"
	}
	a.fName.Set(name)
	a.deviceLine.Set(name + " · " + a.save.DeviceID)
	a.screen.Set("sessions")
	a.refreshSessions()
	return true
}

// clearPair forgets the paired device and returns to the pairing screen.
func (a *app) clearPair(msg string) {
	a.setClient(nil)
	a.save = savedState{
		Fingerprint:  a.save.Fingerprint,
		BaseURL:      a.save.BaseURL,
		Key:          a.save.Key,
		RelayURL:     a.save.RelayURL,
		RelayHostKey: a.save.RelayHostKey,
		RelayToken:   a.save.RelayToken,
		Theme:        a.save.Theme,
	}
	if p := stateFile(); p != "" {
		_ = os.Remove(p)
	}
	a.sessions.Set(nil)
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.turnBusy.Set(false)
	a.screen.Set("pair")
	a.status.Set(msg)
}

// fail shows an error from a background call: a revoked token goes back to
// pairing, anything else lands in the status line.
func (a *app) fail(err error) { a.failClient(nil, err) }

// failClient is fail for a call made with c: a 401 from a client that is no
// longer the current one (an earlier pairing's request still in flight when
// the phone paired again) is ignored, so it cannot wipe the new pairing.
func (a *app) failClient(c *remoteclient.Client, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, remoteclient.ErrUnauthorized) {
		if c != nil && a.client() != c {
			return
		}
		a.post(func() { a.clearPair("这台设备已在桌面端被移除或令牌失效，请重新配对。") })
		return
	}
	a.post(func() { a.status.Set(err.Error()) })
}

// doPair pairs with the desktop using the form and moves to the chat list.
func (a *app) doPair() {
	addr := strings.TrimSpace(a.fAddr.Peek())
	code := strings.TrimSpace(a.fCode.Peek())
	name := strings.TrimSpace(a.fName.Peek())
	relayURL := strings.TrimSpace(a.fRelayURL.Peek())
	relayHostKey := strings.TrimSpace(a.fRelayHostKey.Peek())
	relayToken := strings.TrimSpace(a.fRelayToken.Peek())
	if addr == "" {
		a.status.Set("请填写桌面地址，例如 192.168.1.3:8765")
		return
	}
	if len(code) != 6 {
		a.status.Set("配对码是 6 位数字，显示在桌面端「远程接管」卡片上")
		return
	}
	if name == "" {
		name = "我的手机"
	}
	a.busy.Set(true)
	a.status.Set("正在连接桌面…")
	go func() {
		c, err := remoteclient.New(remoteclient.Options{
			BaseURL:      addr,
			Key:          savedKey(a.save.Key),
			RelayURL:     relayURL,
			RelayHostKey: relayHostKey,
			RelayToken:   relayToken,
		})
		if err != nil {
			a.busy.Set(false)
			a.fail(err)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		ver, err := c.Health(ctx)
		if err != nil {
			a.post(func() { a.busy.Set(false) })
			a.fail(err)
			return
		}
		res, err := c.Pair(ctx, code, name, "android")
		if err != nil {
			a.post(func() { a.busy.Set(false) })
			a.fail(err)
			return
		}
		a.post(func() {
			a.setClient(c)
			key := ""
			if priv := c.PrivateKey(); len(priv) == ed25519.PrivateKeySize {
				key = base64.StdEncoding.EncodeToString(priv.Seed())
			}
			// The desktop advertises its relay in the pairing response;
			// keep what it sent, else what the form had.
			keepRelay, keepHost := res.RelayURL, res.HostKey
			if keepRelay == "" {
				keepRelay, keepHost = relayURL, relayHostKey
			}
			a.save = savedState{
				BaseURL:      c.BaseURL(),
				DeviceID:     res.DeviceID,
				Token:        res.Token,
				Fingerprint:  res.Fingerprint,
				Name:         name,
				Key:          key,
				RelayURL:     keepRelay,
				RelayHostKey: keepHost,
				RelayToken:   relayToken,
				Theme:        a.save.Theme,
			}
			a.persistState()
			a.fRelayURL.Set(keepRelay)
			a.fRelayHostKey.Set(keepHost)
			a.busy.Set(false)
			a.fCode.Set("")
			a.fpLabel.Set(res.Fingerprint)
			a.deviceLine.Set(name + " · " + res.DeviceID)
			via := ""
			if keepRelay != "" {
				via = "（中继 " + keepRelay + "）"
			}
			a.status.Set("已连接 yy " + ver + via + "；证书指纹 " + res.Fingerprint)
			a.screen.Set("sessions")
			a.refreshSessions()
		})
	}()
}

// refreshSessions loads the chats of the remote workspace.
func (a *app) refreshSessions() {
	c := a.client()
	if c == nil {
		return
	}
	a.status.Set("正在加载会话…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		ss, err := c.ListSessions(ctx)
		if err != nil {
			a.failClient(c, err)
			return
		}
		a.post(func() {
			a.sessions.Set(ss)
			a.status.Set("")
		})
	}()
}

// openSession shows one chat: its recent transcript, then the composer.
func (a *app) openSession(sess remoteclient.Session) {
	c := a.client()
	if c == nil {
		return
	}
	a.sessionID.Set(sess.ID)
	a.sessionTitle.Set(sess.Title)
	a.lines.Set(nil)
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.streaming = false
	a.status.Set("")
	a.screen.Set("chat")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		msgs, err := c.ReadSession(ctx, sess.ID, 30)
		if err != nil {
			a.failClient(c, err)
			return
		}
		var out []chatLine
		for _, m := range msgs {
			switch m.Role {
			case "user":
				out = append(out, chatLine{kind: "user", text: m.Text})
			case "assistant":
				out = append(out, chatLine{kind: "yy", text: m.Text})
			}
		}
		a.post(func() {
			if len(out) > 0 {
				a.lines.Set(out)
			}
		})
	}()
}

// backToSessions leaves the chat and refreshes the list.
func (a *app) backToSessions() {
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.status.Set("")
	a.screen.Set("sessions")
	a.refreshSessions()
}

// startNewChat opens an empty chat: the next message creates a new session
// in the remote workspace.
func (a *app) startNewChat() {
	a.sessionID.Set("")
	a.sessionTitle.Set("新对话")
	a.lines.Set(nil)
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.streaming = false
	a.status.Set("")
	a.screen.Set("chat")
}

// send starts a remote turn with what the composer holds.
func (a *app) send() {
	text := strings.TrimSpace(a.draft.Peek())
	if text == "" || a.turnBusy.Peek() {
		return
	}
	c := a.client()
	if c == nil {
		return
	}
	sid := a.sessionID.Peek()
	a.draft.Set("")
	a.appendLine(chatLine{kind: "user", text: text})
	a.streaming = false
	a.turnBusy.Set(true)
	a.status.Set("yy 正在处理…")
	cid := fmt.Sprintf("m%d", time.Now().UnixNano())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		res, err := c.Ask(ctx, text, sid, cid)
		cancel()
		if err != nil {
			a.post(func() { a.turnBusy.Set(false) })
			a.fail(err)
			return
		}
		if res.SessionID != "" && sid == "" {
			a.post(func() { a.sessionID.Set(res.SessionID) })
		}
		if res.Queued {
			a.post(func() { a.status.Set("排队中：等当前任务结束后开始…") })
		}
		a.pollTurn(c, res.TurnID)
	}()
}

// pollTurn reads the turn's events until turn_done, retrying a dropped
// connection a few times before giving up on this turn.
func (a *app) pollTurn(c *remoteclient.Client, turnID string) {
	since := 0
	fails := 0
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		page, err := c.Turn(ctx, turnID, since)
		cancel()
		if err != nil {
			if errors.Is(err, remoteclient.ErrUnauthorized) {
				a.failClient(c, err)
				return
			}
			fails++
			if fails >= 5 {
				a.post(func() {
					a.turnBusy.Set(false)
					a.status.Set("连接中断：" + err.Error())
				})
				return
			}
			a.post(func() { a.status.Set("连接中断，重试中…") })
			time.Sleep(1200 * time.Millisecond)
			continue
		}
		fails = 0
		for _, ev := range page.Events {
			a.handleEvent(ev)
		}
		since = page.Next
		if page.Done {
			a.post(func() {
				a.streaming = false
				a.turnBusy.Set(false)
				a.status.Set("")
				a.ap.Set(nil)
				a.ask.Set(nil)
			})
			return
		}
		time.Sleep(450 * time.Millisecond)
	}
}

func (a *app) appendLine(ln chatLine) {
	a.lines.Update(func(ls []chatLine) []chatLine {
		out := make([]chatLine, len(ls), len(ls)+1)
		copy(out, ls)
		return append(out, ln)
	})
}

// handleEvent applies one turn event on the window thread.
func (a *app) handleEvent(ev remoteclient.Event) {
	switch ev.Type {
	case remoteclient.EventText:
		a.post(func() {
			ls := a.lines.Peek()
			if n := len(ls); n > 0 && a.streaming && ls[n-1].kind == "yy" {
				cp := make([]chatLine, len(ls))
				copy(cp, ls)
				cp[n-1].text = ev.Text
				a.lines.Set(cp)
				return
			}
			a.streaming = true
			a.appendLine(chatLine{kind: "yy", text: ev.Text})
		})
	case remoteclient.EventTextReset:
		a.post(func() {
			ls := a.lines.Peek()
			if n := len(ls); n > 0 && a.streaming && ls[n-1].kind == "yy" {
				cp := make([]chatLine, len(ls))
				copy(cp, ls)
				cp[n-1].text = ""
				a.lines.Set(cp)
			}
		})
	case remoteclient.EventToolCall:
		text := strings.TrimSpace(ev.Lead + " " + ev.Strong + " " + ev.Tail)
		if text == "" {
			text = ev.Tool
		}
		a.post(func() {
			a.streaming = false
			a.appendLine(chatLine{kind: "tool", text: "· " + text})
		})
	case remoteclient.EventApprovalRequest:
		a.post(func() {
			a.apSending.Set(false)
			a.ap.Set(&approvalView{ID: ev.ApprovalID, Tool: ev.Tool, Summary: ev.Summary, Impact: ev.Impact, ExpiresIn: ev.ExpiresIn})
		})
	case remoteclient.EventApprovalAnswer:
		a.post(func() {
			if cur := a.ap.Peek(); cur != nil && cur.ID == ev.ApprovalID {
				a.ap.Set(nil)
			}
		})
	case remoteclient.EventAskUser:
		a.post(func() {
			a.askSending.Set(false)
			a.askPicked.Set(nil)
			a.askCustom.Set("")
			a.ask.Set(&askView{ID: ev.AskID, Question: ev.Question, Options: ev.Options, Multi: ev.Multi})
		})
	case remoteclient.EventAskUserAnswer:
		a.post(func() {
			if cur := a.ask.Peek(); cur != nil && cur.ID == ev.AskID {
				a.ask.Set(nil)
			}
		})
	case remoteclient.EventError:
		a.post(func() { a.appendLine(chatLine{kind: "error", text: "错误：" + ev.Err}) })
	}
}

// answerApproval sends this device's vote on the pending approval. There
// is no remember option on the phone.
func (a *app) answerApproval(allow bool) {
	ap := a.ap.Peek()
	c := a.client()
	if ap == nil || c == nil || a.apSending.Peek() {
		return
	}
	a.apSending.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := c.Approve(ctx, ap.ID, allow); err != nil {
			a.post(func() { a.apSending.Set(false) })
			a.failClient(c, err)
			return
		}
		a.post(func() {
			if cur := a.ap.Peek(); cur != nil && cur.ID == ap.ID {
				a.ap.Set(nil)
			}
			a.apSending.Set(false)
		})
	}()
}

// toggleOption picks or unpicks one option of the ask_user card.
func (a *app) toggleOption(opt string) {
	a.askPicked.Update(func(p []string) []string {
		out := make([]string, 0, len(p)+1)
		found := false
		for _, v := range p {
			if v == opt {
				found = true
				continue
			}
			out = append(out, v)
		}
		if !found {
			out = append(out, opt)
		}
		return out
	})
}

// submitAsk answers the pending question with the picked options and the
// typed text.
func (a *app) submitAsk() {
	ask := a.ask.Peek()
	c := a.client()
	if ask == nil || c == nil || a.askSending.Peek() {
		return
	}
	parts := append([]string(nil), a.askPicked.Peek()...)
	if custom := strings.TrimSpace(a.askCustom.Peek()); custom != "" {
		parts = append(parts, custom)
	}
	if len(parts) == 0 {
		return
	}
	answer := strings.Join(parts, "、")
	a.askSending.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := c.Answer(ctx, ask.ID, answer); err != nil {
			a.post(func() { a.askSending.Set(false) })
			a.failClient(c, err)
			return
		}
		a.post(func() {
			if cur := a.ask.Peek(); cur != nil && cur.ID == ask.ID {
				a.ask.Set(nil)
			}
			a.askSending.Set(false)
		})
	}()
}

// lookAtDesktop fetches a desktop screenshot (needs the desktop scope).
func (a *app) lookAtDesktop() {
	c := a.client()
	if c == nil {
		return
	}
	a.shotNote.Set("正在截取桌面…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		res, err := c.Screen(ctx)
		if err != nil {
			msg := "看桌面失败：" + err.Error()
			low := strings.ToLower(err.Error())
			if strings.Contains(low, "forbidden") || strings.Contains(low, "unknown tool") || strings.Contains(low, "not found") {
				msg = "看桌面需要桌面端为这台设备开启「桌面控制」：" + err.Error()
			}
			a.post(func() { a.shotNote.Set(msg) })
			return
		}
		a.post(func() {
			a.shot.Set(res.PNG)
			a.shotNote.Set(fmt.Sprintf("桌面 %d×%d（截图 %d×%d）", res.OrigWidth, res.OrigHeight, res.Width, res.Height))
		})
	}()
}

// removeSelf revokes this device on the desktop and forgets the pairing.
func (a *app) removeSelf() {
	c := a.client()
	if c == nil {
		return
	}
	a.status.Set("正在移除本设备…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := c.RevokeSelf(ctx)
		if err != nil && !errors.Is(err, remoteclient.ErrUnauthorized) {
			a.fail(err)
			return
		}
		a.post(func() { a.clearPair("本设备已移除，请重新配对。") })
	}()
}
