package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/markdown"
	"yy/internal/applog"

	"yy/internal/session"
	"yy/internal/transcript"
)

// step is one line of what the agent did: a tool call, or a longer thought.
type step struct {
	id     int
	callID string
	// tool is the name of the tool the call runs, when the stream named it.
	tool string
	// lead, strong and tail read as one line: "Read **3 dashboards**".
	lead, strong, tail string
	// note, when set, is a second line under the step: what the person chose
	// in ask_user.
	note    *ui.Signal[string]
	started time.Time
	doneAt  time.Time
	done    *ui.Signal[bool]
	// open shows the call's arguments and answer under the row.
	open *ui.Signal[bool]
	// detail carries what the call was given and answered, and for a file
	// call the file it changed and how many lines it added and removed.
	detail *ui.Signal[stepDetail]
}

// duration is how long the step took, or has been running.
func (s *step) duration(now time.Time) string {
	end := now
	if s.done.Peek() {
		end = s.doneAt
	}
	d := end.Sub(s.started)
	if d < time.Second {
		return "1s"
	}
	return fmt.Sprintf("%ds", int(d.Seconds()+0.5))
}

// turn is a message: the user's, or the agent's with what it did to answer.
type turn struct {
	id        int
	conv      int
	mine      bool
	text      *ui.Signal[string]
	done      *ui.Signal[bool]
	err       *ui.Signal[string]
	steps     *ui.Signal[[]*step]
	artifacts *ui.Signal[[]*artifact]
	// think is the model's reasoning, in the thinkOpen fold above the steps;
	// stepsOpen is a finished turn's steps, folded behind "Worked for".
	think     *ui.Signal[string]
	thinkOpen *ui.Signal[bool]
	stepsOpen *ui.Signal[bool]
	// atts are the images pasted with this message, shown in its bubble.
	atts  []*attachment
	began time.Time
	// firstText splits TTFT from decoding; finishedAt fixes a finished span.
	firstText  time.Time
	finishedAt time.Time
	// store is the chat's transcript, which the run reads and writes.
	store *transcript.Store
	// start is where this message's turn begins in the transcript: the index
	// of its prompt among the store's items. Editing the message rewinds the
	// transcript there, keeping the history before it. -1 when unknown.
	start int
	// num is the turn's number in the transcript (1-based), which keys the
	// records kept beside it, such as the rating; prevTurn is the count
	// before the run, so a stopped or failed run does not borrow a number.
	num, prevTurn int
	// feedback is the reader's rating of this reply: "up", "down" or "".
	feedback *ui.Signal[string]
}

// newTurn makes a turn in the chat on show: its signals and its place in the
// turns the window reads.
func (a *app) newTurn(mine bool) *turn {
	return a.newTurnIn(a.cur, mine)
}

// newTurnIn makes a turn in c. A turn of the chat on show goes into the turns
// the window reads; a turn of another chat goes into that chat's own list, so
// it can run in the background.
func (a *app) newTurnIn(c *conversation, mine bool) *turn {
	a.ids++
	t := &turn{
		id:        a.ids,
		mine:      mine,
		text:      ui.NewSignal(""),
		done:      ui.NewSignal(false),
		err:       ui.NewSignal(""),
		steps:     ui.NewSignalFunc[[]*step](nil, nil),
		artifacts: ui.NewSignalFunc[[]*artifact](nil, nil),
		think:     ui.NewSignal(""),
		thinkOpen: ui.NewSignal(false),
		began:     time.Now(),
		start:     -1,
		feedback:  ui.NewSignal(""),
	}
	if c != nil {
		t.conv = c.id
		t.store = c.store
		if c.store != nil {
			t.prevTurn = c.store.MetaCopy().Turn
		}
	}
	if mine {
		t.done.Set(true)
	}
	if c != nil && c != a.cur {
		c.turns = append(c.turns, t)
		return t
	}
	a.turns.Update(func(ts []*turn) []*turn { return append(ts, t) })
	return t
}

