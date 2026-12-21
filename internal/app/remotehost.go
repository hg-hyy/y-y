package app

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/platform"
	"yy/internal/relayclient"
	"yy/internal/remote"
	"yy/internal/transcript"
	"yy/internal/yyhome"
)

// remoteScreenMaxBytes is the size limit yy_screen puts on a desktop capture.
const remoteScreenMaxBytes = 200 * 1024

// remoteQueued is one prompt waiting for the chat's running turn to finish
// (at most one per chat; a second yy_ask while one waits answers ErrBusy).
type remoteQueued struct {
	prompt string
	io     remote.TurnIO
}

// remoteWorkspaceRoot is the one folder remote chats and tools are limited
// to: the configured workspace, or the default workspace.
func (a *app) remoteWorkspaceRoot(cfg config) string {
	if ws := cfg.Remote.workspace(); ws != "" {
		return ws
	}
	return defaultWorkspace()
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// projectIDForPath returns the project whose folder is dir, or 0 (the
// default workspace / no project).
func (a *app) projectIDForPath(dir string) int {
	if dir == "" {
		return 0
	}
	for _, p := range a.projects.Peek() {
		if p != nil && p.path != "" && sameDir(p.path, dir) {
			return p.id
		}
	}
	return 0
}

// conversationRoot is the folder a chat works in.
func (a *app) conversationRoot(c *conversation) string {
	if c == nil {
		return ""
	}
	if c.worktree != "" {
		return c.worktree
	}
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		return p.path
	}
	return defaultWorkspace()
}

// onUI runs fn on the window thread when there is a window, and directly in
// headless runs and tests (no window context).
func (a *app) onUI(fn func()) {
	if a.c == nil {
		fn()
		return
	}
	done := make(chan struct{})
	a.post(func() {
		fn()
		close(done)
	})
	<-done
}

// remoteServer returns the running remote server, or nil.
func (a *app) remoteServer() *remote.Server {
	a.remoteMu.Lock()
	defer a.remoteMu.Unlock()
	return a.remote
}

// remoteRelayState is the running relay host connection: the host itself
// and the cancel that stops its Run loop when the setting changes.
type remoteRelayState struct {
	host   *relayclient.Host
	cancel context.CancelFunc
}

// remoteRelayHost returns the running relay host, or nil.
func (a *app) remoteRelayHost() *relayclient.Host {
	a.remoteMu.Lock()
	defer a.remoteMu.Unlock()
	if a.remoteRelay == nil {
		return nil
	}
	return a.remoteRelay.host
}

