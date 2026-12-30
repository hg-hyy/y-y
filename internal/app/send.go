package app

import (
	"context"
	"strings"
)

// send sends what the composer holds, and starts the agent on it. A line that
// starts with "/" is a command for yy itself and never reaches the model. The
// first message in an untrusted folder asks whether to trust it first.
func (a *app) send() {
	text := strings.TrimSpace(a.draft.Peek())
	// A folded long paste is always message text, never a command: check the
	// background-command hold before taking it out of the composer, so a
	// held-back send leaves the draft and the folded paste as they were.
	foldedPaste := false
	for _, at := range a.atts.Peek() {
		if at.isText() {
			foldedPaste = true
			break
		}
	}
	if foldedPaste {
		if msg := a.pendingSendBlock(a.cur); msg != "" {
			a.toast(msg)
			return
		}
	}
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
	if msg := a.pendingSendBlock(a.cur); msg != "" {
		// A background /compact or /memory tidy started in this chat is
		// rewriting state a new turn would write into. The draft and
		// attachments stay in the composer for when it finishes; other chats
		// are not held back.
		a.toast(msg)
		return
	}
	if a.busy.Peek() {
		// A message sent during a run waits in the queue card and becomes a
		// new turn once the run ends; only a message picked as a steer in
		// the card joins the run in flight.
		a.draft.Set("")
		a.enqueueNext(a.cur, text, a.takeAtts())
		// The button flips to stop as the field clears; a click within the
		// cooldown is ignored so a double click on send does not stop the run.
		a.muteStop(stopClickCooldown)
		return
	}
	// A new worktree picked at the composer is created in the background
	// here, when the first message is sent: the message goes out once it
	// lands, and on failure the draft, the attachments and the choice stay
	// (or the draft comes back when the field is still empty), so the base
	// or the branch name can be changed and sent again.
	if c := a.cur; c != nil && c.pendingWorktree != nil && c.worktree == "" {
		if c.wtBusy {
			a.toast(worktreeBusyText())
			return
		}
		atts := a.takeAtts()
		a.draft.Set("")
		a.createPendingWorktree(c, func(errText string) {
			if errText != "" {
				if a.cur == c {
					if strings.TrimSpace(a.draft.Peek()) == "" {
						a.draft.Set(text)
					}
					if len(atts) > 0 {
						a.atts.Update(func(cur []*attachment) []*attachment {
							return append(append([]*attachment(nil), atts...), cur...)
						})
					}
				}
				a.toast(errText)
				return
			}
			if p := a.projectByID(c.proj); p != nil && !p.trustAsked {
				a.askTrust(p, text)
				return
			}
			a.beginSendWith(c, text, atts)
		})
		return
	}
	a.draft.Set("")
	if p := a.projectByID(a.cur.proj); p != nil && !p.trustAsked {
		a.askTrust(p, text)
		return
	}
	a.beginSend(text)
}

// pendingSendBlock returns the toast for a message held back while a
// background /compact or /memory tidy started in c is still running, or ""
// when none is. /compact rewrites the transcript a new turn would append to;
// /memory tidy replaces the notes a turn could write. A background task only
// holds back the chat that started it: other chats keep working.
func (a *app) pendingSendBlock(c *conversation) string {
	if c == nil {
		return ""
	}
	if c.compactPending.Load() {
		return tr("Context compaction is still running: wait for it to finish.", "上下文压缩仍在进行：请等待完成。")
	}
	if c.memoryTidyPending.Load() {
		return tr("Memory tidying is still running: wait for it to finish.", "正在整理记忆：请等待完成。")
	}
	return ""
}

// beginSend starts the agent on the message in the chat on show: the chat's
// turns, its transcript and the run itself.
func (a *app) beginSend(text string) {
	a.beginSendIn(a.cur, text)
}

// beginSendIn starts the agent on the message in c with what the composer
// holds for it. A chat other than the one on show runs in the background, as
// a scheduled prompt does.
func (a *app) beginSendIn(c *conversation, text string) {
	if c == nil {
		return
	}
	var atts []*attachment
	if c == a.cur {
		atts = a.takeAtts()
	}
	a.beginSendWith(c, text, atts)
}

// beginSendWith starts the agent on text with its attachments in c: the
// chat's turns, its transcript and the run itself. A queued message brings
// its own attachments; one typed into the composer takes the composer's.
func (a *app) beginSendWith(c *conversation, text string, atts []*attachment) {
	if c == nil {
		return
	}
	if msg := a.pendingSendBlock(c); msg != "" {
		// A turn in c would append to the transcript a background /compact is
		// replacing or write memory notes a tidy is replacing; other chats
		// are not held back.
		a.toast(msg)
		return
	}
	// A new message takes the composer back from a /search results panel.
	a.closeSearchPanel()
	// The chat is active again: write any finished turn still waiting for
	// its idle window now, before this message becomes the new task.
	a.flushAutoWorklog(c.id)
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
	reply.owner = mine
	prompt := a.firstPrompt(c, store, expandFileAtts(a.expandAtRefs(text), atts))
	// A chat phones follow also sees this local turn: its prompt, running
	// status, streaming text, tool calls, artifacts and end.
	pub := a.startLocalTurn(c, reply, text)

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
			if pub != nil {
				pub.Publish(remoteErrorEvent(err))
			}
		}
	}()
}
