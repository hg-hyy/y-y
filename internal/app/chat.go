package app

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/markdown"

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
	// in ask_user, or the receipt of an approval answer.
	note    *ui.Signal[string]
	started time.Time
	doneAt  time.Time
	done    *ui.Signal[bool]
	// open shows the call's arguments and answer under the row.
	open *ui.Signal[bool]
	// detail carries what the call was given and answered, and for a file
	// call the file it changed and how many lines it added and removed.
	detail   *ui.Signal[stepDetail]
	diffOpen *ui.Signal[bool] // inline diff fold, nil until first used
}

// duration is how long the step took, or has been running.
func (s *step) duration(now time.Time) string {
	end := now
	if s.done.Peek() {
		end = s.doneAt
	}
	return formatSpan(end.Sub(s.started))
}

// turn is a message: the user's, or the agent's with what it did to answer.
type turn struct {
	id          int
	conv        int
	mine, local bool // local: yy's own notice, not in the transcript
	text        *ui.Signal[string]
	done        *ui.Signal[bool]
	err         *ui.Signal[string]
	steps       *ui.Signal[[]*step]
	// approvalNotes holds receipts that arrived before their call's step was
	// streamed, keyed by call ID; addStep applies them. Touched on the UI
	// thread only.
	approvalNotes map[string]string
	artifacts     *ui.Signal[[]*artifact]
	// shots are the screenshots the turn's browser or desktop tools took,
	// shown as thumbnails under the reply.
	shots *ui.Signal[[]*attachment]
	// think is the model's reasoning, in the thinkOpen fold above the steps;
	// stepsOpen is a finished turn's steps, folded behind "Completed in".
	think     *ui.Signal[string]
	thinkOpen *ui.Signal[bool]
	stepsOpen *ui.Signal[bool]
	// changesFolded is whether the change card under a finished reply is
	// folded to its title; it starts open, listing every changed file.
	changesFolded *ui.Signal[bool]
	// atts are the images pasted with this message, shown in its bubble.
	atts []*attachment
	// note is a system line shown above the reply, such as the note that
	// automatic compaction shrank the history before this answer.
	note *ui.Signal[string]
	// steer is how a message the reader steered into a running turn stands:
	// steerReceived once yy has it, steerInjected once a model call picked
	// it up, "" for an ordinary message. It shows under the bubble.
	steer *ui.Signal[string]
	// outcome is how the turn ended when it offers Continue (no_final_answer,
	// empty, tool_budget or announced), "" otherwise; it shows the Continue
	// button under the reply.
	outcome *ui.Signal[string]
	// lim is the guard of the turn's run in flight, so the meter under the
	// activity strip can show the tool calls used of the budget; nil before
	// the run starts.
	lim atomic.Pointer[turnLimits]
	// plan is the card a plan-mode reply carries: its plan file, the
	// proposed change inline and the approve button (G-04).
	plan *planNote
	// row is the thread list's row for this message, kept as the list
	// mounts it so the pill back to the start of a message cut off at the
	// top of the thread can read where the row sits.
	row   ui.Element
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
	// snapTurn and snapAttempt name the workspace snapshot taken before this
	// message ran, so a rewind to it takes back exactly from there; 0 when no
	// snapshot was taken (a rebuilt turn works the boundary out itself).
	snapTurn, snapAttempt int
	// owner is the reader's message a reply answers: the snapshot the reply's
	// run takes is recorded on it.
	owner *turn
	// usage is what this reply's turn spent: the token and cost deltas the
	// run added to the session meta, and how long it took. A reply opened
	// from the transcript carries the record kept beside it.
	usage transcript.TurnUsage
	// feedback is the reader's rating of this reply: "up", "down" or "".
	feedback *ui.Signal[string]
	// auto is what this turn left for the idle work-log writer: its prompt,
	// reply, tool calls and changed files (autoworklog.go).
	auto *autoWorklogCand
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
		shots:     ui.NewSignalFunc[[]*attachment](nil, nil),
		think:     ui.NewSignal(""),
		thinkOpen: ui.NewSignal(false),
		note:      ui.NewSignal(""),
		steer:     ui.NewSignal(""),
		outcome:   ui.NewSignal(""),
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
		// Mirror a docked side chat's turn into the panel's Chat tab.
		a.sidePaneTurnAdded(c, t)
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
	case "/review":
		a.reviewCommand(text, commandArg(text, fields[0]))
		return true
	case "/recap":
		a.recapCommand(text)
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
	case "/handover":
		a.handoverCommand(text)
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
	case "/search":
		a.searchCommand(text, commandArg(text, fields[0]))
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
	case "/trash":
		a.trashCommand(text, commandArg(text, fields[0]))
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
	case "/remember":
		a.rememberCommand(text)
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

// stop cancels the run in flight in the chat on show.
func (a *app) stop() {
	if a.cur != nil {
		a.cancelRun(a.cur.id)
	}
}

// runTurn answers the prompt with the model. Without a key there is nothing
// to ask, so say so in the turn instead of leaving it blank.
func (a *app) runTurn(ctx context.Context, t *turn, prompt string, atts []*attachment) error {
	cfg := a.chatConfig(a.conversationOf(t))
	if strings.TrimSpace(cfg.APIKey) == "" {
		return fmt.Errorf("%s", tr("No API key set. Open the settings (⋯) and paste one to talk to a model.", "尚未设置 API 密钥。请打开设置（⋯）并粘贴密钥后再与模型对话。"))
	}
	a.noteDeprecatedModel(t, cfg.Model)
	ctx, clearNote := a.withRetryNote(ctx, t)
	err := a.lockTurnWorkspace(t, func() error { return a.ask(ctx, t, prompt, atts) })
	clearNote()
	return err
}

// fail shows the error in the turn.
func (a *app) fail(t *turn, err error) {
	msg := turnErrorText(err)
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
				t.store.SaveTurnUsage(n, t.usage)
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
		// A plan-mode answer becomes a plan file and a card to approve.
		a.attachPlan(t)
		t.done.Set(true)
		c := a.endTurnOf(t)
		a.sidePaneTurnDone(c)
		// The branch badge of the chat is read again after a turn, since
		// the agent may have switched branches or left the worktree.
		a.dropBranchBadge(c)
		// A remote prompt waiting on this chat runs next, once the chat is
		// no longer busy.
		nextRemote := a.takeQueuedRemote(c)
		// The chat's meter in the list follows the turn that just ended, and
		// so does its place: a chat just used moves to the top of its group.
		a.now.Set(time.Now())
		a.refreshChats()
		a.refreshTodos()
		// A turn can change files without write_file or edit_file (a shell
		// command, a build): refresh the cards' versions and reload the
		// preview when this chat is on show, so the cards and the page match
		// the files as they stand now.
		if c != nil {
			a.refreshArtifactVersions(c.id)
			if a.cur == c {
				a.reloadOpenPreview()
			}
		}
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
			// A model switch asked for while a run was in flight applies now
			// that nothing is streaming or waiting on the old model.
			a.applyPendingModels()
		}
		a.stopTickerIfIdle()
		// A finished turn that did real work arms the idle work-log writer,
		// for a chat in the background as much as the one on show.
		a.scheduleAutoWorklog(t)
		if a.finishDeleted(c) || a.cur == nil || c != a.cur {
			// Another chat is open: its own state stays as it is, and a
			// finished background chat lets go of its lock for `yy -c`.
			releaseDoneLock(c, a.cur)
			a.finishQueuedRemote(c, nextRemote)
			// A queued message becomes the chat's next turn; a steer the
			// agent never picked up falls back to one instead of being lost.
			a.settleQueue(c)
			return
		}
		a.pinToEndFor(t)
		a.busy.Set(false)
		a.finishQueuedRemote(c, nextRemote)
		a.settleQueue(c)
	})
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
