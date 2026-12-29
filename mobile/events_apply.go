package main

import (
	"strings"

	"yy/internal/remoteclient"
	"yy/internal/resilience"
	"yy/internal/shown"
)

// classifyTurnError decides what a turn error means for the phone: a quota
// problem (retry does not help, another model may), a rate limit or transient
// failure (retry helps, and another model may too), an interruption, or
// something else.
func classifyTurnError(msg, code string, retryable bool) (kind string, retry, canSwitch bool) {
	low := strings.ToLower(msg)
	quota := code == remoteclient.ErrCodeQuota
	if !quota {
		for _, n := range []string{
			"insufficient_quota", "insufficient quota", "quota_exceeded",
			"exceeded your current quota", "insufficient_balance", "insufficient balance",
			"insufficient account balance", "billing", "credit balance", "out of credits",
			"payment required", "account balance",
		} {
			if strings.Contains(low, n) {
				quota = true
				break
			}
		}
	}
	rate := code == remoteclient.ErrCodeRateLimit || strings.Contains(low, "429") ||
		strings.Contains(low, "rate limit") || strings.Contains(low, "too many requests")
	interrupted := strings.Contains(low, "canceled") || strings.Contains(low, "cancelled") || strings.Contains(low, "中断")
	switch {
	case quota:
		return "quota", false, true
	case rate:
		return "rate_limit", true, true
	case interrupted:
		return "interrupt", true, false
	case code == remoteclient.ErrCodeTransient || retryable || resilience.Transient(msg):
		return "transient", true, false
	}
	return "other", false, false
}

// eventMarksRunning reports whether ev is a sign that a turn is running or
// queued. A phone that follows a chat it did not start (opened while the
// desktop turn was running, or a turn another device began later) only sees
// these events, so they must put the chat in the running state too.
func eventMarksRunning(ev remoteclient.Event) bool {
	switch ev.Type {
	case remoteclient.EventUser, remoteclient.EventText, remoteclient.EventTextReset,
		remoteclient.EventToolCall, remoteclient.EventToolResult, remoteclient.EventToolEnd,
		remoteclient.EventArtifact, remoteclient.EventApprovalRequest, remoteclient.EventAskUser:
		return true
	case remoteclient.EventStatus:
		switch ev.Phase {
		case "queued", "running", "thinking", "tool", "retrying":
			return true
		}
	}
	return false
}

