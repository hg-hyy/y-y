// Sessions: the chats kept on disk under the sessions folder. This file
// brings them back at startup, rebuilds their turns for the window, writes
// their place and state into meta.json, and runs the chat commands that move
// between sessions or take a turn back.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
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
	infos, err := session.List(root)
	if err != nil || len(infos) == 0 {
		return
	}
	restored := make([]*conversation, 0, len(infos))
	for _, info := range infos {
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
		restored = append(restored, &conversation{
			id:             a.convSeq,
			sid:            info.ID,
			proj:           proj,
			pinned:         info.Meta.Pinned,
			title:          ui.NewSignal(title),
			began:          began,
			worktree:       restoredWorktreeDir(info.ID, info.Meta.Worktree),
			worktreeBranch: restoredWorktreeBranch(info.ID, info.Meta.Worktree, info.Meta.WorktreeBranch),
		})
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

// hydrate loads a chat's turns from its transcript the first time it is
// opened, so a chat restored at startup shows its history again.
func (a *app) hydrate(c *conversation) {
	if c == nil || c.hydrated {
		return
	}
	c.hydrated = true
	if !a.hasTranscript(c) {
		return
	}
	st := a.ensureStore(c)
	if st == nil {
		return
	}
	c.turns = a.turnsFromStore(c, st)
}

// turnsFromStore rebuilds the window's turns from a transcript: each user
// message opens a turn, and the assistant's text and steps between two user
// messages make up the reply turn. Harness lines (the meter line and notes)
// are not shown.
func (a *app) turnsFromStore(c *conversation, st *transcript.Store) []*turn {
	items := st.ItemsCopy()
	var out []*turn
	var reply *turn
	// The folder a file call's relative path resolves in: the chat's
	// project, or the default workspace folder for a chat without one.
	root := a.chatRoot(c)
	// Calls that make a file wait here for their result: only a call that
	// worked shows as an artifact. ask_user calls wait here for the line
	// under their step saying what the person chose.
	pending := map[string]artifactCall{}
	askSteps := map[string]*step{}
	at := c.began
	if at.IsZero() {
		at = time.Now()
	}
	newTurn := func(mine bool) *turn {
		a.ids++
		t := &turn{
			id:        a.ids,
			conv:      c.id,
			mine:      mine,
			text:      ui.NewSignal(""),
			done:      ui.NewSignal(true),
			err:       ui.NewSignal(""),
			steps:     ui.NewSignalFunc[[]*step](nil, nil),
			artifacts: ui.NewSignalFunc[[]*artifact](nil, nil),
			began:     at,
			store:     st,
		}
		if mine {
			t.done.Set(true)
		}
		return t
	}
	for i, m := range items {
		if m == nil {
			continue
		}
		switch m.Role {
		case message.RoleUser:
			text := strings.TrimSpace(m.Contents.Text())
			if text == "" || strings.HasPrefix(text, "[harness] ") {
				continue
			}
			text = stripContextBlock(text)
			if strings.TrimSpace(text) == "" {
				continue
			}
			reply = nil
			pending = map[string]artifactCall{}
			askSteps = map[string]*step{}
			t := newTurn(true)
			t.text.Set(text)
			t.start = i
			out = append(out, t)
		case message.RoleAssistant:
			for _, ct := range m.Contents {
				switch v := ct.(type) {
				case *message.TextContent:
					if v == nil || v.Text == "" {
						continue
					}
					if reply == nil {
						reply = newTurn(false)
						out = append(out, reply)
					}
					reply.text.Set(reply.text.Peek() + v.Text)
				case *message.FunctionCallContent:
					if v == nil {
						continue
					}
					if reply == nil {
						reply = newTurn(false)
						out = append(out, reply)
					}
					a.ids++
					stp := &step{
						id:      a.ids,
						callID:  v.CallID,
						started: at,
						doneAt:  at,
						done:    ui.NewSignal(true),
						note:    ui.NewSignal(""),
					}
					stp.lead, stp.strong, stp.tail = describeCall(v.Name, v.Arguments)
					reply.steps.Update(func(ss []*step) []*step { return append(ss, stp) })
					if isArtifactTool(v.Name) {
						pending[v.CallID] = artifactCall{tool: v.Name, args: v.Arguments}
					}
					if v.Name == "ask_user" {
						askSteps[v.CallID] = stp
					}
				}
			}
		case message.RoleTool:
			for _, ct := range m.Contents {
				fr, ok := ct.(*message.FunctionResultContent)
				if !ok || fr == nil {
					continue
				}
				call, ok := pending[fr.CallID]
				if !ok {
					if stp, ok := askSteps[fr.CallID]; ok {
						delete(askSteps, fr.CallID)
						stp.note.Set(askChoiceNote(resultText(fr.Result)))
					}
					continue
				}
				delete(pending, fr.CallID)
				art := artifactFromCall(call.tool, call.args, resultText(fr.Result), root)
				if art == nil {
					continue
				}
				if reply == nil {
					reply = newTurn(false)
					out = append(out, reply)
				}
				a.ids++
				art.id = a.ids
				reply.artifacts.Update(func(list []*artifact) []*artifact { return append(list, art) })
			}
		}
	}
	return out
}

// stripContextBlock drops the <context> block a first message carries, so
// the bubble shows what the person typed.
func stripContextBlock(text string) string {
	if !strings.HasPrefix(text, "<context>") {
		return text
	}
	const end = "</context>"
	i := strings.Index(text, end)
	if i < 0 {
		return text
	}
	return strings.TrimLeft(text[i+len(end):], "\r\n")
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
	m.Cwd = defaultWorkspace()
	m.Trusted = true
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		m.ProjectPath = p.path
		m.Cwd = p.path
		m.Trusted = p.trusted
	}
	m.Pinned = c.pinned
	m.Worktree = c.worktree
	m.WorktreeBranch = c.worktreeBranch
	m.Provider = "openai"
	m.Model = a.cfg.Model
	if m.CreatedAt.IsZero() {
		m.CreatedAt = c.began
	}
	if m.UpdatedAt.IsZero() {
		m.UpdatedAt = time.Now()
	}
}

