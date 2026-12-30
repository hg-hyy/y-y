// Deleting a chat: taking its transcript folder, worktree and row away,
// letting a run in flight stop first, and keeping the files the chat wrote
// in its own working folder.
package app

import (
	"fmt"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/transcript"
)

// deleteConversation takes a chat away, opening another one if it was the
// chat on show. A chat with a run in flight is cancelled first: the window
// leaves it at once, and the folder and row are removed by done once the
// turn has ended, so nothing deletes the store under the running turn. The
// run count is decremented in done alone.
func (a *app) deleteConversation(c *conversation) {
	if c == nil || c.deleted {
		return
	}
	if c.wtBusy {
		a.toast(worktreeBusyText())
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
	// A remote prompt waiting for this chat to finish will not run, and the
	// messages queued for it go with it.
	a.dropQueuedRemote(c)
	a.clearQueue(c)
	// Background commands the chat started stop with it; their output files
	// go with its folder.
	a.dropTasksOfChat(c.id)
	// A background read of the chat's transcript is stale now: its result
	// is dropped and the lock it took is released when it lands.
	c.hydSeq++
	// The chat's memory and its transcript folder go with it: to the trash
	// folder, or removed outright when the config says so.
	a.forgetChatSession(c.id)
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
	// The chat's own working folder goes when it is empty; files the chat
	// wrote are kept, never deleted with the chat.
	keptWorkspace := a.releaseChatWorkspace(c)
	if keptWorkspace != "" {
		applog.Printf("chat %s deleted: kept its working folder %s", c.sid, keptWorkspace)
	}
	if c.sid != "" {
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
	a.updateConvs(func(cs []*conversation) []*conversation {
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
		if keptWorkspace != "" {
			a.c.Toast(fmt.Sprintf(tr("Deleted the chat; its files are kept in %s", "已删除聊天，聊天产生的文件保留在 %s"), keptWorkspace))
		} else {
			a.c.Toast(tr("Deleted chat", "已删除聊天"))
		}
	}
}
