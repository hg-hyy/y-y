package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"yy/internal/remoteclient"
	"yy/internal/shown"
)

// linesFromMessages turns a transcript into chat lines.
func linesFromMessages(msgs []remoteclient.Message) []chatLine {
	var out []chatLine
	for _, m := range msgs {
		switch m.Role {
		case "user":
			out = append(out, chatLine{kind: "user", text: m.Text})
		case "assistant":
			out = append(out, chatLine{kind: "yy", text: shown.StripFollowUps(m.Text)})
		}
	}
	return out
}

// storeDraft keeps the composer's unsent text for the chat on screen.
func (a *app) storeDraft() {
	if a.screen.Peek() != "chat" || a.drafts == nil {
		return
	}
	key := a.sessionID.Peek()
	if txt := a.draft.Peek(); txt != "" {
		a.drafts[key] = txt
	} else {
		delete(a.drafts, key)
	}
}

// restoreDraft puts the chat's own unsent draft into the composer.
func (a *app) restoreDraft(key string) {
	if a.drafts == nil {
		a.draft.Set("")
		return
	}
	a.draft.Set(a.drafts[key])
}

// refreshSessions loads the chats of the remote workspace. A failed load
// keeps the list it already had and shows why, with a retry and a way to fix
// the address or pair again.
func (a *app) refreshSessions() {
	a.loadSessions(true)
}

// loadSessions fetches the chat list. A loud load is one the person asked
// for (opening the list, pulling down, tapping 刷新): it shows a loading
// status and reports a failure. A quiet load runs while the list stays on
// screen, so a chat started on the desktop shows up without a pull; it keeps
// the list and the status it has when the request fails.
func (a *app) loadSessions(loud bool) {
	c := a.client()
	if c == nil {
		if loud {
			a.refreshing.Set(false)
		}
		return
	}
	if a.sessionsLoading {
		return
	}
	a.sessionsLoading = true
	if loud {
		a.status.Set("正在加载会话…")
		a.refreshing.Set(true)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		ss, err := c.ListSessions(ctx)
		a.post(func() {
			a.sessionsLoading = false
			if loud {
				a.refreshing.Set(false)
			}
			if a.client() != c {
				return
			}
			if err != nil {
				if errors.Is(err, remoteclient.ErrUnauthorized) {
					a.failClient(c, err)
					return
				}
				if !loud {
					return
				}
				msg := a.friendlyErrText(err)
				a.status.Set("加载会话失败：" + msg)
				if a.screen.Peek() == "sessions" {
					a.showErr("无法加载会话", msg,
						errAction{Label: "重试", Fn: a.refreshSessions},
						errAction{Label: "修改地址/重新配对", Fn: a.reconnectForm},
						errAction{Label: "知道了"})
				}
				return
			}
			a.sessions.Set(ss)
			if loud || strings.HasPrefix(a.status.Peek(), "加载会话失败：") {
				a.status.Set("")
			}
			if sid := a.pendingSid; sid != "" && a.screen.Peek() == "sessions" {
				a.pendingSid = ""
				a.openSessionByID(sid)
			}
		})
	}()
}

// sessionsPollInterval is how often the chat list refreshes quietly while it
// stays on screen.
var sessionsPollInterval = 4 * time.Second

// pollSessionsOnce refreshes the chat list quietly when the list is on
// screen, the app is in the foreground and a chat list load is not already
// running.
func (a *app) pollSessionsOnce() {
	a.post(func() {
		if a.screen.Peek() != "sessions" || !a.foreground.Load() || a.client() == nil || a.sessionsLoading {
			return
		}
		a.loadSessions(false)
	})
}

// pollSessions refreshes the chat list quietly while the list is on screen
// and the app is in the foreground, so chats started on the desktop appear
// without a pull.
func (a *app) pollSessions() {
	t := time.NewTicker(sessionsPollInterval)
	defer t.Stop()
	for range t.C {
		a.pollSessionsOnce()
	}
}

// openSession shows one chat: its recent transcript, the pending state of a
// running turn, and the composer.
func (a *app) openSession(sess remoteclient.Session) {
	c := a.client()
	if c == nil {
		return
	}
	a.storeDraft()
	a.stopFollow()
	a.bumpGen()
	a.releaseKeep()
	a.stopScan()
	a.closeOverlays()
	a.sessionID.Set(sess.ID)
	a.sessionTitle.Set(sess.Title)
	a.lines.Set(nil)
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.streaming = false
	a.turnErrored = false
	a.pendingUserEcho = ""
	a.turnBusy.Set(false)
	a.status.Set("正在加载会话…")
	a.restoreDraft(sess.ID)
	a.screen.Set("chat")
	gen := a.gen.Load()
	a.loadModels(c, sess.ID, gen)
	go a.loadTranscript(c, sess.ID, gen, true)
}