// command runs a slash command of yy's own. It reports whether it handled the
// line; a line it does not know is sent to the model as ordinary text.
func (a *app) command(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "/unsafe":
		on := !a.unsafeOn()
		if len(fields) > 1 {
			switch strings.ToLower(fields[1]) {
			case "on":
				on = true
			case "off":
				on = false
			default:
				a.notice(text, tr("Usage: /unsafe [on|off] — switches the session-only unsafe mode.", "用法：/unsafe [on|off] — 切换仅本次会话生效的无限制模式。"))
				return true
			}
		}
		a.setUnsafe(on)
		if on {
			msg := tr("Unsafe mode is on for this session: tools run without asking and red lines are still refused. It is not saved and ends when yy closes.", "本次会话已开启无限制模式：工具不再询问直接运行，红线操作仍会被拒绝。该设置不会保存，关闭 yy 后失效。")
			if a.toolsOnly != nil && a.toolsOnly.Peek() {
				a.toolsOnly.Set(false)
				msg += tr(" /tools is off: unsafe mode already mounts only the basic tools, and the two switches are mutually exclusive.", " /tools 已关闭：无限制模式本身就只挂载基础工具，两个开关互斥。")
			}
			a.notice(text, msg)
		} else {
			a.notice(text, tr("Unsafe mode is off: back to ", "无限制模式已关闭：恢复为")+modeTitle(a.mode())+tr(".", "。"))
		}
		return true
	case "/tools":
		a.toolsCommand(text, commandArg(text, fields[0]))
		return true
	case "/mcp":
		a.mcpCommand(text)
		return true
	case "/model":
		a.modelCommand(text, commandArg(text, fields[0]))
		return true
	case "/context":
		a.contextCommand(text)
		return true
	case "/diff":
		a.diffCommand(text)
		return true
	case "/worktree":
		a.worktreeCommand(text, commandArg(text, fields[0]))
		return true
	case "/side":
		a.sideCommand(text, commandArg(text, fields[0]))
		return true
	case "/plan":
		a.planCommand(text, fields)
		return true
	case "/grill-me":
		a.grillCommand(text, fields)
		return true
	case "/export":
		a.exportCommand(text)
		return true
	case "/doctor":
		a.doctorCommand(text)
		return true
	case "/schedule":
		a.scheduleCommand(text, fields)
		return true
	case "/help":
		a.helpCommand(text)
		return true
	case "/exit":
		a.exitCommand(text)
		return true
	case "/new":
		a.newChat()
		return true
	case "/clear":
		a.clearChat()
		return true
	case "/resume":
		a.resumeCommand(commandArg(text, fields[0]))
		return true
	case "/fork":
		a.forkChat()
		return true
	case "/rename":
		a.renameCommand(commandArg(text, fields[0]))
		return true
	case "/undo", "/rewind-files":
		a.undoFiles()
		return true
	case "/skills":
		a.skillsCommand(text)
		return true
	case "/init":
		a.initCommand(text)
		return true
	case "/compact":
		a.compactCommand(text)
		return true
	case "/memory":
		a.memoryCommand(text)
		return true
	case "/stop":
		if a.busy.Peek() {
			a.stop()
		} else {
			a.notice(text, tr("Nothing is running.", "当前没有正在运行的任务。"))
		}
		return true
	}
	return false
}

// skillsCommand lists the skills the chat's folder offers. A skill that
// turns off model invocation is marked: the model does not see it, but its
// /NAME command still works.
func (a *app) skillsCommand(cmd string) {
	found := a.skillsFor(a.cur)
	if len(found) == 0 {
		a.notice(cmd, tr("No skills found. Add a folder with a SKILL.md under the yy skills folder, or under .agents/skills or .yy/skills of a trusted project.", "未找到技能。请在 yy 的 skills 目录、受信任项目的 .agents/skills 或 .yy/skills 下添加包含 SKILL.md 的文件夹。"))
		return
	}
	var b strings.Builder
	b.WriteString(tr("Skills:", "技能："))
	for _, s := range found {
		b.WriteString("\n- /" + s.Name)
		if !s.ModelInvocation {
			b.WriteString(tr(" (slash only)", "（仅斜杠命令）"))
		}
		if s.Description != "" {
			b.WriteString(tr(": ", "：") + s.Description)
		}
	}
	a.notice(cmd, b.String())
}