// handleEvent applies one turn event on the window thread.
func (a *app) handleEvent(ev remoteclient.Event) {
	if !a.turnBusy.Peek() && eventMarksRunning(ev) {
		a.setTurnBusy(true)
	}
	switch ev.Type {
	case remoteclient.EventUser:
		a.turnText = ""
		a.streaming = false
		if a.pendingUserEcho == ev.Text {
			a.pendingUserEcho = ""
			return
		}
		ls := a.lines.Peek()
		if n := len(ls); n > 0 && ls[n-1].kind == "user" && ls[n-1].text == ev.Text {
			return
		}
		a.appendLine(chatLine{kind: "user", text: ev.Text})
	case remoteclient.EventText:
		a.applyTurnText(ev.Text)
	case remoteclient.EventTextReset:
		a.turnText = ""
		ls := a.lines.Peek()
		if n := len(ls); n > 0 && ls[n-1].kind == "yy" && a.streaming {
			cp := make([]chatLine, len(ls))
			copy(cp, ls)
			cp[n-1].text = ""
			a.lines.Set(cp)
		}
	case remoteclient.EventToolCall:
		text := strings.TrimSpace(stripANSI(ev.Lead + " " + ev.Strong + " " + ev.Tail))
		if text == "" {
			text = stripANSI(ev.Tool)
		}
		a.streaming = false
		if ev.CallID != "" && a.updateToolLine(ev.CallID, func(ln *chatLine) {
			ln.text = "· " + text
			ln.done = false
			ln.result = ""
		}) {
			return
		}
		a.appendLine(chatLine{kind: "tool", text: "· " + text, callID: ev.CallID})
	case remoteclient.EventToolEnd:
		a.updateToolLine(ev.CallID, func(ln *chatLine) {
			ln.done = true
			if strings.HasPrefix(ln.text, "· ") {
				ln.text = "✓ " + strings.TrimPrefix(ln.text, "· ")
			}
		})
	case remoteclient.EventToolResult:
		a.updateToolLine(ev.CallID, func(ln *chatLine) {
			ln.result = clipText(stripANSI(ev.Text), 160)
		})
	case remoteclient.EventArtifact:
		a.appendArtifact(ev)
	case remoteclient.EventApprovalRequest:
		a.apSending.Set(false)
		a.ap.Set(&approvalView{ID: ev.ApprovalID, Tool: ev.Tool, Summary: ev.Summary, Impact: ev.Impact, ExpiresIn: ev.ExpiresIn})
		body := ev.Summary
		if body == "" {
			body = ev.Impact
		}
		if body == "" {
			body = "yy 请求执行 " + ev.Tool
		}
		a.notify("approval", "yy 等待审批："+ev.Tool, clipText(body, 120), a.sessionID.Peek())
	case remoteclient.EventApprovalAnswer:
		if cur := a.ap.Peek(); cur != nil && cur.ID == ev.ApprovalID {
			a.ap.Set(nil)
		}
	case remoteclient.EventAskUser:
		a.askSending.Set(false)
		a.askPicked.Set(nil)
		a.askCustom.Set("")
		a.ask.Set(&askView{ID: ev.AskID, Question: ev.Question, Options: ev.Options, Multi: ev.Multi})
		a.notify("approval", "yy 在等你回答", clipText(ev.Question, 120), a.sessionID.Peek())
	case remoteclient.EventAskUserAnswer:
		if cur := a.ask.Peek(); cur != nil && cur.ID == ev.AskID {
			a.ask.Set(nil)
		}
	case remoteclient.EventStatus:
		txt := strings.TrimSpace(ev.Text)
		if txt == "" {
			switch ev.Phase {
			case "queued":
				txt = "排队中：等当前任务结束后开始…"
			case "running":
				txt = "yy 正在处理…"
			case "thinking":
				txt = "yy 正在思考…"
			case "tool":
				txt = "yy 正在运行工具…"
			case "retrying":
				txt = "模型请求失败，正在重试…"
			}
		}
		if txt != "" {
			a.status.Set(txt)
		}
	case remoteclient.EventError:
		a.handleTurnError(ev)
	case remoteclient.EventTurnDone:
		lastYY := ""
		ls := a.lines.Peek()
		for i := len(ls) - 1; i >= 0; i-- {
			if ls[i].kind == "yy" {
				if t := shown.StripFollowUps(ls[i].text); strings.TrimSpace(t) != "" {
					lastYY = t
					break
				}
			}
		}
		a.streaming = false
		a.turnText = ""
		a.setTurnBusy(false)
		if ev.Canceled {
			a.status.Set("已停止本轮")
		} else {
			a.status.Set("")
		}
		a.ap.Set(nil)
		a.ask.Set(nil)
		a.pendingUserEcho = ""
		if !a.turnErrored && !ev.Canceled {
			body := clipText(lastYY, 100)
			if body == "" {
				body = "任务已完成"
			}
			a.notify("done", "yy 任务完成", body, a.sessionID.Peek())
		}
		a.turnErrored = false
	}
}

