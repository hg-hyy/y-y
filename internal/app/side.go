// Side chats: a throwaway, read-only conversation opened beside a main chat
// with a small brief of it (/side). The side chat has its own transcript and
// folder, is hidden from the chat lists, never writes to the main chat (only
// one journal line is kept there), and is deleted when it closes or when yy
// restarts.
package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/compact"
	"yy/internal/session"
	"yy/internal/transcript"
	"yy/internal/ui/kit"
)

// sideWallClock bounds one side-chat turn; a variable so tests can shorten
// it. The main chat's tools.max_turn_seconds does not apply to side chats.
var sideWallClock = 5 * time.Minute

// sideGateWho names the side chat in the read-only gate's refusals.
const sideGateWho = "the read-only side chat"

// sideInstructions is the side chat's whole system prompt: a read-only
// quick-question assistant beside a main chat whose brief is the first user
// message.
const sideInstructions = `You are yy's read-only side chat: a throwaway assistant beside a main chat that keeps working on its own task.

Rules:
- You are read-only: you cannot write files, run commands, change settings or ask the user; do not try. The read-only tools you are given (read_file, rg, calculate, now, fetch_url, web_search, memory_*) can check facts; use them instead of guessing.
- The first user message is a [harness] brief of the main chat (goal, done and open, recent turns, files). It may be incomplete; verify with the read-only tools when a detail matters.
- Answer briefly and directly; cite file paths with line numbers or URLs when you rely on them.
- Your answer stays in this side chat and is not sent back to the main chat; the user copies what they need.`

// sidePrompt is the side chat's instructions plus the folder it reads in.
func (a *app) sidePrompt(c *conversation) string {
	root := a.chatRoot(c)
	if root == "" {
		return sideInstructions
	}
	return sideInstructions + "\n\nWorking folder: " + root
}

// sideCommand answers /side:
//   - /side: open the side chat of the chat on show (make one if needed)
//   - /side <question>: open it and ask the question
//   - /side off: close it and delete its folder
func (a *app) sideCommand(cmd, arg string) {
	c := a.cur
	if c == nil {
		return
	}
	arg = strings.TrimSpace(arg)
	switch strings.ToLower(arg) {
	case "off", "exit", "close":
		a.closeSide(cmd, c)
		return
	}
	if c.side {
		if arg == "" {
			a.notice(cmd, tr("You are in a side chat: read-only, with a brief of the main chat. Type a question, or /side off to close it and go back.",
				"当前在侧栏对话中：只读，已带一份主聊天简报。直接输入问题即可，/side off 关闭并回到主聊天。"))
			return
		}
		a.draft.Set("")
		if c.busy {
			a.enqueueNext(c, arg, nil)
			return
		}
		a.beginSend(arg)
		return
	}
	side := a.sideFor(c)
	if side == nil {
		side = a.openSideChat(c)
	}
	if side == nil {
		a.notice(cmd, tr("Could not open the side chat: its folder could not be created.", "无法打开侧栏：无法创建它的文件夹。"))
		return
	}
	a.openConversationNow(side)
	if arg != "" {
		a.draft.Set("")
		a.beginSend(arg)
	}
}

// sideFor returns the side chat opened for parent, or nil.
func (a *app) sideFor(parent *conversation) *conversation {
	if parent == nil {
		return nil
	}
	for _, c := range a.convs.Peek() {
		if c.side && c.sideParent == parent.id {
			return c
		}
	}
	return nil
}