// applyRemote stops the running remote server and, when the setting is on,
// starts a new one with cfg. The server lives only in this window process
// and only while the setting is on. When a relay URL is configured the
// server also forces TLS on its loopback listener (so the relay only ever
// carries ciphertext), advertises the relay in its pairing URL, and a relay
// host connection registers this computer's Ed25519 key hash and forwards
// tunneled streams to the server's loopback tunnel listener.
func (a *app) applyRemote(cfg config) {
	a.remoteMu.Lock()
	old := a.remote
	oldRelay := a.remoteRelay
	a.remote = nil
	a.remoteRelay = nil
	a.remoteMu.Unlock()
	if oldRelay != nil && oldRelay.cancel != nil {
		oldRelay.cancel()
	}
	if old != nil {
		old.Stop()
	}
	if !cfg.Remote.enabled() {
		platform.SetKeepAwake(false)
		a.clearRemotePairing()
		a.setRemoteInfo("", nil)
		return
	}
	autoDir, _ := yyhome.Path("remote")
	relayURL, relayToken := cfg.Remote.relayURL(), cfg.Remote.relayToken()
	relayIdentity := ""
	if relayURL != "" {
		identityPath, err := yyhome.Path("relay.json")
		if err != nil {
			a.remoteFailed(err)
			return
		}
		id, err := relayclient.LoadIdentity(identityPath)
		if err != nil {
			a.remoteFailed(err)
			return
		}
		relayIdentity = id.KeyHash
	}
	srv, err := remote.New(remote.Options{
		Listen:          cfg.Remote.listen(),
		TLSCert:         strings.TrimSpace(cfg.Remote.TLSCert),
		TLSKey:          strings.TrimSpace(cfg.Remote.TLSKey),
		AutoCertDir:     autoDir,
		Workspace:       a.remoteWorkspaceRoot(cfg),
		ApprovalTimeout: cfg.Remote.approvalTimeout(),
		Host:            &appRemoteHost{a: a},
		Version:         Version,
		ForceTLS:        relayURL != "",
		RelayURL:        relayURL,
		RelayHostKey:    relayIdentity,
		Audit: func(kind, detail string) {
			applog.Printf("remote: %s %s", kind, detail)
		},
		OnChange: a.remoteChanged,
	})
	if err != nil {
		a.remoteFailed(err)
		return
	}
	if err := srv.Start(); err != nil {
		a.remoteFailed(err)
		return
	}
	var relay *remoteRelayState
	if relayURL != "" {
		host, err := relayclient.NewHost(relayclient.Options{
			RelayURL:  relayURL,
			Token:     relayToken,
			LocalAddr: srv.TunnelAddr(),
			Version:   Version,
			OnState:   func(string, string) { a.remoteChanged() },
			Audit:     func(kind, detail string) { applog.Printf("relay: %s %s", kind, detail) },
		})
		if err != nil {
			srv.Stop()
			a.remoteFailed(err)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		relay = &remoteRelayState{host: host, cancel: cancel}
		go host.Run(ctx)
	}
	a.remoteMu.Lock()
	a.remote = srv
	a.remoteRelay = relay
	a.remoteMu.Unlock()
	platform.SetKeepAwake(cfg.Remote.keepAwake())
	a.refreshRemoteInfo()
}

// remoteChanged refreshes the settings card after a device is paired,
// revoked or has its scopes changed (the callback comes from a server
// goroutine, so the window update is posted).
func (a *app) remoteChanged() {
	if a.c != nil {
		a.post(a.refreshRemoteInfo)
		return
	}
	a.refreshRemoteInfo()
}

// remoteFailed reports why the remote server did not start and shows it on
// the settings card.
func (a *app) remoteFailed(err error) {
	applog.Printf("remote server not started: %v", err)
	a.clearRemotePairing()
	a.setRemoteInfo(tr("Remote access could not start: ", "远程接管无法启动：")+err.Error(), nil)
	if a.c != nil {
		a.c.Toast(tr("Remote access could not start: ", "远程接管无法启动：") + err.Error())
	}
}

func (a *app) setRemoteInfo(text string, devices []remote.Device) {
	if a.remoteInfo != nil {
		a.remoteInfo.Set(text)
	}
	if a.remoteDevices != nil {
		a.remoteDevices.Set(devices)
	}
}

// clearRemotePairing blanks the card's pairing rows (the server is not
// running).
func (a *app) clearRemotePairing() {
	if a.remoteUI.running == nil {
		return
	}
	a.remoteUI.running.Set(false)
	a.remoteUI.code.Set("")
	a.remoteUI.ttl.Set("")
	a.remoteUI.fp.Set("")
	a.remoteUI.url.Set("")
	a.remoteUI.relay.Set("")
}

// refreshRemoteInfo updates the settings card's pairing code, validity,
// fingerprint, URL and device list from the running server.
func (a *app) refreshRemoteInfo() {
	srv := a.remoteServer()
	if srv == nil {
		a.clearRemotePairing()
		a.setRemoteInfo("", nil)
		return
	}
	code, expires, url := srv.PairingInfo()
	secs := int(time.Until(expires).Seconds())
	if secs < 0 {
		secs = 0
	}
	a.remoteUI.running.Set(true)
	a.remoteUI.code.Set(code)
	a.remoteUI.ttl.Set(tr("valid for ", "有效期 ") + itoa(secs) + tr(" s", " 秒"))
	a.remoteUI.fp.Set(srv.Fingerprint())
	a.remoteUI.url.Set(url)
	if relay := a.remoteRelayHost(); relay != nil {
		state, detail := relay.State()
		txt := tr("Relay: ", "中继：") + state
		if detail != "" {
			txt += " — " + detail
		}
		txt += tr(" · host key ", " · 主机密钥 ") + relay.KeyHash()
		if n := relay.ActiveStreams(); n > 0 {
			txt += tr(" · streams ", " · 连接 ") + itoa(n)
		}
		a.remoteUI.relay.Set(txt)
	} else {
		a.remoteUI.relay.Set("")
	}
	info := ""
	if srv.Tampered() {
		info = tr("devices.json failed its signature check: every device was ignored.", "devices.json 签名校验失败：已忽略全部已配对设备。")
	}
	a.setRemoteInfo(info, srv.Devices())
}

// appRemoteHost implements remote.Host over the window's own conversation
// manager: remote turns are ordinary turns of this process.
type appRemoteHost struct{ a *app }

func (h *appRemoteHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	a := h.a
	ws := a.remoteWorkspaceRoot(a.cfgCopy())
	var c *conversation
	var err error
	a.onUI(func() {
		if req.SessionID != "" {
			for _, cv := range a.convs.Peek() {
				if cv != nil && cv.sid == req.SessionID {
					c = cv
					break
				}
			}
			if c == nil {
				err = errors.New("chat not found in the remote workspace")
				return
			}
			if !sameDir(a.conversationRoot(c), ws) {
				c = nil
				err = errors.New("chat not found in the remote workspace")
				return
			}
			return
		}
		c = a.newConversationIn(a.projectIDForPath(ws))
	})
	if err != nil {
		return remote.AskResult{}, err
	}
	if c == nil {
		return remote.AskResult{}, errors.New("could not open a chat")
	}
	var startErr error
	queued := false
	a.onUI(func() {
		queued, startErr = a.beginRemoteSend(c, req.Prompt, io)
	})
	if startErr != nil {
		return remote.AskResult{}, startErr
	}
	return remote.AskResult{SessionID: c.sid, Queued: queued}, nil
}

// beginRemoteSend starts a turn for a remote yy_ask. It mirrors beginSendIn
// but carries the remote turn io on the run context and never steals the
// desktop's current chat (D9). When the chat already has a turn running the
// prompt waits in the chat's single remote slot (queued=true); a second one
// while that slot is taken answers remote.ErrBusy.
func (a *app) beginRemoteSend(c *conversation, text string, io remote.TurnIO) (queued bool, err error) {
	if c.busy {
		if a.remoteQueued == nil {
			a.remoteQueued = map[int]*remoteQueued{}
		}
		if _, taken := a.remoteQueued[c.id]; taken {
			return false, remote.ErrBusy
		}
		a.remoteQueued[c.id] = &remoteQueued{prompt: text, io: io}
		return true, nil
	}
	nameConversation(c, text)
	store := a.ensureStore(c)
	if store == nil {
		return false, errors.New(storeErrorText(c, "could not open the chat's transcript folder"))
	}
	a.persistMeta(c)
	mine := a.newTurnIn(c, true)
	mine.text.Set(text)
	// The prompt is part of the turn's stream, so another device following
	// the chat sees what was asked.
	io.Publish(remote.Event{Type: remote.EventUser, Text: text})
	mine.start = store.Len()
	reply := a.newTurnIn(c, false)
	prompt := a.firstPrompt(c, store, text)

	c.busy = true
	if c.running != nil {
		c.running.Set(true)
	}
	a.running++
	if a.c != nil {
		a.startTicker()
	}
	runCtx, cancel := context.WithCancel(context.Background())
	a.setCancel(c.id, cancel)
	if c == a.cur && a.c != nil {
		a.busy.Set(true)
		a.pinned = true
		a.pinToEnd()
	}
	go func() {
		defer cancel()
		defer a.done(reply)
		ctx := remote.WithTurnIO(approval.WithNoAuto(runCtx), io)
		if err := a.runTurn(ctx, reply, prompt, nil); err != nil && runCtx.Err() == nil {
			a.fail(reply, err)
			io.Publish(remote.Event{Type: remote.EventError, Err: err.Error()})
		}
		io.Publish(remote.Event{Type: remote.EventTurnDone})
	}()
	return false, nil
}

// takeQueuedRemote removes and returns the remote prompt waiting on c, if
// any. It runs on the window thread (or directly in tests without a window).
func (a *app) takeQueuedRemote(c *conversation) *remoteQueued {
	if c == nil || a.remoteQueued == nil {
		return nil
	}
	q := a.remoteQueued[c.id]
	delete(a.remoteQueued, c.id)
	return q
}

// finishQueuedRemote starts the prompt that was waiting on c, or fails it
// when the chat went away while it waited.
func (a *app) finishQueuedRemote(c *conversation, q *remoteQueued) {
	if q == nil {
		return
	}
	if c == nil || c.deleted {
		q.io.Publish(remote.Event{Type: remote.EventError, Err: "the chat was deleted"})
		q.io.Publish(remote.Event{Type: remote.EventTurnDone})
		return
	}
	_, _ = a.beginRemoteSend(c, q.prompt, q.io)
}

// dropQueuedRemote drops a chat's queued remote prompt and tells the phone
// its turn will not run.
func (a *app) dropQueuedRemote(c *conversation) {
	a.finishQueuedRemote(nil, a.takeQueuedRemote(c))
}

func (h *appRemoteHost) Sessions(context.Context) ([]remote.SessionInfo, error) {
	a := h.a
	ws := a.remoteWorkspaceRoot(a.cfgCopy())
	var out []remote.SessionInfo
	a.onUI(func() {
		for _, c := range a.convs.Peek() {
			if c == nil || c.side || !sameDir(a.conversationRoot(c), ws) {
				continue
			}
			out = append(out, remote.SessionInfo{ID: c.sid, Title: c.title.Peek()})
		}
	})
	return out, nil
}

func (h *appRemoteHost) Transcript(_ context.Context, sid string) ([]remote.Message, error) {
	if sid == "" || strings.ContainsAny(sid, `/\:`) || sid == "." || sid == ".." {
		return nil, errors.New("bad session id")
	}
	dir, err := transcript.SessionDir(sid)
	if err != nil {
		return nil, err
	}
	st, err := transcript.Open(dir)
	if err != nil {
		return nil, errors.New("chat not found")
	}
	var out []remote.Message
	for _, m := range st.ItemsCopy() {
		if m == nil {
			continue
		}
		text := strings.TrimSpace(m.Contents.Text())
		if text == "" {
			continue
		}
		out = append(out, remote.Message{Role: string(m.Role), Text: text})
	}
	return out, nil
}