// applyTurnText applies a text_delta event. The runtime sends the turn's
// whole reply text so far on every update, accumulated across the turn's
// tool steps, so the phone keeps the text it has already shown and shows
// only the new part: text written before a tool call stays above that tool
// line, and the next step's text goes after it, in the order it was written.
func (a *app) applyTurnText(text string) {
	prev := a.turnText
	ls := a.lines.Peek()
	n := len(ls)
	lastIsYY := n > 0 && ls[n-1].kind == "yy"
	live := lastIsYY && a.streaming
	setLast := func(s string) {
		cp := make([]chatLine, n)
		copy(cp, ls)
		cp[n-1].text = s
		a.lines.Set(cp)
	}
	appendNew := func(s string) {
		a.streaming = true
		a.appendLine(chatLine{kind: "yy", text: s})
	}
	if prev != "" && strings.HasPrefix(text, prev) {
		delta := text[len(prev):]
		a.turnText = text
		if delta == "" {
			return
		}
		if live {
			setLast(ls[n-1].text + delta)
		} else {
			appendNew(delta)
		}
		return
	}
	if prev != "" && strings.HasPrefix(prev, text) {
		// A shorter copy of what this turn already showed is stale.
		return
	}
	a.turnText = text
	if text == "" {
		return
	}
	if live {
		setLast(text)
		return
	}
	if lastIsYY && ls[n-1].text == text {
		// A transcript reload already put this reply on screen.
		return
	}
	appendNew(text)
}

// handleTurnError shows a turn error in the chat and as a dialog that offers
// what can be done about it (retry, switch model).
func (a *app) handleTurnError(ev remoteclient.Event) {
	msg := strings.TrimSpace(stripANSI(ev.Err))
	if msg == "" {
		msg = "未知错误"
	}
	kind, retry, canSwitch := classifyTurnError(msg, ev.Code, ev.Retryable)
	a.turnErrored = true
	a.streaming = false
	a.turnText = ""
	a.setTurnBusy(false)
	a.appendLine(chatLine{kind: "error", text: "错误：" + msg})
	title, body := "yy 出错", msg
	switch kind {
	case "quota":
		title = "模型额度不足"
		body = msg + "\n\n当前模型的额度或计费受限，重试通常无效；可以切换到其他已配置的模型。"
	case "rate_limit":
		title = "模型请求被限流（429）"
		body = msg + "\n\n可以稍后点「重试上一条」，或切换到其他模型。"
	case "transient":
		title = "模型请求失败（可重试）"
		body = msg + "\n\n可以点「重试上一条」。"
	case "interrupt":
		title = "任务已中断"
		body = msg + "\n\n可以点「重试上一条」重新发送。"
	}
	var actions []errAction
	if canSwitch {
		actions = append(actions, errAction{Label: "切换模型", Fn: a.openModelPicker})
	}
	if retry {
		actions = append(actions, errAction{Label: "重试上一条", Fn: a.retryLast})
	}
	actions = append(actions, errAction{Label: "知道了"})
	a.status.Set(title)
	a.showErr(title, body, actions...)
	a.notify("error", "yy："+title, clipText(msg, 120), a.sessionID.Peek())
}

// updateToolLine finds the newest tool line for callID and updates a copy of
// it.
func (a *app) updateToolLine(callID string, fn func(*chatLine)) bool {
	ls := a.lines.Peek()
	for i := len(ls) - 1; i >= 0; i-- {
		if ls[i].kind != "tool" {
			continue
		}
		if callID != "" && ls[i].callID != callID {
			continue
		}
		cp := make([]chatLine, len(ls))
		copy(cp, ls)
		fn(&cp[i])
		a.lines.Set(cp)
		return true
	}
	return false
}

// appendArtifact adds an artifact card for a file a tool wrote or edited,
// skipping an exact repeat of the card just before it.
func (a *app) appendArtifact(ev remoteclient.Event) {
	name := ev.Name
	if name == "" {
		name = ev.Path
	}
	ls := a.lines.Peek()
	if n := len(ls); n > 0 {
		last := ls[n-1]
		if last.kind == "artifact" && last.path == ev.Path && last.action == ev.Action && last.size == ev.Size {
			return
		}
	}
	a.appendLine(chatLine{kind: "artifact", text: name, path: ev.Path, name: name, action: ev.Action, size: ev.Size, preview: stripANSI(ev.Preview)})
}