// openSideChat makes the parent chat's side chat: a new read-only
// conversation in the same project (and worktree) whose first message is a
// [harness] brief of the parent built by compact.Seed. The parent gets one
// journal line and nothing else. It returns nil when the side chat's folder
// cannot be made.
func (a *app) openSideChat(parent *conversation) *conversation {
	if parent == nil || parent.side {
		return nil
	}
	// The brief is a read-only snapshot of the parent's history; the parent
	// may still be running, so ItemsCopy is taken under the store's lock.
	var items []*message.Message
	if parent.store != nil {
		items = parent.store.ItemsCopy()
	} else if parent.sid != "" && a.hasTranscript(parent) {
		if st := a.ensureStore(parent); st != nil {
			items = st.ItemsCopy()
		}
	}
	seed, stats := compact.Seed(items, compact.SeedConfig{})
	a.convSeq++
	c := &conversation{
		id:             a.convSeq,
		sid:            newSessionID(a.convSeq),
		proj:           parent.proj,
		title:          ui.NewSignal(tr("Side chat", "侧栏对话")),
		began:          time.Now(),
		running:        ui.NewSignal(false),
		finished:       ui.NewSignal(false),
		side:           true,
		sideParent:     parent.id,
		wsDir:          parent.wsDir,
		worktree:       parent.worktree,
		worktreeBranch: parent.worktreeBranch,
		worktreeBase:   parent.worktreeBase,
	}
	st := a.ensureStore(c)
	if st == nil {
		applog.Printf("side chat for chat %d: folder error: %s", parent.id, storeErrorText(c, "no folder"))
		return nil
	}
	if seed != "" {
		if err := st.ReplaceItems([]*message.Message{userMessage("[harness] side-chat brief of the main chat (read-only context, not written by the user):\n\n"+seed, nil)}); err != nil {
			applog.Printf("side chat brief not saved for chat %d: %v", parent.id, err)
		}
	}
	a.convs.Update(func(cs []*conversation) []*conversation { return append([]*conversation{c}, cs...) })
	if parent.sid != "" {
		if dir, err := transcript.SessionDir(parent.sid); err == nil {
			_ = session.AppendEvent(dir, session.Event{
				Type: "side",
				Text: fmt.Sprintf("opened (seed %d tokens, %d turns, %d files)", stats.Tokens, stats.Turns, stats.Files),
			})
		}
	}
	applog.Printf("side chat opened (chat %d, sid %s): seed %d tokens, %d turns kept, %d dropped, %d files",
		parent.id, c.sid, stats.Tokens, stats.Turns, stats.DroppedTurns, stats.Files)
	return c
}

// closeSide closes the side chat of the chat on show (or the side chat it
// belongs to) and deletes its folder, returning to the main chat when the
// side chat was on show.
func (a *app) closeSide(cmd string, cur *conversation) {
	side := cur
	if side != nil && !side.side {
		side = a.sideFor(cur)
	}
	if side == nil {
		a.notice(cmd, tr("No side chat is open for this chat: /side [question] opens one.", "当前聊天没有打开的侧栏：输入 /side [问题] 打开一个。"))
		return
	}
	if side.busy {
		a.notice(cmd, tr("Stop the side chat first: /side off closes it between turns.", "请先停止侧栏正在运行的任务：/side off 只能在两轮之间关闭。"))
		return
	}
	parent := a.conversationByID(side.sideParent)
	wasSide := a.cur == side
	a.removeSide(side)
	if wasSide && parent != nil {
		a.openConversationNow(parent)
	}
	if cmd != "" {
		a.notice(cmd, tr("Closed the side chat; its conversation was deleted.", "已关闭侧栏，侧栏对话已删除。"))
	}
}

// removeSide takes a side chat away: its session, transcript folder and
// row, cancelling its run if one is still in flight.
func (a *app) removeSide(side *conversation) {
	if side == nil {
		return
	}
	if side.busy {
		a.cancelRun(side.id)
	}
	if sess := a.model.forgetSession(side.id); sess != nil && a.history != nil {
		a.history.Unbind(sess)
	}
	a.dropTasksOfChat(side.id)
	closeStore(side)
	removeScriptStore(side.sid)
	if dir, err := transcript.SessionDir(side.sid); err == nil {
		if rerr := transcript.Remove(dir); rerr != nil {
			applog.Printf("side chat %s folder not removed: %v", side.sid, rerr)
		}
	}
	a.convs.Update(func(cs []*conversation) []*conversation {
		out := make([]*conversation, 0, len(cs))
		for _, x := range cs {
			if x != side {
				out = append(out, x)
			}
		}
		return out
	})
	if a.cur == side {
		a.cur = nil
		a.active.Set(0)
	}
	a.refreshChats()
	applog.Printf("side chat closed: %s", side.sid)
}

// sideBanner is the strip at the top of the chat while a side chat is on
// show: it names the main chat, says the side chat is read-only, and closes
// it.
func (a *app) sideBanner() {
	ui.Show(func() bool { a.active.Get(); return a.cur != nil && a.cur.side }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(5, 14),
			s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
			ui.Icon(kit.ChatIcon).Style(s.FontSize(13), s.TextColor(fgAccent))
			ui.Text(func() string {
				a.active.Get()
				parent := ""
				if a.cur != nil {
					if p := a.conversationByID(a.cur.sideParent); p != nil && p.title != nil {
						parent = convTitle(p.title.Peek())
					}
				}
				return fmt.Sprintf(tr("Side chat · read-only · main chat \"%s\"", "侧栏 · 只读 · 主聊天「%s」"), parent)
			}).Style(s.Grow(1), s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0))
			ui.Spacer()
			a.messageButton(tr("Close the side chat", "关闭侧栏"), kit.CloseIcon, func() {
				a.closeSide("", a.cur)
			})
		})
	})
}