// compactCommand summarizes the chat's older history now, whether or not
// automatic compaction is on, and writes the summary to the transcript.
func (a *app) compactCommand(cmd string) {
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before compacting.", "有任务正在进行：请等待完成或先停止，再压缩上下文。"))
		return
	}
	c := a.cur
	if c == nil {
		return
	}
	store := a.ensureStore(c)
	if store == nil {
		a.notice(cmd, tr("Could not open this chat: ", "无法打开此聊天：")+
			storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。")))
		return
	}
	if store.Empty() {
		a.notice(cmd, tr("Nothing to compact yet.", "暂无可压缩的内容。"))
		return
	}
	res, err := a.compactHistory(context.Background(), c, store, true)
	if err != nil {
		a.notice(cmd, tr("Could not compact this chat: ", "无法压缩此聊天：")+err.Error())
		return
	}
	if !res.Compacted {
		a.notice(cmd, tr("Nothing to compact yet: the history is already short enough to keep as it is.", "暂无可压缩的内容：历史记录已经足够短，无需压缩。"))
		return
	}
	_ = session.AppendEvent(store.Dir(), session.Event{
		Type: "compact",
		Text: fmt.Sprintf("%d -> %d messages, %d -> %d tokens", res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens),
	})
	a.notice(cmd, fmt.Sprintf(tr("Compacted the history: %d messages (%d tokens) became %d messages (%d tokens).", "已压缩历史记录：%d 条消息（%d tokens）压缩为 %d 条消息（%d tokens）。"),
		res.BeforeItems, res.BeforeTokens, res.AfterItems, res.AfterTokens))
}

// notice adds a local exchange to the chat: what the user typed and yy's
// answer, without asking the model.
func (a *app) notice(cmd, reply string) {
	mine := a.newTurn(true)
	mine.text.Set(cmd)
	if mine.store != nil {
		mine.start = mine.store.Len()
	}
	t := a.newTurn(false)
	t.text.Set(reply)
	t.done.Set(true)
	a.pinToEndFor(t)
}

// stop cancels the run in flight in the chat on show.
func (a *app) stop() {
	if a.cur != nil {
		a.cancelRun(a.cur.id)
	}
}

// runTurn answers the prompt with the model. Without a key there is nothing
// to ask, so say so in the turn instead of leaving it blank.
func (a *app) runTurn(ctx context.Context, t *turn, prompt string, atts []*attachment) error {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return fmt.Errorf("%s", tr("No API key set. Open the settings (⋯) and paste one to talk to a model.", "尚未设置 API 密钥。请打开设置（⋯）并粘贴密钥后再与模型对话。"))
	}
	return a.lockTurnWorkspace(t, func() error { return a.ask(ctx, t, prompt, atts) })
}

// maxPostBacklog bounds the updates kept while the window context is not
// ready yet; older than that are dropped and counted in the log.
const maxPostBacklog = 256

// post runs fn in the window, on the main thread. Before the window context
// exists (startup, headless setup) the update is kept in a bounded backlog
// and run in order once the window is ready, instead of being lost.
func (a *app) post(fn func()) {
	if fn == nil {
		return
	}
	if a.c == nil {
		a.postMu.Lock()
		if len(a.postBacklog) >= maxPostBacklog {
			a.postBacklog = a.postBacklog[1:]
			a.postDropped++
			if a.postDropped == 1 || a.postDropped%50 == 0 {
				applog.Printf("updates posted before the window was ready: dropped %d oldest", a.postDropped)
			}
		}
		a.postBacklog = append(a.postBacklog, fn)
		a.postMu.Unlock()
		return
	}
	a.c.Post(fn)
}

// flushPosted runs the updates queued before the window context existed, in
// the order they were posted.
func (a *app) flushPosted() {
	if a.c == nil {
		return
	}
	a.postMu.Lock()
	backlog := a.postBacklog
	a.postBacklog = nil
	a.postMu.Unlock()
	for _, fn := range backlog {
		fn()
	}
}

// fail shows the error in the turn.
func (a *app) fail(t *turn, err error) {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	a.post(func() {
		t.err.Set(msg)
	})
}