// persistMeta writes the chat's name, project and pinning into its
// meta.json, when the chat has a folder on disk already.
func (a *app) persistMeta(c *conversation) {
	if c == nil {
		return
	}
	st := c.store
	if st == nil {
		if c.sid == "" {
			return
		}
		dir, err := transcript.SessionDir(c.sid)
		if err != nil {
			return
		}
		if _, err := os.Stat(filepath.Join(dir, "meta.json")); err != nil {
			return
		}
		st = a.ensureStore(c)
	}
	if st == nil {
		return
	}
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
}

// lastActive is when a chat last changed: its transcript's update time, or
// when it began if it has none.
func (a *app) lastActive(c *conversation) time.Time {
	if c == nil {
		return time.Time{}
	}
	if c.store != nil {
		if m := c.store.MetaCopy(); !m.UpdatedAt.IsZero() {
			return m.UpdatedAt
		}
	}
	if c.sid != "" {
		if dir, err := transcript.SessionDir(c.sid); err == nil {
			if m, err := session.Read(dir); err == nil && !m.UpdatedAt.IsZero() {
				return m.UpdatedAt
			}
		}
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
	if sess := a.model.forgetSession(c.id); sess != nil && a.history != nil {
		a.history.Unbind(sess)
	}
	if st := a.ensureStore(c); st != nil {
		st.Reset()
		st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
		_ = session.AppendEvent(st.Dir(), session.Event{Type: "clear"})
	}
	c.turns = nil
	c.hydrated = true
	a.turns.Set(nil)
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
			if c == a.cur || !a.hasTranscript(c) {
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
		id:    a.convSeq,
		sid:   info.ID,
		proj:  c.proj,
		title: ui.NewSignal(info.Meta.Title),
		began: time.Now(),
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
	h := tools.NewHistory(tools.DefaultHistoryDir())
	turn := 0
	var restored []string
	if dir := snapshot.DefaultDir(); dir != "" {
		res, ok, err := snapshot.New(dir).UndoLast(c.sid, a.chatRoot(c))
		if err != nil {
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
		}
	}
	if turn == 0 {
		res, ok, err := h.UndoLast(c.sid, a.chatRoot(c))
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
	if c.store != nil {
		c.store.Note(fmt.Sprintf("[harness] the user undid the file changes of turn %d (%s).", turn, strings.Join(names, ", ")))
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "undo", Turn: turn, Text: strings.Join(names, ", ")})
	}
	// The Diff tab shows the restored changes marked undone.
	a.refreshDiff()
	a.notice("/undo", msg)
}
