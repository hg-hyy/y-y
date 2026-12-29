// The run's status block: what the agent is doing, how long it has been
// at it, the meter under a turn, and the breathing cursor of a reply still
// being written.
package app

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/compact"
	"yy/internal/ui/kit"
)

// status is what the agent did, and how long it has been at it: while a
// reply is in flight a heading row with a spinner on the shared process-row
// geometry, then every step of the turn; once it finished, the "Completed in
// 16s · 4 steps" line folds the steps away behind it and opens them again
// on a press. A running turn folds the same way: the heading itself is the
// toggle, closed at first so a long run does not fill the chat. The running
// line and the meter moved to the activity strip above the composer.
func (a *app) status(t *turn) {
	ui.Show(func() bool { return !t.done.Get() || len(t.steps.Get()) > 0 }, func() {
		fold := a.stepFold(t)
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Show(func() bool { return !t.done.Get() }, func() {
				ui.Show(func() bool { return a.foldableSteps(t) > 0 }, func() {
					a.runningToggle(t, fold)
				}, func() {
					a.runningHeading()
				})
			}, func() {
				a.finishedHeader(t, fold)
			})
			// A finished turn's steps are fixed: only the rows the fold
			// leaves open are built, so the hidden steps of a long chat
			// cost no components. A running turn keeps a reactive row per
			// step, since a call's name can arrive after the step itself.
			ui.Show(func() bool { return t.done.Get() }, func() {
				ui.Show(func() bool { return fold.Get() }, func() {
					a.finishedStepRows(t, true)
				}, func() {
					a.finishedStepRows(t, false)
				})
			}, func() {
				ui.For(t.steps, func(st *step) int { return st.id }, func(st *step) {
					ui.Show(func() bool { return !a.stepHidden(st) && !a.stepFolded(st, fold.Get()) }, func() { a.stepRow(st) }, nil)
				})
			})
		})
	})
}

// finishedStepRows draws the rows of a finished turn's steps: every step
// the switch shows when the fold is open, only the steps that never fold
// (ask_user) when it is closed.
func (a *app) finishedStepRows(t *turn, open bool) {
	steps := t.steps.Peek()
	if !open {
		for _, st := range steps {
			if st != nil && st.tool == "ask_user" {
				a.stepRow(st)
			}
		}
		return
	}
	ui.Show(func() bool { return a.showFileEdits() }, func() {
		for _, st := range steps {
			if st != nil {
				a.stepRow(st)
			}
		}
	}, func() {
		for _, st := range steps {
			if st != nil && !st.detail.Peek().resolve().HasFile {
				a.stepRow(st)
			}
		}
	})
}

// runningHeading is the status row of a run with nothing to fold yet: the
// spinner and "Looking into it".
func (a *app) runningHeading() {
	streamRow(func() {
		ui.Spinner().Style(s.FontSize(13), s.TextColor(fgMuted))
	}, func() {
		ui.Text(tr("Looking into it", "正在处理")).
			Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
	}, "", nil, nil)
}

// runningToggle is the running heading when the turn has steps under it: the
// same row as runningHeading, pressable, with a chevron that opens and closes
// them, so a run with many steps stays one line while it works.
func (a *app) runningToggle(t *turn, fold *ui.Signal[bool]) {
	label := tr("Looking into it", "正在处理")
	streamRow(func() {
		ui.Spinner().Style(s.FontSize(13), s.TextColor(fgMuted))
	}, func() {
		ui.Text(label).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Icon(func() *ui.SVG {
			if fold.Get() {
				return kit.ChevronDownIcon
			}
			return kit.ChevronRightIcon
		}).Style(s.FontSize(11), s.TextColor(fgMuted))
	}, label, func() string { return tr("Show or hide this run's steps", "展开或收起本轮步骤") },
		func() { fold.Set(!fold.Peek()) })
}

