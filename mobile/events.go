package main

import (
	"context"
	"errors"
	"time"

	"yy/internal/remoteclient"
)

// startFollowFor starts following a chat's events under gen. A non-empty
// turnID first replays that turn from its beginning (a turn this phone just
// started), then the chat passively.
func (a *app) startFollowFor(c *remoteclient.Client, sid, turnID string, gen int64) {
	if c == nil || sid == "" || a.gen.Load() != gen {
		return
	}
	a.followMu.Lock()
	if a.followCancel != nil {
		a.followCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.followCancel = cancel
	a.followSid = sid
	a.followMu.Unlock()
	go a.followLoop(ctx, c, sid, turnID, gen)
}

// stopFollow cancels the active event follower.
func (a *app) stopFollow() {
	a.followMu.Lock()
	if a.followCancel != nil {
		a.followCancel()
		a.followCancel = nil
	}
	a.followSid = ""
	a.followMu.Unlock()
}

// followSidOf returns the chat the follower is following, if any.
func (a *app) followSidOf() string {
	a.followMu.Lock()
	defer a.followMu.Unlock()
	return a.followSid
}

// postLive applies fn on the window thread only while gen and the client are
// still the ones the work was started for.
func (a *app) postLive(gen int64, c *remoteclient.Client, fn func()) {
	a.post(func() {
		if a.gen.Load() != gen {
			return
		}
		if c != nil && a.client() != c {
			return
		}
		fn()
	})
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// followLoop follows a chat over the desktop's event stream, falling back to
// polling when the stream drops, so events arrive as they happen.
func (a *app) followLoop(ctx context.Context, c *remoteclient.Client, sid, turnID string, gen int64) {
	since := 0
	apply := func(ev remoteclient.Event) {
		a.postLive(gen, c, func() { a.handleEvent(ev) })
	}
	if turnID != "" {
		a.followTurn(ctx, c, sid, turnID, gen, &since, apply)
		if ctx.Err() != nil || a.gen.Load() != gen || a.client() != c {
			return
		}
	}
	a.followChat(ctx, c, sid, gen, &since, apply)
}

// followTurn follows one turn from its start over the event stream.
func (a *app) followTurn(ctx context.Context, c *remoteclient.Client, sid, turnID string, gen int64, since *int, apply func(remoteclient.Event)) {
	done := false
	err := c.Events(ctx, turnID, "", *since, func(it remoteclient.StreamItem) bool {
		if it.Reset {
			a.reloadTranscript(gen, c, sid)
			return true
		}
		ev := it.Event
		if ev.Seq > 0 {
			if ev.Seq <= *since {
				return true
			}
			*since = ev.Seq
		}
		apply(ev)
		if ev.Type == remoteclient.EventTurnDone {
			done = true
			return false
		}
		return true
	})
	if ctx.Err() != nil || done {
		return
	}
	if errors.Is(err, remoteclient.ErrUnauthorized) {
		a.handleUnauthorized(gen, c)
		return
	}
	a.pollTurn(ctx, c, turnID, sid, gen, since, apply)
}

// pollTurn falls back to yy_turn for one turn until it finishes or the
// connection fails for good.
func (a *app) pollTurn(ctx context.Context, c *remoteclient.Client, turnID, sid string, gen int64, since *int, apply func(remoteclient.Event)) {
	fails := 0
	for ctx.Err() == nil && a.gen.Load() == gen && a.client() == c {
		pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		var page remoteclient.TurnPage
		var err error
		if turnID != "" {
			page, err = c.Turn(pctx, turnID, *since)
		} else {
			page, err = c.TurnSession(pctx, sid, *since)
		}
		cancel()
		if err != nil {
			if ctx.Err() != nil || a.gen.Load() != gen {
				return
			}
			if errors.Is(err, remoteclient.ErrUnauthorized) {
				a.handleUnauthorized(gen, c)
				return
			}
			fails++
			if fails >= 5 {
				a.connectionLost(gen, c, sid, err)
				return
			}
			a.setStatusIfGen(gen, c, "连接中断，重试中…")
			if !sleepCtx(ctx, 1200*time.Millisecond) {
				return
			}
			continue
		}
		fails = 0
		if page.Reset {
			a.reloadTranscript(gen, c, sid)
		}
		for _, ev := range page.Events {
			if ev.Seq > 0 {
				if ev.Seq <= *since {
					continue
				}
				*since = ev.Seq
			}
			apply(ev)
			if ev.Type == remoteclient.EventTurnDone {
				return
			}
		}
		if page.Next > *since {
			*since = page.Next
		}
		if page.Done {
			return
		}
		if !sleepCtx(ctx, 450*time.Millisecond) {
			return
		}
	}
}

// followChat follows a chat's events passively: the running turn and every
// turn started later, from any device.
func (a *app) followChat(ctx context.Context, c *remoteclient.Client, sid string, gen int64, since *int, apply func(remoteclient.Event)) {
	for ctx.Err() == nil && a.gen.Load() == gen && a.client() == c {
		err := c.Events(ctx, "", sid, *since, func(it remoteclient.StreamItem) bool {
			if it.Reset {
				a.reloadTranscript(gen, c, sid)
				return true
			}
			ev := it.Event
			if ev.Seq > 0 {
				if ev.Seq <= *since {
					return true
				}
				*since = ev.Seq
			}
			apply(ev)
			return true
		})
		if ctx.Err() != nil || a.gen.Load() != gen {
			return
		}
		if errors.Is(err, remoteclient.ErrUnauthorized) {
			a.handleUnauthorized(gen, c)
			return
		}
		if a.pollChat(ctx, c, sid, gen, since, apply) {
			return
		}
		if !sleepCtx(ctx, time.Second) {
			return
		}
	}
}

// pollChat falls back to polling the chat's latest turn. It returns true when
// the follower should stop; false asks the caller to try the event stream
// again after a quiet stretch.
func (a *app) pollChat(ctx context.Context, c *remoteclient.Client, sid string, gen int64, since *int, apply func(remoteclient.Event)) bool {
	fails, idle := 0, 0
	for ctx.Err() == nil && a.gen.Load() == gen && a.client() == c {
		pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		page, err := c.TurnSession(pctx, sid, *since)
		cancel()
		if err != nil {
			if ctx.Err() != nil || a.gen.Load() != gen {
				return true
			}
			if errors.Is(err, remoteclient.ErrUnauthorized) {
				a.handleUnauthorized(gen, c)
				return true
			}
			fails++
			if fails >= 5 {
				a.connectionLost(gen, c, sid, err)
				return true
			}
			a.setStatusIfGen(gen, c, "连接中断，重试中…")
			if !sleepCtx(ctx, 1200*time.Millisecond) {
				return true
			}
			continue
		}
		fails = 0
		if page.Reset {
			a.reloadTranscript(gen, c, sid)
		}
		had := false
		for _, ev := range page.Events {
			if ev.Seq > 0 {
				if ev.Seq <= *since {
					continue
				}
				*since = ev.Seq
			}
			apply(ev)
			had = true
		}
		if page.Next > *since {
			*since = page.Next
		}
		if had {
			idle = 0
		} else {
			idle++
			if idle >= 20 {
				return false
			}
		}
		delay := 2 * time.Second
		if !page.Done && had {
			delay = 450 * time.Millisecond
		}
		if !sleepCtx(ctx, delay) {
			return true
		}
	}
	return true
}

func (a *app) handleUnauthorized(gen int64, c *remoteclient.Client) {
	a.postLive(gen, c, func() {
		a.clearPair("这台设备已在桌面端被移除或令牌失效，请重新配对。")
	})
}

// connectionLost runs when polling also gave up: the app says so, offers to
// reconnect or change the pairing, and notifies when in the background.
func (a *app) connectionLost(gen int64, c *remoteclient.Client, sid string, err error) {
	a.postLive(gen, c, func() {
		a.streaming = false
		a.turnText = ""
		a.setTurnBusy(false)
		a.pendingUserEcho = ""
		msg := "与桌面的连接中断：" + a.friendlyErrText(err)
		a.status.Set(msg)
		a.notify("interrupt", "yy 任务中断", clipText(a.sessionTitle.Peek()+"："+msg, 120), sid)
		a.showErr("连接中断", msg+"\n\n可以点「重试」重新连接；若桌面地址已变化或设备被移除，请点「重新配对」修改地址或重新配对。",
			errAction{Label: "重试", Fn: func() { a.refollowChat(sid) }},
			errAction{Label: "重新配对", Fn: a.reconnectForm},
			errAction{Label: "知道了"})
	})
}

// refollowChat restarts following the chat after a lost connection.
func (a *app) refollowChat(sid string) {
	c := a.client()
	if c == nil || sid == "" || a.screen.Peek() != "chat" || a.sessionID.Peek() != sid {
		return
	}
	gen := a.bumpGen()
	a.status.Set("正在重新连接…")
	a.startFollowFor(c, sid, "", gen)
}
