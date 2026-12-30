package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/platform"
	"yy/internal/relayclient"
	"yy/internal/remote"
	"yy/internal/resilience"
	"yy/internal/shown"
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
	turn   string // the queued turn's id, so yy_cancel can drop just this one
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
	return a.workDir(c)
}

// inRemoteWorkspace reports whether chat c belongs to the remote workspace ws:
// it works in ws, or it works in its own per-chat folder while ws is the
// default workspace (a chat without a project keeps its files in
// ~/.yy/chatspace and shares the default workspace's scope, so the phone
// lists it beside the chats working in the shared root).
func (a *app) inRemoteWorkspace(c *conversation, ws string) bool {
	if c == nil || ws == "" {
		return false
	}
	if sameDir(a.conversationRoot(c), ws) {
		return true
	}
	return sameDir(ws, defaultWorkspace()) && restoredWorkspaceDir(c.sid, c.wsDir) != ""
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
		a.refreshRemoteInfo()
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

// appRemoteHost implements remote.Host over the window's own conversation
// manager: remote turns are ordinary turns of this process.
type appRemoteHost struct {
	a     *app
	mu    sync.Mutex
	turns map[string]int // remote turn id -> chat id, for yy_cancel
}

// ApproveDirectBash asks both the desktop dialog (without remember options)
// and the phone for a direct yy_bash call; the workspace shown in the dialog
// is the remote workspace root.
func (h *appRemoteHost) ApproveDirectBash(ctx context.Context, io remote.TurnIO, command string) (bool, error) {
	a := h.a
	args, _ := json.Marshal(map[string]string{"command": command})
	root := a.remoteWorkspaceRoot(a.cfgCopy())
	ctx = context.WithValue(ctx, runKey{}, &runContext{root: root})
	ctx = remote.WithTurnIO(approval.WithNoAuto(ctx), io)
	reply := a.askApproval(ctx, approval.Call{Name: "bash", Arguments: string(args)})
	return reply.Answer == approval.AnswerAllow, nil
}

func (h *appRemoteHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	a := h.a
	ws := a.remoteWorkspaceRoot(a.cfgCopy())
	var c *conversation
	var err error
	a.onUI(func() {
		if req.SessionID != "" {
			c, err = a.remoteConversation(req.SessionID)
			if err != nil {
				return
			}
			return
		}
		c = a.newConversationIn(a.projectIDForPath(ws))
		// A chat the phone starts opens on the desktop, so the person sees
		// the new conversation and its live reply there too. Unsaved editor
		// edits are confirmed first, as on any switch.
		a.openConversation(c)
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
	h.rememberTurn(req.TurnID, c.id)
	return remote.AskResult{SessionID: c.sid, Queued: queued}, nil
}

// remoteConversation finds the chat sid in the remote workspace. Callers run
// it on the window thread.
func (a *app) remoteConversation(sid string) (*conversation, error) {
	if sid == "" {
		return nil, errors.New("session_id is required")
	}
	ws := a.remoteWorkspaceRoot(a.cfgCopy())
	for _, cv := range a.convs.Peek() {
		if cv == nil || cv.sid != sid {
			continue
		}
		if !a.inRemoteWorkspace(cv, ws) {
			break
		}
		return cv, nil
	}
	return nil, errors.New("this chat works outside the remote workspace; continue it on the desktop")
}

// clipRunes caps text to at most n runes, ending with an ellipsis when it
// was cut, so a remote event never carries a whole file or tool result.
func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// remoteErrorEvent turns a turn error into the event the phone shows: a
// rate-limited or quota answer carries a code and whether a retry can help,
// so the phone offers a retry or a model switch instead of only printing
// the text.
func remoteErrorEvent(err error) remote.Event {
	ev := remote.Event{Type: remote.EventError, Err: err.Error()}
	low := strings.ToLower(ev.Err)
	quota := false
	for _, n := range quotaNeedles {
		if strings.Contains(low, n) {
			quota = true
			break
		}
	}
	switch {
	case quota:
		ev.Code = remote.ErrCodeQuota
	case strings.Contains(low, "429") || strings.Contains(low, "rate limit") || strings.Contains(low, "too many requests"):
		ev.Code = remote.ErrCodeRateLimit
		ev.Retryable = true
	case resilience.Transient(ev.Err):
		ev.Code = remote.ErrCodeTransient
		ev.Retryable = true
	}
	return ev
}

// beginRemoteSend starts a turn for a remote yy_ask. It mirrors beginSendIn
// but carries the remote turn io on the run context. A chat the phone starts
// is opened on the desktop by Ask; a turn in an existing chat never steals
// the desktop's current chat (D9). When the chat already has a turn running
// the prompt waits in the chat's single remote slot (queued=true); a second
// one while that slot is taken answers remote.ErrBusy.
func (a *app) beginRemoteSend(c *conversation, text string, io remote.TurnIO) (queued bool, err error) {
	if msg := a.pendingSendBlock(c); msg != "" {
		return false, errors.New(msg)
	}
	// A chat the phone starts or writes to stays in the shared workspace root
	// the phone sees, not in a per-chat folder.
	c.remote = true
	if c.busy {
		if a.remoteQueued == nil {
			a.remoteQueued = map[int]*remoteQueued{}
		}
		if _, taken := a.remoteQueued[c.id]; taken {
			return false, remote.ErrBusy
		}
		a.remoteQueued[c.id] = &remoteQueued{prompt: text, io: io, turn: io.TurnID()}
		io.Publish(remote.Event{Type: remote.EventStatus, Phase: "queued", Text: "排队中：等当前任务结束后开始…"})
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
	io.Publish(remote.Event{Type: remote.EventStatus, Phase: "running", Text: "yy 正在处理…"})
	mine.start = store.Len()
	reply := a.newTurnIn(c, false)
	reply.owner = mine
	prompt := a.firstPrompt(c, store, text)

	if turn := io.TurnID(); turn != "" {
		if a.remoteTurns == nil {
			a.remoteTurns = map[int]string{}
		}
		a.remoteTurns[c.id] = turn
	}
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
		turn := io.TurnID()
		defer cancel()
		defer a.done(reply)
		ctx := remote.WithTurnIO(approval.WithNoAuto(runCtx), io)
		if err := a.runTurn(ctx, reply, prompt, nil); err != nil && runCtx.Err() == nil {
			a.fail(reply, err)
			io.Publish(remoteErrorEvent(err))
		}
		// A stopped run ends with a canceled turn_done so the phone shows
		// "已停止本轮" instead of a finished task.
		io.Publish(remote.Event{Type: remote.EventTurnDone, Canceled: runCtx.Err() != nil})
		if turn != "" {
			a.onUI(func() {
				if a.remoteTurns[c.id] == turn {
					delete(a.remoteTurns, c.id)
				}
			})
		}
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
		switch string(m.Role) {
		case "assistant":
			text = shown.AssistantText(text)
		case "user":
			text = transcript.UserText(m)
		}
		if text == "" {
			continue
		}
		out = append(out, remote.Message{Role: string(m.Role), Text: text})
	}
	return out, nil
}