// finishedHeader is the line over a finished run: the fold toggle when there
// are steps for it to hide, else the time alone, so the toggle never opens
// onto nothing.
func (a *app) finishedHeader(t *turn, fold *ui.Signal[bool]) {
	ui.Show(func() bool { return a.foldableSteps(t) > 0 }, func() {
		a.stepsToggle(t, fold)
	}, func() {
		a.finishedLine(t)
	})
}

// finishedLine is the time of a finished run with nothing to fold, such as
// one that only asked the person a question: no chevron, no press.
func (a *app) finishedLine(t *turn) {
	ui.Row().Style(s.AlignSelf(s.Start), s.MinHeight(28), s.Align(s.Center), s.Gap(6), s.Padding(2, 6)).Children(func() {
		ui.Text(func() string { return a.workedFor(t, a.now.Get()) }).Style(s.FontSize(12), s.TextColor(fgMuted))
	})
}

// foldableSteps is how many of a turn's steps the fold hides: every step
// except an ask_user one, whose question and the person's answer stay in the
// conversation.
func foldableSteps(t *turn) int {
	n := 0
	for _, st := range t.steps.Peek() {
		if stepFolded(st, false) {
			n++
		}
	}
	return n
}

// workedFor is the line over a finished run: how long it took, and how many
// of its steps fold away under it. A finished turn measures to its own end,
// never to now, so the line stops when the run does and does not grow while a
// later turn runs; a turn rebuilt from the transcript uses the elapsed time
// kept with its usage, and shows its step count alone when there is none. An
// ask_user step stays in the conversation and is not counted.
func workedFor(t *turn, now time.Time) string {
	n := len(t.steps.Peek())
	finished := t.done.Get()
	if finished {
		n = foldableSteps(t)
		switch {
		case !t.finishedAt.IsZero():
			now = t.finishedAt
		case t.usage.ElapsedMS > 0:
			now = t.began.Add(time.Duration(t.usage.ElapsedMS) * time.Millisecond)
		default:
			if n == 0 {
				return ""
			}
			return fmt.Sprintf(tr("%d steps", "%d 步"), n)
		}
	}
	span := formatSpan(now.Sub(t.began))
	switch {
	case n == 0 && finished:
		return tr("Completed in ", "已完成 ") + span
	case n == 0:
		return tr("Worked for ", "已工作 ") + span
	case finished:
		return fmt.Sprintf(tr("Completed in %s · %d steps", "已完成 %s · %d 步"), span, n)
	default:
		return fmt.Sprintf(tr("Worked for %s · %d steps", "已工作 %s · %d 步"), span, n)
	}
}

// elapsed is how long ago t was, written like a stopwatch: 15s, 24m2s.
func elapsed(t, now time.Time) string {
	return formatSpan(now.Sub(t))
}

// formatSpan writes a span the way a stopwatch reads: seconds under a
// minute, minutes and seconds under an hour, hours and minutes above — 15s,
// 24m2s, 1h2m.
func formatSpan(d time.Duration) string {
	secs := int(d.Seconds() + 0.5)
	if secs < 1 {
		secs = 1
	}
	h, m, sec := secs/3600, (secs%3600)/60, secs%60
	switch {
	case h > 0 && m == 0 && sec == 0:
		return fmt.Sprintf("%dh", h)
	case h > 0 && sec == 0:
		return fmt.Sprintf("%dh%dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh%dm%ds", h, m, sec)
	case m > 0 && sec == 0:
		return fmt.Sprintf("%dm", m)
	case m > 0:
		return fmt.Sprintf("%dm%ds", m, sec)
	default:
		return fmt.Sprintf("%ds", sec)
	}
}

// stepFolded is whether st hides under the turn's fold: every step does
// while the fold is closed, running or finished, except an ask_user step,
// whose question and the person's answer stay in the conversation. A line
// under a step, such as an approval receipt, belongs to the step and folds
// with it.
func stepFolded(st *step, open bool) bool {
	if open {
		return false
	}
	return st.tool != "ask_user"
}

