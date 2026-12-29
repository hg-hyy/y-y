// Sessions: the chats kept on disk under the sessions folder. This file
// brings them back at startup, rebuilds their turns for the window, writes
// their place and state into meta.json, and runs the chat commands that move
// between sessions or take a turn back.
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
	"yy/internal/workspacelock"
)

// sessionRoot is the folder the chats' transcripts live in.
func (a *app) sessionRoot() string {
	if root, err := session.RootDir(); err == nil && root != "" {
		return root
	}
	return filepath.Join(os.TempDir(), "yy", "sessions")
}

// projectByPath finds the project of a folder, ignoring case and trailing
// separators.
func (a *app) projectByPath(path string) *project {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	path = filepath.Clean(path)
	for _, p := range a.projects.Peek() {
		if p.path != "" && strings.EqualFold(filepath.Clean(p.path), path) {
			return p
		}
	}
	return nil
}

// restoreSessions brings the chats kept on disk back into the list: every
// session folder becomes a chat in its project, newest first. A transcript a
// crash left with an unanswered tool call is repaired before it is used.
func (a *app) restoreSessions() {
	root := a.sessionRoot()
	// Per-chat folders in the old .yy\workspaces folder move to .yy\chatspace
	// before their chats come back.
	migrateLegacyWorkspaces(root)
	infos, err := session.List(root)
	if err != nil || len(infos) == 0 {
		return
	}
	restored := make([]*conversation, 0, len(infos))
	for _, info := range infos {
		if info.Meta.Side {
			// A side chat is ephemeral: it is never restored, and a folder
			// left behind by a crash or a killed yy is removed here.
			_ = transcript.Remove(info.Dir)
			continue
		}
		if changed, err := session.Repair(info.Dir); err == nil && changed {
			_ = session.AppendEvent(info.Dir, session.Event{Type: "repair", Text: "an unanswered tool call was repaired"})
		}
		title := info.Meta.Title
		if title == "" {
			title = "New chat"
		}
		began := info.Meta.CreatedAt
		if began.IsZero() {
			began = info.Meta.UpdatedAt
		}
		if began.IsZero() {
			began = time.Now()
		}
		proj := 0
		if p := a.projectByPath(info.Meta.ProjectPath); p != nil {
			proj = p.id
		}
		a.convSeq++
		convID := a.convSeq
		restored = append(restored, &conversation{
			id:             convID,
			sid:            info.ID,
			proj:           proj,
			wsDir:          restoredWorkspaceDir(info.ID, info.Meta.Cwd),
			pinned:         info.Meta.Pinned,
			title:          ui.NewSignal(title),
			began:          began,
			worktree:       restoredWorktreeDir(info.ID, info.Meta.Worktree),
			worktreeBranch: restoredWorktreeBranch(info.ID, info.Meta.Worktree, info.Meta.WorktreeBranch),
			worktreeBase:   restoredWorktreeBranch(info.ID, info.Meta.Worktree, info.Meta.WorktreeBase),
			running:        ui.NewSignal(false),
			finished:       ui.NewSignal(info.Meta.Turn > 0),
			modelID:        info.Meta.ModelID,
			meta:           info.Meta,
			hasMeta:        true,
		})
		// Background commands do not outlive yy: a task still saved as
		// running was cut off by the restart, so it comes back interrupted.
		a.restoreTasks(info.Dir, info.ID, convID)
	}
	a.convs.Set(restored)
	// The sidebar lists read the chats signal: wake it so the restored chats
	// show in CHATS and under their projects as soon as the window opens.
	a.refreshChats()
}

// hasTranscript reports whether the chat has a transcript.json on disk.
func (a *app) hasTranscript(c *conversation) bool {
	if c == nil || c.sid == "" {
		return false
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "transcript.json"))
	return err == nil
}

