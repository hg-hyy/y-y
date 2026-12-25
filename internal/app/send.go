package app

import (
	"context"
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

// send sends what the composer holds, and starts the agent on it. A line that
// starts with "/" is a command for yy itself and never reaches the model. The
// first message in an untrusted folder asks whether to trust it first.
func (a *app) send() {
	text := strings.TrimSpace(a.draft.Peek())
	// A long paste waits folded in the composer until the message goes out:
	// it joins the text here, so the turn, the transcript and the model see
	// one message. A message carrying folded text is never read as a
	// command, so pasting a log that starts with "/" sends it as it is.
	folded := a.takeFolded()
	if text == "" {
		text = folded
	} else if folded != "" {
		text += "\n\n" + folded
	}
	hasAtts := len(a.atts.Peek()) > 0
	if text == "" && !hasAtts {
		return
	}
	if text != "" {
		a.inputHist.record(text)
	}
	if folded == "" && text != "" && strings.HasPrefix(text, "/") {
		// A command line is not a draft: take it out of the composer before
		// it runs, so a chat left behind by /fork, /review or /resume does
		// not keep the command as its unsent text when it is opened again.
		a.draft.Set("")
	}
	if folded == "" && text != "" && a.command(text) {
		return
	}
	if folded == "" && text != "" {
		if expanded, ok := a.expandCommand(text); ok {
			text = expanded
		} else if fields := strings.Fields(text); len(fields) > 0 && strings.HasPrefix(fields[0], "/") {
			// A /line that is neither a command, a skill nor a custom command
			// stays local: it is never sent to the model.
			a.draft.Set("")
			a.unknownCommand(text)
			return
		}
	}
	if a.busy.Peek() {
		if text != "" {
			a.draft.Set("")
			a.steer(text)
		}
		return
	}
	// A new worktree picked at the composer is created here, when the
	// first message is sent: on failure the draft and the choice stay, so
	// the base or the branch name can be changed and sent again.
	if c := a.cur; c != nil && c.pendingWorktree != nil && c.worktree == "" {
		if err := a.createPendingWorktree(c); err != nil {
			a.toast(err.Error())
			return
		}
	}
	a.draft.Set("")
	if p := a.projectByID(a.cur.proj); p != nil && !p.trustAsked {
		a.askTrust(p, text)
		return
	}
	a.beginSend(text)
}

// steer hands a message to the run in flight: the agent picks it up after
// the model call it is waiting on, so the next call sees it. The message
// shows in the thread as a turn of the user's, and waits in the composer's
// queue list until the agent picks it up.
func (a *app) steer(text string) {
	c := a.cur
	if c == nil {
		return
	}
	sess := a.model.getSession(c.id)
	if sess == nil {
		a.notice(text, tr("The run has not started yet: send the message again in a moment.", "任务还没开始：请稍等片刻再发送这条消息。"))
		return
	}
	if err := sess.EnqueueMessages(message.NewText(text)); err != nil {
		a.notice(text, tr("Could not send this while the run is going: ", "任务进行中，无法发送这条消息：")+err.Error())
		return
	}
	a.ids++
	c.queue = append(c.queue, queuedMsg{id: a.ids, text: text})
	a.queued.Set(cloneQueue(c.queue))
	mine := a.newTurn(true)
	mine.text.Set(text)
	a.pinToEndFor(mine)
}

// beginSend starts the agent on the message in the chat on show: the chat's
// turns, its transcript and the run itself.
func (a *app) beginSend(text string) {
	a.beginSendIn(a.cur, text)
}

// beginSendIn starts the agent on the message in c. A chat other than the one
// on show runs in the background, as a scheduled prompt does.
func (a *app) beginSendIn(c *conversation, text string) {
	if c == nil {
		return
	}
	// A new message takes the composer back from a /search results panel.
	a.closeSearchPanel()
	// The chat is active again: write any finished turn still waiting for
	// its idle window now, before this message becomes the new task.
	a.flushAutoWorklog(c.id)
	var atts []*attachment
	if c == a.cur {
		atts = a.takeAtts()
	}
	if strings.TrimSpace(text) != "" {
		nameConversation(c, text)
	} else if len(atts) > 0 {
		nameConversation(c, attsTitle(atts))
	}
	// A chat without a project gets its own folder here, named after the
	// title its first message just gave it, before the transcript opens.
	a.ensureChatWorkspace(c)
	store := a.ensureStore(c)
	if store == nil {
		a.notice(text, tr("Could not open this chat: ", "无法打开此聊天：")+
			storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。")))
		return
	}
	// The first question names the chat: write it to meta.json now, even
	// when the chat was restored and its store was opened before it had a
	// name, so the name is still there after a restart.
	a.persistMeta(c)
	mine := a.newTurnIn(c, true)
	mine.text.Set(text)
	mine.atts = atts
	if store != nil {
		mine.start = store.Len()
	}
	reply := a.newTurnIn(c, false)
	prompt := a.firstPrompt(c, store, expandFileAtts(a.expandAtRefs(text), atts))

	c.busy = true
	if c.running != nil {
		c.running.Set(true)
	}
	a.running++
	a.startTicker()
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(c.id, cancel)
	if c == a.cur {
		a.busy.Set(true)
		// A send shows the new message even if the thread was scrolled up.
		a.pinned = true
		a.pinToEnd()
	}
	go func() {
		defer cancel()
		// done runs even if the turn panics, so the chat never stays busy
		// and the run count never leaks.
		defer a.done(reply)
		if err := a.runTurn(ctx, reply, prompt, atts); err != nil && ctx.Err() == nil {
			a.fail(reply, err)
		}
	}()
}
