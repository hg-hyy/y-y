// The run's trajectory: what the turn spent its time on, as a waterfall —
// the model's time split into time to first token and decoding, and every
// step with its start, length and state. A step or a model call still in
// flight shows how long it has been running and never a made-up end.
package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/ui/kit"
)

// trajRow is one bar of the trajectory: the model's time or one step.
type trajRow struct {
	model    bool
	label    string
	detail   string
	running  bool
	done     bool
	started  time.Time
	ended    time.Time // zero while running
	duration time.Duration
	// offsetFrac and widthFrac place the bar on the waterfall, 0 to 1 of
	// the run's span.
	offsetFrac, widthFrac float32
	step                  *step
}

// trajectory is the whole run laid out on one time line.
type trajectory struct {
	began   time.Time
	span    time.Duration
	running bool
	rows    []trajRow
}

// trajSpan places [start, end] on the waterfall of span from began, with a
// minimum width so a very short step stays visible.
func trajSpan(start, end, began time.Time, span time.Duration) (offset, width float32) {
	if span <= 0 {
		return 0, 1
	}
	off := start.Sub(began)
	if off < 0 {
		off = 0
	}
	d := end.Sub(start)
	if d < 0 {
		d = 0
	}
	offset = float32(float64(off) / float64(span))
	width = float32(float64(d) / float64(span))
	if offset > 1 {
		offset = 1
	}
	if width < 0.02 {
		width = 0.02
	}
	if offset+width > 1 {
		if offset > 0.98 {
			offset = 0.98
		}
		width = 1 - offset
	}
	return offset, width
}

// buildTrajectory lays out a turn at now. The model row splits its time at
// the first answer text: TTFT is the wait before it, decode is the time
// after; while the run is in flight neither end is invented. Turns rebuilt
// from the transcript have no timing and get no model row.
func buildTrajectory(t *turn, now time.Time) trajectory {
	var trj trajectory
	if t == nil {
		return trj
	}
	began := t.began
	if began.IsZero() {
		began = now
	}
	trj.began = began
	trj.running = t.done == nil || !t.done.Get()
	finished := t.finishedAt
	for _, st := range t.steps.Peek() {
		if st != nil && st.doneAt.After(finished) {
			finished = st.doneAt
		}
	}
	end := now
	if !trj.running {
		end = finished
		if end.Before(began) {
			end = began
		}
	}
	if end.Before(began) {
		end = began
	}
	trj.span = end.Sub(began)

	if !t.firstText.IsZero() || !t.finishedAt.IsZero() || trj.running {
		row := trajRow{model: true, label: tr("Model", "模型"), started: began}
		first := t.firstText
		switch {
		case first.IsZero() && trj.running:
			// Still waiting for the first token: the time so far is shown
			// as it runs, with no end.
			row.running = true
			row.duration = now.Sub(began)
			if row.duration < 0 {
				row.duration = 0
			}
			row.detail = tr("waiting for the first token · ", "等待首字 · ") + kit.FormatSpan(row.duration)
		case first.IsZero():
			// No first token was recorded: only the total is known.
			row.done = !trj.running
			row.ended = end
			row.duration = end.Sub(began)
			row.detail = tr("total ", "共 ") + kit.FormatSpan(row.duration)
		case trj.running:
			row.running = true
			row.duration = now.Sub(began)
			row.detail = tr("TTFT ", "首字 ") + kit.FormatSpan(first.Sub(began)) +
				tr(" · decoding ", " · 解码 ") + kit.FormatSpan(now.Sub(first))
		default:
			row.done = true
			row.ended = end
			row.duration = end.Sub(began)
			row.detail = tr("TTFT ", "首字 ") + kit.FormatSpan(first.Sub(began)) +
				tr(" · decode ", " · 解码 ") + kit.FormatSpan(end.Sub(first))
		}
		row.offsetFrac, row.widthFrac = 0, 1
		trj.rows = append(trj.rows, row)
	}

	for _, st := range t.steps.Peek() {
		if st == nil {
			continue
		}
		label := oneLineText(audit.MaskSecrets(strings.TrimSpace(st.lead+st.strong+st.tail), false), 90)
		row := trajRow{label: label, started: st.started, step: st}
		done := st.done != nil && st.done.Peek()
		stepEnd := now
		if done {
			stepEnd = st.doneAt
			if stepEnd.Before(st.started) {
				stepEnd = st.started
			}
			row.done = true
			row.ended = stepEnd
			row.duration = stepEnd.Sub(st.started)
			row.detail = kit.FormatSpan(row.duration)
		} else {
			row.running = true
			row.duration = now.Sub(st.started)
			if row.duration < 0 {
				row.duration = 0
			}
			row.detail = tr("running · ", "进行中 · ") + kit.FormatSpan(row.duration)
		}
		if st.detail != nil {
			if d := st.detail.Peek(); d.HasFile && d.File != "" {
				row.detail = fmt.Sprintf("+%d -%d · %s", d.Added, d.Removed, row.detail)
			}
		}
		row.offsetFrac, row.widthFrac = trajSpan(row.started, stepEnd, began, trj.span)
		trj.rows = append(trj.rows, row)
	}
	return trj
}

