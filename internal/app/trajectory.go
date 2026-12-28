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

// trajRunning reports whether a turn is still in flight.
func trajRunning(t *turn) bool {
	return t != nil && (t.done == nil || !t.done.Get())
}

// trajBounds is the time span a turn covers at now: from when it began to
// now while it runs, or to its own end once finished.
func trajBounds(t *turn, now time.Time) (began, end time.Time, running bool, span time.Duration) {
	began = t.began
	if began.IsZero() {
		began = now
	}
	running = trajRunning(t)
	finished := t.finishedAt
	for _, st := range t.steps.Peek() {
		if st != nil && st.doneAt.After(finished) {
			finished = st.doneAt
		}
	}
	end = now
	if !running {
		end = finished
		if end.Before(began) {
			end = began
		}
	}
	if end.Before(began) {
		end = began
	}
	return began, end, running, end.Sub(began)
}

// trajModelRowData is the model's row at now and whether the turn has one:
// the model's time splits at the first answer text into TTFT and decoding,
// and while the run is in flight neither end is invented. Turns rebuilt from
// the transcript have no timing and get no model row.
func trajModelRowData(t *turn, now time.Time) (trajRow, bool) {
	if t == nil {
		return trajRow{}, false
	}
	began, end, running, _ := trajBounds(t, now)
	if t.firstText.IsZero() && t.finishedAt.IsZero() && !running {
		return trajRow{}, false
	}
	row := trajRow{model: true, label: tr("Model", "模型"), started: began}
	first := t.firstText
	switch {
	case first.IsZero() && running:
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
		row.done = !running
		row.ended = end
		row.duration = end.Sub(began)
		row.detail = tr("total ", "共 ") + kit.FormatSpan(row.duration)
	case running:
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
	return row, true
}

// trajStepLabel is a step's one-line label, secrets masked and long text cut.
func trajStepLabel(st *step) string {
	if st == nil {
		return ""
	}
	return oneLineText(audit.MaskSecrets(strings.TrimSpace(st.lead+st.strong+st.tail), false), 90)
}

// trajStepRowData is one step's row at now on the turn's span.
func trajStepRowData(t *turn, st *step, now time.Time) trajRow {
	if st == nil {
		return trajRow{}
	}
	began, _, _, span := trajBounds(t, now)
	row := trajRow{label: trajStepLabel(st), started: st.started, step: st}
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
		if d := st.detail.Peek().resolve(); d.HasFile && d.File != "" {
			row.detail = fmt.Sprintf("+%d -%d · %s", d.Added, d.Removed, row.detail)
		}
	}
	row.offsetFrac, row.widthFrac = trajSpan(row.started, stepEnd, began, span)
	return row
}

// buildTrajectory lays out a turn at now.
func buildTrajectory(t *turn, now time.Time) trajectory {
	var trj trajectory
	if t == nil {
		return trj
	}
	began, _, running, span := trajBounds(t, now)
	trj.began = began
	trj.running = running
	trj.span = span
	if row, ok := trajModelRowData(t, now); ok {
		trj.rows = append(trj.rows, row)
	}
	for _, st := range t.steps.Peek() {
		if st == nil {
			continue
		}
		trj.rows = append(trj.rows, trajStepRowData(t, st, now))
	}
	return trj
}

// trajHasModelRow reports whether the turn shows a model row.
func trajHasModelRow(t *turn) bool {
	if t == nil {
		return false
	}
	return !t.firstText.IsZero() || !t.finishedAt.IsZero() || trajRunning(t)
}

// trajHasRows reports whether the turn has anything to show in the list.
func trajHasRows(t *turn) bool {
	return t != nil && (trajHasModelRow(t) || len(t.steps.Get()) > 0)
}

// openTrajectory shows the trajectory dialog of a turn.
func (a *app) openTrajectory(t *turn) {
	if t == nil || a.trajOpen == nil {
		return
	}
	a.trajTurn = t
	if a.trajScroll != nil {
		a.trajScroll.ScrollTo(0, 0)
	}
	a.trajOpen.Set(true)
}

