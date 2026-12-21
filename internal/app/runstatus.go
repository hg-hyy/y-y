// The run's status block: what the agent is doing, how long it has been
// at it, the meter under a turn, and the breathing cursor of a reply still
// being written.
package app

import (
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
// geometry, then every step of the turn; once it finished, the "Worked for
// 16s · 4 steps" line folds the steps away behind it and opens them again
// on a press. The running line and the meter moved to the activity strip
// above the composer.
func (a *app) status(t *turn) {
	ui.Show(func() bool { return !t.done.Get() || len(t.steps.Get()) > 0 }, func() {
		fold := a.stepFold(t)
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Show(func() bool { return !t.done.Get() }, func() {
				streamRow(func() {
					ui.Spinner().Style(s.FontSize(13), s.TextColor(fgMuted))
				}, func() {
					ui.Text(tr("Looking into it", "正在处理")).
						Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
				}, "", nil, nil)
			}, func() {
				a.stepsToggle(t, fold)
			})
			ui.For(t.steps, func(st *step) int { return st.id }, func(st *step) {
				ui.Show(func() bool { return !stepFolded(st, t.done.Get(), fold.Get()) }, func() { a.stepRow(st) }, nil)
			})
		})
	})
}

// stepFolded is whether st hides under the "Worked for" line: every step of
// a finished turn does once the fold closed, except an ask_user step, whose
// question and the person's answer stay in the conversation.
func stepFolded(st *step, done, open bool) bool {
	if !done || open {
		return false
	}
	if st.tool == "ask_user" || (st.note != nil && st.note.Get() != "") {
		return false
	}
	return true
}

// stepFold is the fold of a turn's steps: closed once the turn finished,
// and always open while it runs, when the steps are what the reply is doing.
func (a *app) stepFold(t *turn) *ui.Signal[bool] {
	if t.stepsOpen == nil {
		t.stepsOpen = ui.NewSignal(false)
	}
	return t.stepsOpen
}

// stepsToggle is the "Worked for 16s · 4 steps" line under a finished run:
// a chevron and the summary on the process-row text column that open and
// close the steps below. It matches the reasoning fold's title row in height
// and type, so the two folds above a reply read as one pair.
func (a *app) stepsToggle(t *turn, fold *ui.Signal[bool]) {
	label := func() string { return workedFor(t, a.now.Get()) }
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

// meterText is the meter under a turn: how full the context is, the tokens
// spent so far, and the cost when the model's price is known.
func (a *app) meterText(t *turn) string {
	if t == nil || t.store == nil {
		return ""
	}
	m := t.store.MetaCopy()
	if m.LastContextTokens == 0 && m.InputTokens == 0 && m.OutputTokens == 0 {
		return ""
	}
	var parts []string
	window := a.model.getWindow()
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	if m.LastContextTokens > 0 && window > 0 {
		share := float64(m.LastContextTokens) / float64(window) * 100
		parts = append(parts, fmt.Sprintf(tr("context %.0f%%", "上下文 %.0f%%"), math.Round(share)))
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

// messageButton is one of the small buttons of a message: copy, edit.
func (a *app) messageButton(label string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(22), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)), ui.Animate(kit.PressTransition()),
			s.Pressed(s.Scale(0.94))).
		Children(func() { ui.Icon(ic).Style(s.FontSize(12), s.TextColor(fgMuted)) })
}

// errorNote shows why a run stopped.
func (a *app) errorNote(t *turn) {
	ui.Show(func() bool { return t.err.Get() != "" }, func() {
		ui.Column().Style(s.Gap(3), s.Padding(10, 12), s.Radius(12), s.Background(bgBubble),
			s.BorderWidth(1), s.BorderColor(fgDanger)).Children(func() {
			ui.Text(tr("The run stopped", "运行已停止")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgDanger))
			ui.Text(func() string { return audit.MaskSecrets(t.err.Get(), false) }).Style(s.FontSize(12), s.TextColor(fgMuted))
			ui.Text(tr("Check the endpoint, key and model in the settings.", "请在设置中检查接口地址、密钥和模型。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		})
	})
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
