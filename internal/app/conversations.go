package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/transcript"
)

// conversation is one chat: what it holds, the agent's session for it, and
// what runs in it, so that opening another one leaves this one as it was.
type conversation struct {
	id int
	// sid names the chat's transcript folder under the sessions directory.
	sid string
	// proj is the project the chat belongs to, 0 for none.
	proj int
	// pinned keeps the chat above the others in its list.
	pinned bool
	title  *ui.Signal[string]
	turns  []*turn
	// store is the chat's transcript, made when its first message is sent.
	store *transcript.Store
	// lock is this process's exclusive lock on the chat's folder, held while
	// the chat is on show or running; storeErr says why it could not be
	// opened.
	lock     *session.Lock
	storeErr error
	// hydrated is whether the chat's turns were loaded from its transcript.
	hydrated bool
	// worktree is the git worktree this chat works in (empty: its project
	// folder or the default workspace), the branch yy made for it and the
	// base it was created from.
	worktree       string
	worktreeBranch string
	worktreeBase   string
	// pendingWorktree is the worktree a new chat will create when its
	// first message is sent (nil: the chat works in its project folder).
	// It is kept in memory only: a chat never sent stays local after a
	// restart.
	pendingWorktree *pendingWorktree
	// side marks a side chat: a read-only, throwaway chat opened beside a
	// main chat with a brief of it, hidden from the chat lists and deleted
	// when it closes (never restored); sideParent is its main chat's id.
	side       bool
	sideParent int
	busy       bool
	// running is busy as a signal the sidebar reads: a chat whose turn is in
	// flight shows a spinner in the list, whichever chat is on show.
	running *ui.Signal[bool]
	// finished is set once a turn of the chat has ended, so its row shows a
	// done mark; a restored chat with turns on disk starts finished.
	finished *ui.Signal[bool]
	// deleted is set when the person deletes a chat whose run is still in
	// flight: the run is cancelled and removeConversation waits for done.
	deleted bool
	began   time.Time
	// queue holds the messages typed while this chat's run was in flight:
	// they wait in the session's injection queue for the next model call.
	queue []queuedMsg
	// draft is the unsent text of the composer while another chat is on
	// show: switching chats keeps each one's draft and puts it back.
	draft string
	// pendingModel is a model switch asked for while this chat's run was in
	// flight: the running turn and its approvals stay on the old model and
	// the switch applies once no run is left (G-09).
	pendingModel string
}

// newSessionID names a chat's transcript folder: unique across runs and chats.
func newSessionID(seq int) string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), seq)
}

// newConversation makes a chat and puts it at the top of the list, in the
// project on show.
func (a *app) newConversation() *conversation {
	return a.newConversationIn(a.projID.Peek())
}

// newConversationIn makes a chat in the given project (0 for none) and puts
// it at the top of the list; a scheduled prompt makes its chat here while
// another one is on show.
func (a *app) newConversationIn(proj int) *conversation {
	a.convSeq++
	c := &conversation{
		id:       a.convSeq,
		sid:      newSessionID(a.convSeq),
		proj:     proj,
		title:    ui.NewSignal("New chat"),
		began:    time.Now(),
		running:  ui.NewSignal(false),
		finished: ui.NewSignal(false),
	}
	a.convs.Update(func(cs []*conversation) []*conversation {
		return append([]*conversation{c}, cs...)
	})
	a.refreshChats()
	return c
}

// openConversation shows c in the window, keeping what the one before it held.
// Unsaved edits in the editor are confirmed first: switching chats leaves the
// tabs open, and the person is asked before their unsaved text is dropped.
func (a *app) openConversation(c *conversation) {
	if c == nil || c == a.cur {
		a.openConversationNow(c)
		return
	}
	if dirty := a.dirtyDocs(); len(dirty) > 0 {
		a.askDiscardDocs(dirty, func() { a.openConversationNow(c) })
		return
	}
	a.openConversationNow(c)
}