// openSessionByID opens a chat the app knows only by its id (for example
// from a notification tap), looking its title up in the loaded list.
func (a *app) openSessionByID(sid string) {
	if sid == "" {
		return
	}
	if a.client() == nil {
		a.pendingSid = sid
		return
	}
	title := sid
	for _, s := range a.sessions.Peek() {
		if s.ID == sid {
			title = s.Title
			break
		}
	}
	a.openSession(remoteclient.Session{ID: sid, Title: title})
}

// loadTranscript reads the chat's newest messages and, when startFollow is
// set, starts following the chat's live events afterwards.
func (a *app) loadTranscript(c *remoteclient.Client, sid string, gen int64, startFollow bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	msgs, err := c.ReadSession(ctx, sid, 40)
	a.post(func() {
		if a.gen.Load() != gen || a.client() != c || a.screen.Peek() != "chat" || a.sessionID.Peek() != sid {
			return
		}
		if err != nil {
			if errors.Is(err, remoteclient.ErrUnauthorized) {
				a.failClient(c, err)
				return
			}
			msg := a.friendlyErrText(err)
			a.status.Set("加载会话失败：" + msg)
			a.showErr("无法加载会话", msg,
				errAction{Label: "重试", Fn: func() { a.retryTranscript(c, sid) }},
				errAction{Label: "返回会话列表", Fn: a.backToSessions},
				errAction{Label: "知道了"})
			return
		}
		a.lines.Set(linesFromMessages(msgs))
		a.status.Set("")
		if startFollow {
			a.startFollowFor(c, sid, "", gen)
		}
	})
}

// retryTranscript reloads the chat on screen after a failed load.
func (a *app) retryTranscript(c *remoteclient.Client, sid string) {
	if a.client() != c || a.sessionID.Peek() != sid {
		return
	}
	gen := a.bumpGen()
	a.status.Set("正在加载会话…")
	go a.loadTranscript(c, sid, gen, true)
}

// reloadTranscript reloads the chat on screen while following it (the
// desktop's event buffer dropped events the phone had not read yet). The
// fresh transcript carries only text, so tool steps and artifact cards
// already on screen stay where they were: dropping them would hide what yy
// wrote.
func (a *app) reloadTranscript(gen int64, c *remoteclient.Client, sid string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		msgs, err := c.ReadSession(ctx, sid, 40)
		if err != nil {
			return
		}
		a.post(func() {
			if a.gen.Load() != gen || a.client() != c || a.screen.Peek() != "chat" || a.sessionID.Peek() != sid {
				return
			}
			a.lines.Set(mergeTranscriptLines(a.lines.Peek(), linesFromMessages(msgs)))
		})
	}()
}

// mergeTranscriptLines puts the fresh transcript text back while keeping the
// tool and artifact lines of old in their place: each kept line goes before
// the fresh text line that follows the same number of user or yy lines it
// had in old, or at the end when old had more text than fresh.
func mergeTranscriptLines(old, fresh []chatLine) []chatLine {
	var extra []chatLine
	var at []int
	texts := 0
	for _, ln := range old {
		switch ln.kind {
		case "user", "yy":
			texts++
		case "tool", "artifact":
			extra = append(extra, ln)
			at = append(at, texts)
		}
	}
	if len(extra) == 0 {
		return fresh
	}
	out := make([]chatLine, 0, len(fresh)+len(extra))
	ei := 0
	for ti := 0; ti < len(fresh); ti++ {
		for ei < len(extra) && at[ei] <= ti {
			out = append(out, extra[ei])
			ei++
		}
		out = append(out, fresh[ti])
	}
	return append(out, extra[ei:]...)
}

// backToSessions leaves the chat and refreshes the list.
func (a *app) backToSessions() {
	a.storeDraft()
	a.stopFollow()
	a.bumpGen()
	a.releaseKeep()
	a.stopScan()
	a.closeOverlays()
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.streaming = false
	a.pendingUserEcho = ""
	a.turnBusy.Set(false)
	a.status.Set("")
	a.screen.Set("sessions")
	a.refreshSessions()
}

// startNewChat opens an empty chat: the next message creates a new session
// in the remote workspace.
func (a *app) startNewChat() {
	c := a.client()
	a.storeDraft()
	a.stopFollow()
	a.bumpGen()
	a.releaseKeep()
	a.stopScan()
	a.closeOverlays()
	a.sessionID.Set("")
	a.sessionTitle.Set("新对话")
	a.lines.Set(nil)
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.streaming = false
	a.turnErrored = false
	a.pendingUserEcho = ""
	a.turnBusy.Set(false)
	a.status.Set("")
	a.restoreDraft("")
	a.screen.Set("chat")
	if c != nil {
		a.loadModels(c, "", a.gen.Load())
	}
}

// visibleSessions filters the chat list by the search text.
func (a *app) visibleSessions() []remoteclient.Session {
	ss := a.sessions.Peek()
	q := a.query.Peek()
	if q == "" {
		return ss
	}
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return ss
	}
	var out []remoteclient.Session
	for _, s := range ss {
		if strings.Contains(strings.ToLower(s.Title), q) {
			out = append(out, s)
		}
	}
	return out
}