// done finishes the turn, and the steps still running.
func (a *app) done(t *turn) {
	a.post(func() {
		// A reply that completed takes its transcript turn number, so its
		// rating can be kept beside the transcript; a rating left from an
		// earlier reply to the same turn does not carry over.
		if !t.mine && t.store != nil {
			if n := t.store.MetaCopy().Turn; n > t.prevTurn {
				t.num = n
				t.store.SaveFeedback(n, "")
				t.feedback.Set("")
			}
		}
		for _, st := range t.steps.Peek() {
			if !st.done.Peek() {
				st.doneAt = time.Now()
				st.done.Set(true)
			}
		}
		t.finishedAt = time.Now()
		t.done.Set(true)
		c := a.endTurnOf(t)
		// A remote prompt waiting on this chat runs next, once the chat is
		// no longer busy.
		nextRemote := a.takeQueuedRemote(c)
		// Messages the agent did not pick up before the run ended stay in
		// the session's injection queue; drop them so a later run does not
		// inject them out of order, and say so when this chat is on show.
		if c != nil && len(c.queue) > 0 {
			a.syncQueue()
			if n := len(c.queue); n > 0 {
				a.clearQueue(c)
				if a.cur == c && a.c != nil {
					a.c.Toast(tr("Dropped ", "已丢弃 ") + plural(n, tr("unsent queued message", "条未发送的排队消息")))
				}
			}
		}
		// The chat's meter in the list follows the turn that just ended, and
		// so does its place: a chat just used moves to the top of its group.
		a.now.Set(time.Now())
		a.refreshChats()
		// A reply that arrives while the window is hidden or showing another
		// chat raises a notification; clicking it brings yy back to the chat.
		if c != nil && !c.deleted {
			a.notifyTurnDone(c, t.err.Peek())
		}
		// The run count and the ticker belong to the app, not to the chat on
		// show: a run that finishes in the background still ends its count,
		// or the 250ms ticker would keep running for good.
		a.running--
		if a.running <= 0 {
			a.running = 0
		}
		a.stopTickerIfIdle()
		if a.finishDeleted(c) || a.cur == nil || c != a.cur {
			// Another chat is open: its own state stays as it is, and a
			// finished background chat lets go of its lock for `yy -c`.
			releaseDoneLock(c, a.cur)
			a.finishQueuedRemote(c, nextRemote)
			return
		}
		a.pinToEndFor(t)
		a.busy.Set(false)
		a.finishQueuedRemote(c, nextRemote)
	})
}

// elapsed is how long ago t was, in whole seconds.
func elapsed(t, now time.Time) string {
	d := now.Sub(t)
	if d < time.Second {
		return "1s"
	}
	return fmt.Sprintf("%ds", int(d.Seconds()+0.5))
}

// stopTickerIfIdle stops the 250ms ticker once nothing needs its clock: no
// turn is running and no local background command is.
func (a *app) stopTickerIfIdle() {
	if a.running <= 0 && !a.hasRunningTask() {
		a.ticking = false
	}
}

// startTicker wakes the clock of the running steps, and keeps it waking while
// something runs.
func (a *app) startTicker() {
	if a.ticking {
		return
	}
	a.ticking = true
	a.now.Set(time.Now())
	a.tick()
}

func (a *app) tick() {
	if !a.ticking {
		return
	}
	// Queued steers leave the composer's list as the agent picks them up.
	a.syncQueue()
	a.now.Set(time.Now())
	a.c.After(250*time.Millisecond, a.tick)
}

// pinToEnd keeps the thread at its end while its reader stays there: it does
// nothing once the reader has scrolled away.
func (a *app) pinToEnd() {
	if !a.pinned || a.list == nil || !a.list.Valid() {
		return
	}
	a.list.ScrollToEnd()
	a.pinToEndSoon()
}

// pinToEndFor pins the thread only for a turn of the chat on show: a run of
// another chat must not scroll this one.
func (a *app) pinToEndFor(t *turn) {
	if a.cur == nil || t.conv != a.cur.id {
		return
	}
	a.pinToEnd()
}

// workedFor is the line under a finished run: how long it took, and how many
// steps.
func workedFor(t *turn, now time.Time) string {
	d := now.Sub(t.began)
	if t.done.Get() && len(t.steps.Peek()) == 0 {
		return ""
	}
	secs := int(d.Seconds() + 0.5)
	if secs < 1 {
		secs = 1
	}
	n := len(t.steps.Peek())
	if n == 0 {
		return fmt.Sprintf(tr("Worked for %ds", "已工作 %ds"), secs)
	}
	return fmt.Sprintf(tr("Worked for %ds · %d steps", "已工作 %ds · %d 步"), secs, n)
}

// markdownOptions is how yy shows a model's Markdown.
func markdownOptions() *markdown.Options {
	return &markdown.Options{
		Theme: &markdown.Theme{
			FontSize:       14.5,
			LineHeight:     1.62,
			CodeSize:       0.86,
			BlockSpacing:   0.85,
			Text:           fgText,
			Muted:          fgMuted,
			Link:           fgAccent,
			Strong:         fgText,
			StrongWeight:   style.Bold,
			Code:           fgText,
			CodeBackground: bgField,
		},
		PreserveLineBreaks: false,
		// Code wraps rather than scrolling sideways: a sideways scroller
		// takes the wheel over it, and the thread stops scrolling there.
		WrapCode: true,
	}
}