// trajListHeight is the fixed height of the trajectory list: 420 DIPs, or
// less on a short window so the sheet still fits. It does not grow as steps
// come in, so the dialog stays put while a run is in flight.
func (a *app) trajListHeight() float32 {
	h := float32(420)
	if a.c != nil {
		if room := a.c.Size().Get().Height - 170; room < h {
			h = room
		}
	}
	if h < 160 {
		h = 160
	}
	return h
}

// trajectoryDialog is the run's trajectory as a sheet rising from the
// bottom over the chat column: the model's time and each step as rows with
// a small waterfall of the run beside them. It sits over the chat column,
// as wide as the replies. The rows are made once and their times, details
// and bars are bindings on the clock and the steps, so a running turn keeps
// counting in place without rebuilding the list or losing its scroll.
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
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Run trajectory", "运行轨迹")).
				Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
			ui.Text(func() string {
				if trajRunning(t) {
					return tr("in progress", "进行中")
				}
				return workedFor(t, a.now.Get())
			}).Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
			a.messageButton(tr("Close trajectory", "关闭运行轨迹"), kit.CloseIcon, func() { a.trajOpen.Set(false) })
		})
		ui.Show(func() bool { return !trajHasRows(t) }, func() {
			ui.Text(tr("No steps recorded for this run yet.", "这一轮还没有记录到步骤。")).
				Style(s.FontSize(12), s.TextColor(fgFaint))
		}, nil)
		ui.Show(func() bool { return trajHasRows(t) }, func() {
			ui.ScrollView().TrackScroll(a.trajScroll).
				Style(s.Width(s.Fill), s.Height(func() float32 { return a.trajListHeight() }), s.MinHeight(0)).
				Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.Show(func() bool { return trajHasModelRow(t) }, func() {
							a.trajModelRowView(t)
						}, nil)
						ui.For(t.steps, func(st *step) int { return st.id }, func(st *step) {
							a.trajStepRowView(t, st)
						})
					})
				})
		}, nil)
	})
}

// trajModelRowView draws the model's row of the trajectory. Its state,
// detail, bar and duration follow the clock and the turn.
func (a *app) trajModelRowView(t *turn) {
	rowAt := func() trajRow {
		row, _ := trajModelRowData(t, a.now.Get())
		return row
	}
	bar := func() s.Color {
		if trajRunning(t) {
			return fgAccent
		}
		return fgMuted
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(bar))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(tr("Model", "模型")).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(func() string { return rowAt().detail }).
				Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
		})
		ui.Row().Style(s.Width(110), s.Height(6), s.Radius(3), s.Background(fgLine),
			s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(bar), s.Width(110))
		})
		ui.Text(func() string { return kit.FormatSpan(rowAt().duration) }).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Width(44), s.NoShrink(true))
	})
}

// trajStepRowView draws one step's row of the trajectory: a state dot, the
// label with its detail, a small waterfall bar of the run, and the duration.
// The row is made once; its detail, bar and duration are bindings on the
// clock and the step, so ticking updates them in place.
func (a *app) trajStepRowView(t *turn, st *step) {
	rowAt := func() trajRow {
		if st.done != nil {
			_ = st.done.Get()
		}
		if st.detail != nil {
			_ = st.detail.Get()
		}
		return trajStepRowData(t, st, a.now.Get())
	}
	bar := func() s.Color {
		if st.done != nil && st.done.Get() {
			return fgMuted
		}
		return fgAccent
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(bar))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(trajStepLabel(st)).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(func() string { return rowAt().detail }).
				Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
		})
		ui.Row().Style(s.Width(110), s.Height(6), s.Radius(3), s.Background(fgLine),
			s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(bar),
				s.MarginLeft(func() float32 { return rowAt().offsetFrac * 110 }),
				s.Width(func() float32 { return rowAt().widthFrac * 110 }))
		})
		ui.Text(func() string { return kit.FormatSpan(rowAt().duration) }).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Width(44), s.NoShrink(true))
	})
}