// fillMeta writes the chat's name, project, model and trust into a meta.
func (a *app) fillMeta(c *conversation, m *transcript.Meta) {
	if c == nil || m == nil {
		return
	}
	if c.title != nil {
		m.Title = c.title.Peek()
	}
	m.ProjectPath = ""
	m.Cwd = a.workDir(c)
	m.Trusted = true
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		m.ProjectPath = p.path
		m.Trusted = p.trusted
	}
	m.Pinned = c.pinned
	m.Worktree = c.worktree
	m.WorktreeBranch = c.worktreeBranch
	m.WorktreeBase = c.worktreeBase
	m.Side = c.side
	m.Provider = "openai"
	cfg := a.chatConfig(c)
	m.Model = cfg.Model
	m.ModelID = cfg.ActiveModel
	if m.CreatedAt.IsZero() {
		m.CreatedAt = c.began
	}
	if m.UpdatedAt.IsZero() {
		m.UpdatedAt = time.Now()
	}
}

// lastActive is when a chat last changed: its transcript's update time, or
// when it began if it has none. It goes through convMeta, which serves the
// meta kept on the chat (from its open store or the copy restored or written
// here) and reads meta.json only once for a chat that has none yet: the
// sidebar orders a chat list on every refresh and every render, and reading
// and verifying one meta.json per chat per refresh froze the window for
// hundreds of milliseconds with a few hundred chats.
func (a *app) lastActive(c *conversation) time.Time {
	if c == nil {
		return time.Time{}
	}
	if m, ok := a.convMeta(c); ok && !m.UpdatedAt.IsZero() {
		return m.UpdatedAt
	}
	return c.began
}

// clearChat empties the chat on show: its transcript, its turns and the
// agent's memory of it.
func (a *app) clearChat() {
	c := a.cur
	if c == nil {
		return
	}
	if c.busy {
		a.notice("/clear", tr("Stop the run first: /clear works on a chat at rest.", "请先停止正在运行的任务：/clear 只能用于空闲的聊天。"))
		return
	}
	if c.compactPending.Load() {
		a.notice("/clear", tr("A compaction is running on this chat: wait for it to finish before clearing it.", "此聊天正在压缩上下文：请等待完成后再清空。"))
		return
	}
	a.forgetChatSession(c.id)
	if st := a.ensureStore(c); st != nil {
		st.Reset()
		st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
		_ = session.AppendEvent(st.Dir(), session.Event{Type: "clear"})
	}
	c.turns = nil
	c.hydrated = true
	a.turns.Set(nil)
	a.refreshTodos()
	a.notice("/clear", tr("Cleared this chat: its transcript and history start again.", "已清空当前聊天：记录与历史将重新开始。"))
}

// resumeCommand switches to another chat: the most recently active one other
// than the chat on show when no argument is given, or the chat whose id or
// name matches the argument.
func (a *app) resumeCommand(arg string) {
	arg = strings.TrimSpace(arg)
	arg = strings.Trim(arg, `"`)
	var target *conversation
	if arg == "" {
		var latest time.Time
		for _, c := range a.convs.Peek() {
			if c == a.cur || c.side || !a.hasTranscript(c) {
				continue
			}
			at := a.lastActive(c)
			if target == nil || at.After(latest) {
				target, latest = c, at
			}
		}
		if target == nil {
			a.notice("/resume", tr("No other chat to resume.", "没有其他可恢复的聊天。"))
			return
		}
	} else {
		low := strings.ToLower(arg)
		for _, c := range a.convs.Peek() {
			if c.side {
				continue
			}
			if c.sid == arg || strings.HasPrefix(strings.ToLower(c.sid), low) ||
				strings.Contains(strings.ToLower(c.title.Peek()), low) {
				target = c
				break
			}
		}
		if target == nil {
			a.notice("/resume", fmt.Sprintf(tr("No chat matches %q.", "没有匹配 %q 的聊天。"), arg))
			return
		}
	}
	a.openConversation(target)
}