// stepFold is the fold of a turn's steps: closed at first, both while the
// turn runs and once it finished, and opened by pressing the heading row or
// the summary line.
func (a *app) stepFold(t *turn) *ui.Signal[bool] {
	if t.stepsOpen == nil {
		t.stepsOpen = ui.NewSignal(false)
	}
	return t.stepsOpen
}

// stepsToggle is the "Completed in 16s · 4 steps" line under a finished run:
// a chevron and the summary on the process-row text column that open and
// close the steps below. It matches the reasoning fold's title row in height
// and type, so the two folds above a reply read as one pair.
func (a *app) stepsToggle(t *turn, fold *ui.Signal[bool]) {
	label := func() string { return a.workedFor(t, a.now.Get()) }
	ui.ButtonBase().Label(label).
		Tooltip(tr("Show or hide this run's steps", "展开或收起本轮步骤")).
		OnClick(func() { fold.Set(!fold.Peek()) }).
		Style(s.AlignSelf(s.Start), s.MinHeight(28), s.Align(s.Center), s.Justify(s.Start), s.Gap(6), s.Padding(2, 6),
			s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if fold.Get() {
					return kit.ChevronDownIcon
				}
				return kit.ChevronRightIcon
			}).Style(s.FontSize(11), s.TextColor(fgMuted))
			ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		})
}

// runningLine is the status line of a run in flight: how long it has been
// running, the command it is on, and how long that command has taken.
func (a *app) runningLine(t *turn) string {
	line := tr("Working for ", "已运行 ") + elapsed(t.began, a.now.Get())
	steps := t.steps.Peek()
	if len(steps) == 0 {
		return line
	}
	st := steps[len(steps)-1]
	for i := len(steps) - 1; i >= 0; i-- {
		if !steps[i].done.Peek() {
			st = steps[i]
			break
		}
	}
	// A command line often carries a key or token: the status line masks
	// what the audit masker would mask before shortening it.
	what := oneLineText(audit.MaskSecrets(st.lead+st.strong+st.tail, false), 70)
	if what == "" {
		return line
	}
	return line + " · " + what + " (" + st.duration(a.now.Get()) + ")"
}

// meterText is the meter under a turn: how full the context is, the tool
// calls used of the turn's budget, the tokens spent so far, and the cost
// when the model's price is known.
func (a *app) meterText(t *turn) string {
	if t == nil || t.store == nil {
		return ""
	}
	m := t.store.MetaCopy()
	if m.LastContextTokens == 0 && m.InputTokens == 0 && m.OutputTokens == 0 {
		return ""
	}
	var parts []string
	window := a.chatWindow(a.conversationOf(t))
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	if m.LastContextTokens > 0 && window > 0 {
		share := float64(m.LastContextTokens) / float64(window) * 100
		parts = append(parts, fmt.Sprintf(tr("context %.0f%%", "上下文 %.0f%%"), math.Round(share)))
	}
	if used, budget, ok := t.toolMeter(); ok {
		if budget < 0 {
			parts = append(parts, fmt.Sprintf(tr("tools %d", "工具 %d"), used))
		} else {
			parts = append(parts, fmt.Sprintf(tr("tools %d/%d", "工具 %d/%d"), used, budget))
		}
	}
	parts = append(parts, kit.FormatTokens(m.InputTokens+m.OutputTokens)+tr(" tokens", " token"))
	if m.CostKnown {
		if m.CostUSD < 0.01 && m.CostUSD > 0 {
			parts = append(parts, fmt.Sprintf("$%.4f", m.CostUSD))
		} else {
			parts = append(parts, fmt.Sprintf("$%.2f", m.CostUSD))
		}
	}
	return strings.Join(parts, " · ")
}

// messageButton is one of the small buttons of a message: copy, edit, rewind.
func (a *app) messageButton(label string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(22), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)), ui.Animate(kit.PressTransition()),
			s.Pressed(s.Scale(0.94))).
		Children(func() { ui.Icon(ic).Style(s.FontSize(12), s.TextColor(fgMuted)) })
}