// openTrajectory shows the trajectory dialog of a turn.
func (a *app) openTrajectory(t *turn) {
	if t == nil || a.trajOpen == nil {
		return
	}
	a.trajTurn = t
	a.trajOpen.Set(true)
}

// trajectoryDialog is the run's trajectory as a sheet rising from the
// bottom over the chat column: the model's time and each step as rows with
// a small waterfall of the run beside them. It sits over the chat column,
// as wide as the replies, and reads the clock so a running turn keeps
// counting without an end.
func (a *app) trajectoryDialog() {
	ui.DialogBase(a.trajOpen, func(back, panel ui.Element) {
		back.Style(s.Background(s.RGBA(0, 0, 0, 0.35)), s.Align(s.Start), s.Justify(s.End))
		panel.Style(s.Width(func() float32 { _, w := a.sheetBox(); return w }),
			s.MarginLeft(func() float32 { l, _ := a.sheetBox(); return l }),
			s.MarginBottom(16),
			s.Padding(18), s.Gap(12), s.Background(bgCard),
			s.Radius(16), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, 0.25)}),
			ui.Animate(kit.FadeTransition()), s.Enter(s.Opacity(0), s.Y(10)), s.Exit(s.Opacity(0), s.Y(10)))
		t := a.trajTurn
		if t == nil {
			return
		}
		ui.DynamicOn(func() time.Time { return a.now.Get() }, func(now time.Time) {
			trj := buildTrajectory(t, now)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Run trajectory", "运行轨迹")).
					Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
				ui.Text(func() string {
					if trj.running {
						return tr("in progress", "进行中")
					}
					return workedFor(t, now)
				}).Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
				a.messageButton(tr("Close trajectory", "关闭运行轨迹"), kit.CloseIcon, func() { a.trajOpen.Set(false) })
			})
			if len(trj.rows) == 0 {
				ui.Text(tr("No steps recorded for this run yet.", "这一轮还没有记录到步骤。")).
					Style(s.FontSize(12), s.TextColor(fgFaint))
				return
			}
			ui.ScrollView().Style(s.MaxHeight(420)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, row := range trj.rows {
						trajRowView(row)
					}
				})
			})
		})
	})
}

// trajRowView draws one row of the trajectory: a state dot, the label with
// its detail (TTFT and decode, or the step's own time), a small waterfall
// bar of the run, and the duration.
func trajRowView(row trajRow) {
	dot := fgMuted
	if row.running {
		dot = fgAccent
	}
	bar := fgMuted
	if row.running {
		bar = fgAccent
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dot), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(row.label).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(row.detail).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
		})
		ui.Row().Style(s.Width(110), s.Height(6), s.Radius(3), s.Background(fgLine),
			s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(bar),
				s.MarginLeft(row.offsetFrac*110), s.Width(row.widthFrac*110))
		})
		ui.Text(kit.FormatSpan(row.duration)).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Width(44), s.NoShrink(true))
	})
}
