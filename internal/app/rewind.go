// Rewinding a chat to one of the reader's own messages: the message and
// everything after it leave the thread and the transcript, the workspace
// goes back to how it was before that message ran, and the message's text
// returns to the composer to be fixed and sent again.
package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
	"yy/internal/workspacelock"
)

// rewindTo takes the chat back to before one of the reader's own messages:
// the message and the reply after it leave the thread and the transcript, the
// workspace goes back to the way it was before that message ran, and the
// message goes back into the composer. It only works on a chat at rest: stop
// the run first. A refused or failed file restore leaves the chat untouched.
func (a *app) rewindTo(t *turn) {
	if t == nil || !t.mine {
		return
	}
	if a.busy.Peek() {
		a.toast(tr("Stop the run first, then rewind to this message.", "请先停止正在运行的任务，再回退到此消息。"))
		return
	}
	c := a.conversationOf(t)
	if c == nil {
		c = a.cur
	}
	if c == nil || c.busy {
		a.toast(tr("Stop the run first, then rewind to this message.", "请先停止正在运行的任务，再回退到此消息。"))
		return
	}
	if t.start < 0 {
		a.toast(tr("This message cannot be rewound: its place in the chat record is unknown.", "无法回退这条消息：找不到它在聊天记录中的位置。"))
		return
	}
	store := a.ensureStore(c)
	if store == nil {
		a.toast(storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。")))
		return
	}
	list := c.turns
	if c == a.cur {
		list = a.turns.Peek()
	}
	at := turnIndex(list, t)
	if at < 0 {
		return
	}
	root := a.chatRoot(c)
	wsLock, err := workspacelock.Acquire(root)
	if err != nil {
		a.toast(workspaceLockError(root, err).Error())
		return
	}
	defer func() { _ = wsLock.Release() }()
	// The boundary snapshot is the first one taken for this message. A stopped
	// turn keeps its number for the next message, so a live message records
	// which snapshot was its own; a rebuilt one works it out from the record.
	fromTurn, fromAttempt := t.snapTurn, t.snapAttempt
	live := fromTurn > 0
	if !live {
		fromTurn, fromAttempt = snapshotBoundary(store, t.start)
	}
	h := tools.NewHistory(tools.DefaultHistoryDir())
	var restored, removed []string
	var trashDir string
	snapOK := false
	restoredFrom := fromTurn
	if dir := snapshot.DefaultDir(); dir != "" {
		res, ok, err := snapshot.New(dir).UndoFrom(c.sid, root, fromTurn, fromAttempt)
		if err != nil {
			var refused *snapshot.UndoRefused
			if errors.As(err, &refused) {
				if refused.Other != "" {
					a.toast(fmt.Sprintf(tr(
						"Rewind refused: another chat (%s) ran in this folder after turn %d's snapshot was taken, so restoring it could delete or overwrite that chat's files. Nothing was changed.",
						"已拒绝回退：另一个聊天（%s）在第 %d 轮快照之后改过这个文件夹，恢复会删除或覆盖它的文件。没有改动任何文件。"),
						refused.Other, refused.Turn))
					return
				}
				a.toast(fmt.Sprintf(tr(
					"Rewind refused: turn %d has no workspace snapshot (%s), so its changes cannot be put back. Nothing was changed.",
					"已拒绝回退：第 %d 轮没有工作区快照（%s），无法恢复这一轮的改动。没有改动任何文件。"),
					refused.Gap, refused.Reason))
				return
			}
			a.toast(tr("Could not restore the files: ", "无法恢复文件：") + err.Error())
			return
		}
		if ok {
			snapOK = true
			restoredFrom = res.Turn
			restored = res.Restored
			removed = res.Removed
			trashDir = res.TrashDir
		}
	}
	// The snapshot already put the dropped turns' files back; their saved
	// copies are marked used so /diff and /undo agree. A turn the snapshot
	// could not reach falls back to its own copies.
	for _, e := range droppedHistory(h, c.sid, fromTurn, live, t.began) {
		if snapOK && e.Turn >= restoredFrom {
			if merr := h.MarkUndone(e.ID); merr != nil {
				applog.Printf("file history not marked undone for %s: %v", e.ID, merr)
			}
			continue
		}
		if err := h.UndoOne(e.ID, root); err != nil {
			a.toast(tr("Could not restore the files: ", "无法恢复文件：") + err.Error())
			return
		}
		restored = append(restored, e.Path)
	}
	before := store.MetaCopy().Turn
	store.Rewind(t.start)
	after := store.MetaCopy().Turn
	for n := after + 1; n <= before; n++ {
		store.SaveFeedback(n, "")
	}
	if c == a.cur {
		a.turns.Update(func(ts []*turn) []*turn {
			if i := turnIndex(ts, t); i >= 0 {
				return append([]*turn(nil), ts[:i]...)
			}
			return ts
		})
	} else {
		c.turns = append([]*turn(nil), list[:at]...)
	}
	if a.editID.Peek() != 0 {
		keep := false
		for _, x := range list[:at] {
			if x.id == a.editID.Peek() {
				keep = true
				break
			}
		}
		if !keep {
			a.cancelEdit()
		}
	}
	// The agent's memory still holds the dropped turns; start it fresh.
	if sess := a.model.forgetSession(c.id); sess != nil && a.history != nil {
		a.history.Unbind(sess)
	}
	if c.finished != nil {
		c.finished.Set(after > 0)
	}
	names := uniquePaths(restored)
	_ = session.AppendEvent(store.Dir(), session.Event{Type: "rewind", Turn: after, Text: strings.Join(names, ", ")})
	// The message goes back into the composer, after any draft already there,
	// so a mistaken message can be fixed and sent again.
	if c == a.cur {
		text := t.text.Peek()
		switch {
		case strings.TrimSpace(a.draft.Peek()) == "":
			a.draft.Set(text)
		case strings.TrimSpace(text) != "":
			a.draft.Set(strings.TrimRight(a.draft.Peek(), "\n") + "\n\n" + text)
		}
		if len(t.atts) > 0 {
			a.atts.Set(append(append([]*attachment(nil), a.atts.Peek()...), t.atts...))
		}
	}
	a.bumpContext()
	a.refreshDiff()
	a.refreshArtifactVersions(c.id)
	a.reloadOpenPreview()
	a.refreshTodos()
	a.refreshChats()
	a.now.Set(time.Now())
	msg := fmt.Sprintf(tr("Rewound to before this message: removed %d message(s)", "已回退到此消息之前：移除了 %d 条消息"), len(list)-at)
	if len(names) > 0 {
		msg += fmt.Sprintf(tr(", restored %d file(s)", "，恢复了 %d 个文件"), len(names))
	}
	if len(removed) > 0 {
		msg += fmt.Sprintf(tr(", moved %d new file(s) to the undo trash %s", "，%d 个新文件已移入撤销回收目录 %s"), len(removed), trashDir)
	}
	if snapOK && restoredFrom != fromTurn {
		msg += fmt.Sprintf(tr(" (turn %d had no usable snapshot: earlier dropped turns' shell changes may remain)", "（第 %d 轮没有可用的工作区快照：更早被丢弃轮次的命令行改动可能仍然保留）"), fromTurn)
	}
	if c == a.cur {
		msg += tr("; the message is back in the composer", "；消息已放回输入框")
	}
	a.toast(msg)
}

// turnIndex is where t sits in the thread's turns, -1 when it is not there.
func turnIndex(ts []*turn, t *turn) int {
	for i, x := range ts {
		if x == t {
			return i
		}
	}
	return -1
}

// uniquePaths keeps the first mention of each restored path.
func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// droppedHistory lists the saved file copies of the turns a rewind drops,
// newest first. A live message knows when it was sent, so copies saved before
// then belong to kept turns even when a stopped turn shares the number; a
// rebuilt chat falls back to the turn number.
func droppedHistory(h *tools.History, session string, snapTurn int, live bool, began time.Time) []tools.Entry {
	var out []tools.Entry
	for _, e := range h.List("") {
		if e.Session != session || e.Undone || e.Turn <= 0 || e.Turn < snapTurn {
			continue
		}
		if e.Turn == snapTurn && live && e.At.Before(began) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// isMeterLine reports whether m is the harness line that closes a completed
// turn, one per completed turn.
func isMeterLine(m *message.Message) bool {
	return m != nil && m.Role == message.RoleUser &&
		strings.HasPrefix(strings.TrimSpace(m.Contents.Text()), "[harness] turn ")
}

// snapshotBoundary works out which workspace snapshot belongs to the message
// at transcript index start, for a turn rebuilt from the transcript: the
// snapshot turn is the completed turns before it plus one, and the attempt
// counts the messages before it that share that turn number, since a stopped
// turn keeps its number for the next message.
func snapshotBoundary(st *transcript.Store, start int) (int, int) {
	items := st.ItemsCopy()
	if start < 0 {
		start = 0
	}
	if start > len(items) {
		start = len(items)
	}
	total := 0
	for _, m := range items {
		if isMeterLine(m) {
			total++
		}
	}
	base := st.MetaCopy().Turn - total
	if base < 0 {
		base = 0
	}
	meters := 0
	for _, m := range items[:start] {
		if isMeterLine(m) {
			meters++
		}
	}
	turn := base + meters + 1
	attempt := 0
	meters = 0
	for _, m := range items[:start] {
		if isMeterLine(m) {
			meters++
			continue
		}
		if shownPrompt(m) != "" && base+meters+1 == turn {
			attempt++
		}
	}
	return turn, attempt
}