// errorNote shows why a run stopped, with a Retry button at the right that
// continues from where it failed: the turn keeps its steps and transcript,
// so nothing already done is thrown away or paid for again.
func (a *app) errorNote(t *turn) {
	ui.Show(func() bool { return t.err.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(12),
			s.Background(bgBubble), s.BorderWidth(1), s.BorderColor(fgDanger)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr("The run stopped", "运行已停止")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgDanger))
				ui.Text(func() string { return audit.MaskSecrets(t.err.Get(), false) }).Style(s.FontSize(12), s.TextColor(fgMuted))
				ui.Text(tr("Check the endpoint, key and model in the settings.", "请在设置中检查接口地址、密钥和模型。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			})
			label := tr("Retry", "重试")
			ui.ButtonBase().Label(label).Tooltip(tr("Continue from where it stopped", "从停止处继续")).
				OnClick(func() { a.retryTurn(t) }).
				Disabled(func() bool { return a.busy.Get() }).
				Style(s.Padding(5, 12), s.Radius(9), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgDanger),
					s.NoShrink(true), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
				Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgDanger), s.MaxLines(1))
				})
		})
	})
}

// retryTurn continues a stopped run from where it failed. The reply turn on
// show keeps its steps and the transcript keeps the prompt and the tool calls
// already completed (runtime.StopTurn wrote them), and the model is asked to
// carry on, so a retry does not discard the work done so far and start the
// task over. Regenerate stays the way to answer the prompt again from scratch.
func (a *app) retryTurn(t *turn) {
	if t == nil || t.mine || t.err.Peek() == "" || !t.done.Peek() || a.busy.Get() {
		return
	}
	c := a.conversationOf(t)
	if c == nil || c.busy {
		return
	}
	if msg := a.pendingSendBlock(c); msg != "" {
		a.toast(msg)
		return
	}
	store := t.store
	if store == nil {
		store = a.ensureStore(c)
	}
	if store == nil {
		a.fail(t, fmt.Errorf("%s", storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。"))))
		return
	}
	t.store = store
	var atts []*attachment
	if t.owner != nil {
		atts = t.owner.atts
	}
	// Clear only what the stopped attempt left on the card (the error line
	// and any partial answer). The steps and the saved transcript stay, and
	// the core's recovery note tells the model which calls already ran.
	t.err.Set("")
	t.done.Set(false)
	t.firstText = time.Time{}
	t.finishedAt = time.Time{}
	if t.text != nil {
		t.text.Set("")
	}
	if t.outcome != nil {
		t.outcome.Set("")
	}
	t.began = time.Now()
	prompt := tr("Please continue the task from where it stopped.", "请从这里继续完成任务。")
	pub := a.startLocalTurn(c, t, "")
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
		a.pinned = true
		a.pinToEnd()
	}
	go func() {
		defer cancel()
		defer a.done(t)
		if err := a.runTurn(ctx, t, prompt, atts); err != nil && ctx.Err() == nil {
			a.fail(t, err)
			if pub != nil {
				pub.Publish(remoteErrorEvent(err))
			}
		}
	}()
}

// streamCursor is the breathing bar after a reply while it is still being
// written. It is an element of its own, and its opacity runs on a
// paint-time animation value (ui.LiveOpacity): the Markdown above it is
// not repainted and no binding runs per frame. NonMotion keeps the breath
// under reduced motion, where only pose and size jump.
func (a *app) streamCursor(t *turn) {
	ui.Show(func() bool {
		return t != nil && t.done != nil && !t.done.Get() && strings.TrimSpace(t.text.Get()) != ""
	}, func() {
		opacity := ui.Keyframes([]ui.Keyframe{
			{At: 0, Value: 1},
			{At: time.Second, Value: 0.25, Ease: ui.EaseInOut},
		}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Alternate: true, NonMotion: true})
		ui.Row().Style(s.Width(s.Fill), s.PaddingTop(1)).Children(func() {
			ui.Box().Style(s.Width(2), s.Height(14), s.Radius(1), s.Background(fgAccent)).
				Style(ui.LiveOpacity(opacity))
		})
	}, nil)
}
