package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"yy/internal/remoteclient"
)

// appendLine adds one line to the chat.
func (a *app) appendLine(ln chatLine) {
	a.lines.Update(func(ls []chatLine) []chatLine {
		out := make([]chatLine, len(ls), len(ls)+1)
		copy(out, ls)
		return append(out, ln)
	})
}

// send starts a remote turn with what the composer holds.
func (a *app) send() {
	text := strings.TrimSpace(a.draft.Peek())
	if text == "" || a.turnBusy.Peek() {
		return
	}
	a.draft.Set("")
	a.sendText(text)
}

// sendText starts a turn for text in the chat on screen (or a new chat when
// none is open yet). It stops following the chat's old stream and starts
// following the new turn from its first event.
func (a *app) sendText(text string) {
	text = strings.TrimSpace(text)
	if text == "" || a.turnBusy.Peek() {
		return
	}
	c := a.client()
	if c == nil {
		return
	}
	sid := a.sessionID.Peek()
	a.closeErr()
	gen := a.bumpGen()
	a.lastPrompt = text
	a.turnErrored = false
	a.turnID.Set("")
	a.pendingUserEcho = text
	a.streaming = false
	a.turnText = ""
	a.appendLine(chatLine{kind: "user", text: text})
	a.setTurnBusy(true)
	a.status.Set("yy 正在处理…")
	cid := fmt.Sprintf("m%d", time.Now().UnixNano())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		res, err := c.Ask(ctx, text, sid, cid)
		cancel()
		a.post(func() {
			if a.gen.Load() != gen || a.client() != c {
				return
			}
			if err != nil {
				a.pendingUserEcho = ""
				a.setTurnBusy(false)
				if errors.Is(err, remoteclient.ErrUnauthorized) {
					a.clearPair("这台设备已在桌面端被移除或令牌失效，请重新配对。")
					return
				}
				msg := a.friendlyErrText(err)
				a.status.Set("发送失败：" + msg)
				a.notify("error", "yy：发送失败", clipText(msg, 120), sid)
				a.showErr("发送失败", msg,
					errAction{Label: "重试", Fn: a.retryLast},
					errAction{Label: "知道了"})
				return
			}
			if sid == "" && res.SessionID != "" {
				a.sessionID.Set(res.SessionID)
				if title := a.sessionTitle.Peek(); title == "" || title == "新对话" {
					a.sessionTitle.Set(clipText(firstLine(text), 24))
				}
				a.loadModels(c, res.SessionID, gen)
			}
			if res.Queued {
				a.status.Set("排队中：等当前任务结束后开始…")
			}
			a.turnID.Set(res.TurnID)
			a.startFollowFor(c, res.SessionID, res.TurnID, gen)
		})
	}()
}

// retryLast sends the last prompt again, as the error dialog's retry offers.
func (a *app) retryLast() {
	if a.lastPrompt == "" || a.turnBusy.Peek() {
		return
	}
	a.sendText(a.lastPrompt)
}

// stopTurn asks the desktop to stop the turn this phone started (yy_cancel).
// The desktop accepts it only from the device that started the turn, so the
// stop button shows only while this phone's own turn runs. The turn_done
// event that follows restores the send button and says 已停止本轮.
func (a *app) stopTurn() {
	c := a.client()
	if c == nil || !a.canStopTurn() {
		return
	}
	turnID := a.turnID.Peek()
	a.status.Set("正在停止…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, err := c.Cancel(ctx, turnID, ""); err != nil {
			a.post(func() {
				if a.turnID.Peek() == turnID {
					a.status.Set("停止失败：" + a.friendlyErrText(err))
				}
			})
		}
	}()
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

// toggleOption picks or unpicks one option of the ask_user card: a single
// answer question keeps only the option tapped last, a multiple answer
// question adds and removes options.
func (a *app) toggleOption(opt string) {
	ask := a.ask.Peek()
	if ask == nil || a.askSending.Peek() {
		return
	}
	if !ask.Multi {
		a.askPicked.Set([]string{opt})
		return
	}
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