// openConversationNow is openConversation without the unsaved-edit check:
// the confirm's own callback and the internal switches (a deleted chat, the
// first chat at startup) go straight through.
func (a *app) openConversationNow(c *conversation) {
	if c == nil {
		return
	}
	if c == a.cur {
		// The chat is on show already: clicking it in the list only brings
		// the window back to its project when it wandered into another one.
		if a.projID.Peek() != c.proj {
			a.projID.Set(c.proj)
			a.refreshChats()
			a.followProject()
		}
		return
	}
	// The terminals of the chat left behind go with it: their folder and
	// their shell belonged to that chat.
	a.closeAllTerminals()
	if a.cur != nil {
		a.cur.turns = a.turns.Peek()
		a.cur.busy = a.busy.Peek()
		a.cur.draft = a.draft.Peek()
	}
	a.hydrate(c)
	a.cur = c
	a.active.Set(c.id)
	// The composer shows the new chat's own unsent text: a draft typed in
	// the chat left behind stays with it and comes back on return.
	a.draft.Set(c.draft)
	a.inputHist.reset()
	// A preview left open from the chat before is no longer that chat's: a
	// message its page sends is refused until this chat opens it again.
	a.previewMu.Lock()
	a.previewID = ""
	a.previewMu.Unlock()
	a.syncWorktreePending()
	// The Diff tab starts on the new chat's own changes: a git source
	// picked in the chat left behind does not carry over.
	a.resetDiffSource()
	a.refreshTodos()
	// The chat left behind is not on show any more: its lock is let go so
	// another yy process (`yy -c`) can continue it, unless it is still
	// running in the background.
	a.releaseInactiveLocks()
	// The Diff tab follows the chat on show: its own kept changes.
	a.refreshDiff()
	// The window is in the chat's project now: its chats in the list, its
	// folder in the explorer.
	if a.projID.Peek() != c.proj {
		a.projID.Set(c.proj)
		a.refreshChats()
	}
	// A project's chat opens with its project unfolded, so the row is in
	// sight in the list.
	if c.proj != 0 {
		if p := a.projectByID(c.proj); p != nil {
			p.open.Set(true)
			a.projectsOpen.Set(true)
		}
	}
	a.turns.Set(c.turns)
	a.busy.Set(c.busy)
	a.queued.Set(cloneQueue(c.queue))
	a.refreshDeadLetters()
	a.pinned = true
	a.now.Set(time.Now())
	a.followProject()
	if a.c != nil {
		// The list lays the new messages out before it can show their end.
		a.c.After(20*time.Millisecond, a.pinToEnd)
	}
}

// newChat starts a conversation, leaving the one before it in the list.
func (a *app) newChat() {
	// The window keeps one blank chat alive so the composer always has a
	// conversation to write into. Starting another on top of it is how two
	// "New chat" rows end up side by side - reuse the blank one instead,
	// moving it into the project now on show.
	if c := a.cur; c != nil && !c.busy && len(a.turns.Peek()) == 0 && c.title.Peek() == "New chat" {
		if c.proj != a.projID.Peek() {
			c.proj = a.projID.Peek()
			a.refreshChats()
			a.persistMeta(c)
		}
		a.active.Set(c.id)
		a.draft.Set("")
		c.draft = ""
		c.pendingWorktree = nil
		a.syncWorktreePending()
		return
	}
	if dirty := a.dirtyDocs(); len(dirty) > 0 {
		a.askDiscardDocs(dirty, a.newChatNow)
		return
	}
	a.newChatNow()
}

// newChatNow starts a new chat without asking about unsaved editor tabs.
func (a *app) newChatNow() {
	c := a.newConversation()
	a.openConversationNow(c)
	a.draft.Set("")
}

// conversationOf finds the chat a turn is in.
func (a *app) conversationOf(t *turn) *conversation {
	for _, c := range a.convs.Peek() {
		if c.id == t.conv {
			return c
		}
	}
	return nil
}

