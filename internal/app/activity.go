// The activity strip above the composer: while the chat on show has a reply
// in flight it names the step the agent is on and how long it has taken, and
// the meter of the turn, in one capsule that opens the run's trajectory.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// activeTurn is the reply of the chat on show still in flight, nil when
// none is: the turn the activity strip speaks for.
func (a *app) activeTurn() *turn {
	if a.cur == nil {
		return nil
	}
	turns := a.turns.Get()
	for i := len(turns) - 1; i >= 0; i-- {
		t := turns[i]
		if t.mine || t.done == nil || t.done.Get() {
			continue
		}
		return t
	}
	return nil
}

// activityStrip is the capsule above the composer while a reply is in
// flight. It is one line: a spinner, the running line (elapsed time, the
// step and its own duration) and the turn's meter when there is one.
// Pressing it opens the run's trajectory.
func (a *app) activityStrip() {
	ui.DynamicOn(func() *turn { return a.activeTurn() }, func(t *turn) {
		if t == nil {
			return
		}
		ui.ButtonBase().Label(tr("Run activity", "运行活动")).
			Tooltip(tr("Open the run's trajectory", "查看本轮运行轨迹")).
			OnClick(func() { a.openTrajectory(t) }).
			Style(s.Width(s.Fill), s.MinHeight(32), s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
				s.Padding(5, 12), s.Radius(14), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
			Children(func() {
				ui.Spinner().Style(s.FontSize(12), s.TextColor(fgMuted))
				ui.Text(func() string {
					_ = a.now.Get()
					return a.runningLine(t)
				}).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
				ui.Show(func() bool { return a.meterText(t) != "" }, func() {
					ui.Text(func() string {
						_ = a.now.Get()
						return a.meterText(t)
					}).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(1))
				}, nil)
			})
	})
}
