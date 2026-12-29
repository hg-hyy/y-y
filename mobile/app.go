package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/remoteclient"
)

// chatLine is one row of the chat: what the person typed, yy's reply (the
// last one grows as text_delta arrives), a tool step, an artifact card, or
// an error.
type chatLine struct {
	kind string // user, yy, tool, error, artifact
	text string
	// Tool steps: the call they belong to, whether they finished, and a
	// short excerpt of their result.
	callID string
	done   bool
	result string
	// Artifact cards: the file a tool wrote or edited.
	path    string
	name    string
	action  string
	size    int64
	preview string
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

// errAction is one button of the app's error dialog.
type errAction struct {
	Label       string
	Destructive bool
	Fn          func()
}

// errInfo is what the error dialog shows.
type errInfo struct {
	Title   string
	Text    string
	Actions []errAction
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

	screen  *ui.Signal[string] // pair | scan | sessions | chat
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
	// pinFP is the certificate fingerprint a scanned or pasted pairing link
	// carried; doPair pins it for the first connection.
	pinFP string

	sessions   *ui.Signal[[]remoteclient.Session]
	deviceLine *ui.Signal[string]
	// searchHits is the desktop's yy_search_sessions answer for the current
	// query; nil while the query is empty, the tool is unavailable or the
	// request failed. searchSeq is UI-thread only and drops answers for an
	// older query.
	searchHits *ui.Signal[*remoteclient.SearchResult]
	searchSeq  int
	// usage is the desktop's yy_usage answer for the remote workspace; nil
	// while the tool is unavailable, the request is in flight or it failed
	// (usageErr then holds a short message). usageSeq drops older answers.
	usage    *ui.Signal[*remoteclient.UsageResult]
	usageErr *ui.Signal[string]
	usageSeq int
	// wsGit and wsTree are the read-only workspace summary (yy_ws_git and the
	// top-level yy_ws_tree); nil while unavailable, loading or failed.
	wsGit  *ui.Signal[*remoteclient.WSGitResult]
	wsTree *ui.Signal[*remoteclient.WSTreeResult]
	wsErr  *ui.Signal[string]
	wsSeq  int
	// caps is the remote tool names the desktop offers this device (MCP
	// tools/list). Entries newer than the desktop stay hidden while it is
	// empty or the check failed; capsFor is UI-thread only and records which
	// client the list was fetched for.
	caps       *ui.Signal[[]string]
	capsFor    *remoteclient.Client
	refreshing *ui.Signal[bool]
	query      *ui.Signal[string]
	// filter is the chat list filter chip: all, running, or waiting.
	filter *ui.Signal[string]
	// foldedGroups holds the date headings of the chat list the person
	// folded; it lives as long as the app, not across runs.
	foldedGroups *ui.Signal[map[string]bool]
	// sessionsLoading is UI-thread only: a chat list request is in flight.
	sessionsLoading bool
	// md is the Markdown look of yy's replies, shared by every reply view.
	md *markdown.Options

	sessionID    *ui.Signal[string]
	sessionTitle *ui.Signal[string]
	lines        *ui.Signal[[]chatLine]
	draft        *ui.Signal[string]
	drafts       map[string]string // per-chat unsent drafts (UI thread)
	turnBusy     *ui.Signal[bool]
	// turnID is the remote turn this phone started in the open chat, for
	// yy_cancel. It is empty while following another device's turn.
	turnID    *ui.Signal[string]
	streaming bool // UI thread only: the last yy line is still growing

	ap         *ui.Signal[*approvalView]
	apSending  *ui.Signal[bool]
	ask        *ui.Signal[*askView]
	askPicked  *ui.Signal[[]string]
	askCustom  *ui.Signal[string]
	askSending *ui.Signal[bool]

	shot     *ui.Signal[[]byte]
	shotNote *ui.Signal[string]

	// Model picker: the phone picks among the desktop's configured models.
	models       *ui.Signal[[]remoteclient.ModelInfo]
	modelCur     *ui.Signal[string]
	modelName    *ui.Signal[string]
	modelOpen    *ui.Signal[bool]
	modelLoading *ui.Signal[bool]
	modelErr     *ui.Signal[string]
	modelBusy    *ui.Signal[bool]

	// Dialogs.
	errOpen *ui.Signal[bool]
	errSig  *ui.Signal[*errInfo]
	rmOpen  *ui.Signal[bool]
	rmBusy  *ui.Signal[bool]
	// Settings dialog: the four tabs of the phone's read-mostly settings.
	settingsOpen *ui.Signal[bool]
	settingsTab  *ui.Signal[string]

	// Screen scanning.
	scan     *scanState
	scanNote *ui.Signal[string]

	// Chat turn bookkeeping (UI thread only).
	lastPrompt      string
	pendingUserEcho string
	turnErrored     bool
	// turnText is the running turn's whole reply text as last delivered by
	// text_delta: the runtime accumulates it across the turn's tool steps,
	// so the phone keeps the cursor to show only the new part after a tool.
	turnText string

	// Follow generation: each navigation or new send bumps it so updates
	// posted by an old stream are dropped.
	gen atomic.Int64

	followMu     sync.Mutex
	followCancel func()
	followSid    string

	// Notifications and background execution.
	foreground atomic.Bool
	noteFn     func(note)
	keepFn     func(string) func() // tests inject a fake KeepRunning
	keepMu     sync.Mutex
	keepStop   func()

	// pendingSid is a chat to open once the app has a connection and its
	// chat list (a notification tap while the app was not running).
	pendingSid string
}

func newApp() *app {
	a := &app{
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
		searchHits:    ui.NewSignal[*remoteclient.SearchResult](nil),
		usage:         ui.NewSignal[*remoteclient.UsageResult](nil),
		usageErr:      ui.NewSignal(""),
		wsGit:         ui.NewSignal[*remoteclient.WSGitResult](nil),
		wsTree:        ui.NewSignal[*remoteclient.WSTreeResult](nil),
		wsErr:         ui.NewSignal(""),
		caps:          ui.NewSignalFunc[[]string](nil, nil),
		refreshing:    ui.NewSignal(false),
		query:         ui.NewSignal(""),
		filter:        ui.NewSignal("all"),
		foldedGroups:  ui.NewSignalFunc[map[string]bool](nil, nil),
		md: &markdown.Options{
			Theme:    &markdown.Theme{FontSize: 14},
			WrapCode: true,
			// The phone's long press opens the message menu (copy, quote):
			// the view's own selection and context menu would take it.
			ShareSelection: true,
		},
		sessionID:    ui.NewSignal(""),
		sessionTitle: ui.NewSignal(""),
		lines:        ui.NewSignalFunc[[]chatLine](nil, nil),
		draft:        ui.NewSignal(""),
		drafts:       map[string]string{},
		turnBusy:     ui.NewSignal(false),
		turnID:       ui.NewSignal(""),
		ap:           ui.NewSignal[*approvalView](nil),
		apSending:    ui.NewSignal(false),
		ask:          ui.NewSignal[*askView](nil),
		askPicked:    ui.NewSignalFunc[[]string](nil, nil),
		askCustom:    ui.NewSignal(""),
		askSending:   ui.NewSignal(false),
		shot:         ui.NewSignalFunc[[]byte](nil, nil),
		shotNote:     ui.NewSignal(""),
		models:       ui.NewSignalFunc[[]remoteclient.ModelInfo](nil, nil),
		modelCur:     ui.NewSignal(""),
		modelName:    ui.NewSignal(""),
		modelOpen:    ui.NewSignal(false),
		modelLoading: ui.NewSignal(false),
		modelErr:     ui.NewSignal(""),
		modelBusy:    ui.NewSignal(false),
		errOpen:      ui.NewSignal(false),
		errSig:       ui.NewSignal[*errInfo](nil),
		rmOpen:       ui.NewSignal(false),
		rmBusy:       ui.NewSignal(false),
		settingsOpen: ui.NewSignal(false),
		settingsTab:  ui.NewSignal("general"),
		scan:         newScanState(),
		scanNote:     ui.NewSignal(""),
	}
	a.foreground.Store(true)
	return a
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

// bumpGen invalidates work started for the previous screen or turn.
func (a *app) bumpGen() int64 { return a.gen.Add(1) }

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
	a.setTheme(next)
}

// setTheme picks an appearance (system, light, dark), applies it and saves
// the choice beside the pairing.
func (a *app) setTheme(mode string) {
	if mode != "light" && mode != "dark" {
		mode = "system"
	}
	a.theme.Set(mode)
	a.save.Theme = ""
	if mode != "system" {
		a.save.Theme = mode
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
	a.capsFor = nil
	a.caps.Set(nil)
	a.resetSearchHits()
	a.resetUsage()
	a.resetWS()
}

// hasTool reports whether the desktop offers the named remote tool. Reading
// the caps signal subscribes the calling view, so an entry hidden on an older
// desktop appears once the capability list arrives. Before the list arrives,
// or when the check failed, it answers false and the entry stays hidden.
func (a *app) hasTool(name string) bool {
	for _, n := range a.caps.Get() {
		if n == name {
			return true
		}
	}
	return false
}

// setTurnBusy updates the running flag and keeps the app working in the
// background while a turn runs: a phone gives a just-backgrounded app a
// short window (about three minutes on Android, thirty seconds on iOS) in
// which the stream still delivers events and the local notifications fire.
func (a *app) setTurnBusy(v bool) {
	a.turnBusy.Set(v)
	if v {
		a.acquireKeep()
	} else {
		a.turnID.Set("")
		a.releaseKeep()
	}
}

// canStopTurn reports whether the composer's send button shows the stop
// button: this phone started the running turn and the desktop offers
// yy_cancel. Another device's turn cannot be stopped from here.
func (a *app) canStopTurn() bool {
	return a.turnBusy.Get() && a.turnID.Get() != "" && a.hasTool("yy_cancel")
}

// showErr opens the error dialog. Call it on the window thread (or from a
// post callback).
func (a *app) showErr(title, text string, actions ...errAction) {
	if len(actions) == 0 {
		actions = []errAction{{Label: "知道了"}}
	}
	a.errSig.Set(&errInfo{Title: title, Text: text, Actions: actions})
	a.errOpen.Set(true)
}

func (a *app) closeErr() {
	a.errOpen.Set(false)
	a.errSig.Set(nil)
}

// closeOverlays closes every dialog of the previous screen.
func (a *app) closeOverlays() {
	a.errOpen.Set(false)
	a.errSig.Set(nil)
	a.rmOpen.Set(false)
	a.modelOpen.Set(false)
	a.settingsOpen.Set(false)
}

// fail shows an error from a background call: a revoked token goes back to
// pairing, anything else lands in the status line and the error dialog.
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
	msg := a.friendlyErrText(err)
	a.post(func() {
		a.status.Set(msg)
		a.showErr("请求失败", msg, errAction{Label: "知道了"})
	})
}

// friendlyErrText turns a client or network error into something the person
// on the phone can act on.
func (a *app) friendlyErrText(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, remoteclient.ErrPairExpired):
		return "配对码已过期或已被使用：请在桌面端「远程接管」卡片点『重新生成配对码』，把新码填到这里再试。"
	case errors.Is(err, remoteclient.ErrPairLocked):
		return "连续输错次数过多，配对已临时锁定，请等几分钟后再试。"
	case errors.Is(err, remoteclient.ErrPairBadCode):
		return "配对码不正确：请核对桌面端卡片上的 6 位数字。"
	case errors.Is(err, remoteclient.ErrPairBusy):
		return "另一台手机正在配对，请稍等几秒再试。"
	case errors.Is(err, remoteclient.ErrBadBaseURL):
		return "桌面地址格式不对：应类似 192.168.1.3:8765。"
	case errors.Is(err, remoteclient.ErrBadRelay):
		return "中继配置不完整：中继地址和 43 位主机密钥要同时填写。"
	case errors.Is(err, remoteclient.ErrUnauthorized):
		return "这台设备已在桌面端被移除或令牌失效，请重新配对。"
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "certificate fingerprint mismatch"):
		return "证书指纹与桌面端不一致：可能连到了另一台设备，或桌面端重新生成了证书。确认是同一台电脑后，可在配对页清空证书指纹再试；否则请检查桌面地址。"
	case strings.Contains(low, "relay"):
		return "中继连接失败：请检查中继地址、桌面端是否在线并已连接中继，以及中继令牌是否正确。"
	case strings.Contains(low, "outside the remote workspace"):
		return "这个聊天不在桌面端的远程工作区里，手机只能查看，继续请回到电脑上；也可以在手机端新建对话。"
	case strings.Contains(low, "connection refused"), strings.Contains(low, "actively refused"):
		return "连接被拒绝：桌面端可能没有启用远程接管、端口不对，或手机与电脑不在同一 Wi-Fi/热点；电脑防火墙也需要放行该端口。"
	case strings.Contains(low, "i/o timeout"), strings.Contains(low, "deadline exceeded"), strings.Contains(low, "no route to host"),
		strings.Contains(low, "network is unreachable"), strings.Contains(low, "no such host"), strings.Contains(low, "connection reset"),
		strings.Contains(low, "unexpected eof"), strings.Contains(low, "broken pipe"):
		return "连不上桌面：请确认手机与电脑在同一 Wi-Fi/热点、桌面端已启用远程接管并在运行；不在同一网络时请填写中继地址与主机密钥。"
	}
	return msg
}

// statusOr keeps a status line set for a moment; used for transient notes.
func (a *app) setStatusIfGen(gen int64, c *remoteclient.Client, text string) {
	a.post(func() {
		if a.gen.Load() != gen || (c != nil && a.client() != c) {
			return
		}
		a.status.Set(text)
	})
}

// modelLabel is the entry's display name: its name, else the model id.
func modelLabel(m remoteclient.ModelInfo) string {
	if strings.TrimSpace(m.Name) != "" {
		return m.Name
	}
	return m.Model
}