// conversationByID finds a chat.
func (a *app) conversationByID(id int) *conversation {
	for _, c := range a.convs.Peek() {
		if c.id == id {
			return c
		}
	}
	return nil
}

// nameConversation gives a chat its name, from its first question.
func nameConversation(c *conversation, question string) {
	if c.title.Peek() != "New chat" {
		return
	}
	title := strings.Join(strings.Fields(question), " ")
	if r := []rune(title); len(r) > 42 {
		title = strings.TrimSpace(string(r[:42])) + "…"
	}
	c.title.Set(title)
}

// renameConversation opens the dialog that names a chat.
func (a *app) renameConversation(c *conversation) {
	if c == nil {
		return
	}
	a.convRenameFor = c
	a.convRenameText.Set(c.title.Peek())
	a.convRenameOpen.Set(true)
}

// saveConvRename keeps the name the dialog holds.
func (a *app) saveConvRename() {
	c := a.convRenameFor
	a.convRenameOpen.Set(false)
	if c == nil {
		return
	}
	name := strings.TrimSpace(a.convRenameText.Peek())
	if name == "" || name == c.title.Peek() {
		return
	}
	c.title.Set(name)
	a.persistMeta(c)
	if c.store != nil && c.lock != nil {
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "rename", Text: name})
	}
}

// pinConversation moves a chat above the unpinned ones, or puts it back.
func (a *app) pinConversation(c *conversation) {
	if c == nil {
		return
	}
	c.pinned = !c.pinned
	a.refreshChats()
	a.persistMeta(c)
	if c.store != nil && c.lock != nil {
		kind := "unpin"
		if c.pinned {
			kind = "pin"
		}
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: kind})
	}
}

// deleteConversation takes a chat away, opening another one if it was the
// chat on show. A chat with a run in flight is cancelled first: the window
// leaves it at once, and the folder and row are removed by done once the
// turn has ended, so nothing deletes the store under the running turn. The
// run count is decremented in done alone.
func (a *app) deleteConversation(c *conversation) {
	if c == nil || c.deleted {
		return
	}
	if c.busy {
		c.deleted = true
		a.cancelRun(c.id)
		if a.cur == c {
			a.leaveDeletedChat(c)
		}
		a.refreshChats()
		return
	}
	a.removeConversation(c)
}

// finishDeleted removes a chat whose run was cancelled by a delete, now that
// the turn has ended. It reports whether the chat was deleted.
func (a *app) finishDeleted(c *conversation) bool {
	if c == nil || !c.deleted {
		return false
	}
	a.removeConversation(c)
	return true
}

// leaveDeletedChat moves the window off a chat whose delete is waiting for
// its cancelled run to end, opening another chat the way a delete does.
func (a *app) leaveDeletedChat(c *conversation) {
	a.closeAllTerminals()
	a.cur = nil
	a.active.Set(0)
	var next *conversation
	if best := a.latestChat(c.proj); best != nil && best != c {
		next = best
	}
	if next == nil {
		for _, x := range a.convs.Peek() {
			if x != c && !x.side {
				next = x
				break
			}
		}
	}
	if next != nil {
		a.openConversationNow(next)
		return
	}
	a.projID.Set(0)
	a.newChatNow()
}

// isRunning reports whether a turn is in flight in the chat; the sidebar
// reads it for the running mark.
func (c *conversation) isRunning() bool {
	return c != nil && c.running != nil && c.running.Get()
}

// endTurnOf clears the running state of the chat a turn belongs to and
// returns that chat.
func (a *app) endTurnOf(t *turn) *conversation {
	c := a.conversationOf(t)
	if c != nil {
		c.busy = false
		a.clearCancel(c.id)
		if c.running != nil {
			c.running.Set(false)
		}
		if c.finished != nil {
			c.finished.Set(true)
		}
	}
	return c
}