// forkChat copies the chat on show into a new chat of its own: the copy has
// the same transcript and turns, and changing either afterwards leaves the
// other alone.
func (a *app) forkChat() {
	c := a.cur
	if c == nil {
		return
	}
	if c.side {
		a.notice("/fork", tr("A side chat cannot be forked: copy what you need and close it with /side off.", "侧栏对话不能分叉：复制需要的内容后，用 /side off 关闭即可。"))
		return
	}
	if c.busy {
		a.notice("/fork", tr("Stop the run first: /fork copies a chat at rest.", "请先停止正在运行的任务：/fork 只能复制空闲的聊天。"))
		return
	}
	if !a.hasTranscript(c) {
		a.notice("/fork", tr("Nothing to fork yet: send a message in this chat first.", "暂无可分叉的内容：请先在此聊天中发送一条消息。"))
		return
	}
	a.convSeq++
	info, err := session.Fork(a.sessionRoot(), c.sid, session.NewID(a.convSeq))
	if err != nil {
		a.notice("/fork", tr("Could not fork this chat: ", "无法分叉当前聊天：")+err.Error())
		return
	}
	a.convSeq++
	nc := &conversation{
		id:       a.convSeq,
		sid:      info.ID,
		proj:     c.proj,
		title:    ui.NewSignal(info.Meta.Title),
		began:    time.Now(),
		running:  ui.NewSignal(false),
		finished: ui.NewSignal(info.Meta.Turn > 0),
		modelID:  c.modelID,
		meta:     info.Meta,
		hasMeta:  true,
	}
	a.convs.Update(func(cs []*conversation) []*conversation {
		return append([]*conversation{nc}, cs...)
	})
	a.refreshChats()
	a.openConversation(nc)
	if a.c != nil {
		a.c.Toast(tr("Forked to a new chat", "已分叉到新聊天"))
	}
}

// renameCommand names the chat on show.
func (a *app) renameCommand(arg string) {
	c := a.cur
	if c == nil {
		return
	}
	name := strings.TrimSpace(arg)
	if name == "" {
		a.notice("/rename", tr("Usage: /rename <new name> — names the chat on show.", "用法：/rename <新名称> — 重命名当前显示的聊天。"))
		return
	}
	c.title.Set(name)
	a.persistMeta(c)
	if c.store != nil {
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "rename", Text: name})
	}
	if a.c != nil {
		a.c.Toast(tr("Renamed chat", "已重命名聊天"))
	}
}