// removeConversation takes the chat's folder, worktree and row away and
// opens another chat if it was the one on show.
func (a *app) removeConversation(c *conversation) {
	// Side chats opened beside this chat go with it.
	var sides []*conversation
	for _, x := range a.convs.Peek() {
		if x.side && x.sideParent == c.id {
			sides = append(sides, x)
		}
	}
	for _, x := range sides {
		if a.cur == x {
			a.openConversationNow(c)
		}
		if x.busy {
			a.cancelRun(x.id)
		}
		a.removeSide(x)
	}
	// A remote prompt waiting for this chat to finish will not run.
	a.dropQueuedRemote(c)
	// Background commands the chat started stop with it; their output files
	// go with its folder.
	a.dropTasksOfChat(c.id)
	// The chat's memory and its transcript folder go with it: to the trash
	// folder, or removed outright when the config says so.
	if sess := a.model.forgetSession(c.id); sess != nil && a.history != nil {
		a.history.Unbind(sess)
	}
	// A chat that worked in its own git worktree takes the worktree (and
	// the branch yy made) with it only when nothing would be lost: a branch
	// with unmerged commits, uncommitted changes, or a state git cannot
	// check is kept for the person to merge or remove by hand. A folder that
	// is not this chat's own worktree folder goes through removeWorktree,
	// which refuses it and forgets the fields without touching the folder.
	if c.worktree != "" {
		if !validWorktreeDir(c.sid, c.worktree) {
			if err := a.removeWorktree(c); err != nil {
				applog.Printf("worktree of chat %s not fully removed: %v", c.sid, err)
			}
		} else if msg, blocked := a.worktreeOffBlock(c); blocked {
			applog.Printf("chat %s deleted: kept worktree %s (branch %s): %s", c.sid, c.worktree, c.worktreeBranch, msg)
			keptDir, keptBranch := c.worktree, c.worktreeBranch
			a.post(func() {
				if a.c != nil {
					a.c.Toast(fmt.Sprintf(tr("Deleted the chat but kept its worktree %s (branch %s): %s",
						"已删除聊天，但保留了它的工作树 %s（分支 %s）：%s"), keptDir, keptBranch, msg))
				}
			})
		} else if err := a.removeWorktree(c); err != nil {
			applog.Printf("worktree of chat %s not fully removed: %v", c.sid, err)
		}
	}
	// The folder lock is let go first: on Windows an open handle inside the
	// folder would keep it from being moved to the trash or removed.
	closeStore(c)
	if c.sid != "" {
		removeScriptStore(c.sid)
		if err := session.Delete(a.sessionRoot(), c.sid, a.cfg.trashSessions()); err != nil {
			if dir, derr := transcript.SessionDir(c.sid); derr == nil {
				_ = transcript.Remove(dir)
			}
		}
	}
	proj := c.proj
	wasCurrent := a.cur == c
	if wasCurrent {
		a.closeAllTerminals()
	}
	a.convs.Update(func(cs []*conversation) []*conversation {
		out := make([]*conversation, 0, len(cs))
		for _, x := range cs {
			if x != c {
				out = append(out, x)
			}
		}
		return out
	})
	if wasCurrent {
		a.cur = nil
		a.active.Set(0)
		// Stay in the chat's project if one of its other chats is left;
		// otherwise fall back to the newest chat anywhere. Only when no
		// chat is left at all is a fresh one made - and that one must not
		// reappear in the project just emptied, or the delete looks undone.
		next := a.latestChat(proj)
		if next == nil {
			for _, x := range a.convs.Peek() {
				if !x.side {
					next = x
					break
				}
			}
		}
		if next != nil {
			a.openConversationNow(next)
		} else {
			a.projID.Set(0)
			a.newChatNow()
		}
	}
	a.refreshChats()
	if a.c != nil {
		a.c.Toast(tr("Deleted chat", "已删除聊天"))
	}
}