// undoFiles takes back the file changes of the chat's newest turn that kept
// copies. A workspace snapshot taken before that turn is restored first, so
// shell changes are taken back too; a turn without one falls back to the file
// copies write_file and edit_file kept.
func (a *app) undoFiles() {
	c := a.cur
	if c == nil {
		return
	}
	if c.busy {
		a.notice("/undo", tr("Stop the run first: /undo restores files between turns.", "请先停止正在运行的任务：/undo 只能在两轮之间恢复文件。"))
		return
	}
	// Another chat in the same folder may be running its tools right now:
	// restoring files under it would fight with that run, so wait for it to
	// finish first.
	root := a.chatRoot(c)
	wsLock, err := workspacelock.Acquire(root)
	if err != nil {
		a.notice("/undo", workspaceLockError(root, err).Error())
		return
	}
	defer func() { _ = wsLock.Release() }()
	h := tools.NewHistory(tools.DefaultHistoryDir())
	turn := 0
	var restored []string
	var removed []string
	var trashDir string
	hunkUndo := false
	currentTurn := 0
	if c.store != nil {
		currentTurn = c.store.MetaCopy().Turn
	}
	// A hunk revert made in the Diff tab after the turn kept its own saved
	// copy: /undo takes back just that revert, leaving the turn's other
	// changes in place. The next /undo then goes to the turn before.
	if e, ok := h.LatestOpen(c.sid); ok && e.Note == "diff undo" {
		if err := h.UndoOne(e.ID, root); err != nil {
			a.notice("/undo", tr("Could not restore the files: ", "无法恢复文件：")+err.Error())
			return
		}
		turn = e.Turn
		restored = []string{e.Path}
		hunkUndo = true
	} else if dir := snapshot.DefaultDir(); dir != "" {
		res, ok, err := snapshot.New(dir).UndoLastFor(c.sid, root, currentTurn)
		if err != nil {
			var refused *snapshot.UndoRefused
			if errors.As(err, &refused) {
				if refused.Other != "" {
					a.notice("/undo", fmt.Sprintf(tr(
						"Undo refused: another chat (%s) ran in this folder after turn %d's snapshot was taken, so restoring it could delete or overwrite that chat's files. Nothing was changed.",
						"已拒绝撤销：另一个聊天（%s）在第 %d 轮快照之后改过这个文件夹，恢复会删除或覆盖它的文件。没有改动任何文件。"),
						refused.Other, refused.Turn)+"\n"+err.Error())
					return
				}
				a.notice("/undo", tr("Undo refused: turn %d has no workspace snapshot, so restoring turn %d would delete files that turn created. Nothing was changed.",
					"已拒绝撤销：第 %d 轮没有工作区快照，恢复第 %d 轮会删除那一轮创建的文件。没有改动任何文件。")+
					"\n"+err.Error())
				return
			}
			a.notice("/undo", tr("Could not restore the files: ", "无法恢复文件：")+err.Error())
			return
		}
		if ok {
			// The snapshot put the workspace back; mark this turn's file
			// copies used so /diff and a later /undo agree.
			if err := h.MarkTurnUndone(c.sid, res.Turn); err != nil {
				applog.Printf("file history not marked undone for turn %d: %v", res.Turn, err)
			}
			turn = res.Turn
			restored = res.Restored
			removed = res.Removed
			trashDir = res.TrashDir
		}
	}
	if turn == 0 {
		res, ok, err := h.UndoLast(c.sid, root)
		if err != nil {
			a.notice("/undo", tr("Could not restore the files: ", "无法恢复文件：")+err.Error())
			return
		}
		if !ok {
			a.notice("/undo", tr("Nothing to undo: this chat has no kept file changes.", "没有可撤销的内容：当前聊天没有保留的文件修改。"))
			return
		}
		turn = res.Turn
		restored = res.Restored
	}
	seen := map[string]bool{}
	names := make([]string, 0, len(restored))
	for _, p := range restored {
		if seen[p] {
			continue
		}
		seen[p] = true
		names = append(names, p)
	}
	msg := fmt.Sprintf(tr("Restored %d file(s) to how they were before turn %d: %s", "已将 %d 个文件恢复到第 %d 轮之前的状态：%s"), len(names), turn, strings.Join(names, ", "))
	if hunkUndo {
		msg = fmt.Sprintf(tr("Undid the hunk revert: restored %s to how it was before the revert.", "已撤销该段的撤销：%s 已恢复到撤销之前的内容。"), strings.Join(names, ", "))
	}
	if len(removed) > 0 {
		msg += fmt.Sprintf(tr("\nMoved %d file(s) the snapshot did not know to the undo trash %s: %s", "\n已将 %d 个快照之外的文件移入撤销回收目录 %s：%s"), len(removed), trashDir, strings.Join(removed, ", "))
	}
	if c.store != nil {
		note := fmt.Sprintf("[harness] the user undid the file changes of turn %d (%s).", turn, strings.Join(names, ", "))
		if hunkUndo {
			note = fmt.Sprintf("[harness] the user undid the hunk revert (%s).", strings.Join(names, ", "))
		}
		if len(removed) > 0 {
			note += fmt.Sprintf(" Moved files the snapshot did not know to %s: %s.", trashDir, strings.Join(removed, ", "))
		}
		c.store.Note(note)
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "undo", Turn: turn, Text: strings.Join(names, ", ")})
	}
	// The Diff tab shows the restored changes marked undone.
	a.refreshDiff()
	// The cards show the file as it stands now and the snapshots that remain,
	// and a preview showing a restored page loads it again.
	a.refreshArtifactVersions(c.id)
	a.reloadOpenPreview()
	a.notice("/undo", msg)
}
