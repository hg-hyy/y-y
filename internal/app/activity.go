// The activity strip above the composer: while the chat on show has a reply
// in flight it names the step the agent is on and how long it has taken, a
// self-description that changes every few seconds, and the meter of the
// turn, in one capsule that opens the run's trajectory.
package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// activityCopyWindow is how long one self-description stays before the next.
const activityCopyWindow = 4 * time.Second

// activityCopyPool is the pool of short self-descriptions the strip rotates
// through: nothing about the work itself, just what a long run feels like,
// in the two interface languages.
var activityCopyPool = []struct{ en, zh string }{
	{"Reading between the lines", "正在字里行间找线索"},
	{"Following the thread", "正在顺着线索往下查"},
	{"Checking the details", "正在核对细节"},
	{"Putting the pieces together", "正在把零散的信息拼起来"},
	{"Tracing how things connect", "正在理清前因后果"},
	{"Taking a careful look", "正在仔细看一遍"},
	{"Working through the steps", "正在一步步推进"},
	{"Keeping track of it all", "正在把来龙去脉记下来"},
}

// activityStart is the pool entry a turn starts on: a deterministic hash of
// the turn's id, so the same run always starts on the same words and no
// randomness is involved.
func activityStart(id int) int {
	h := uint64(id)*0x9E3779B97F4A7C15 + 0x165667B19E3779F9
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	return int(h % uint64(len(activityCopyPool)))
}

// activityLine is the self-description a run shows at now: the pool entry
// activityStart picks for its id, advanced by one every activityCopyWindow
// since began, so it changes on a fixed beat and never repeats back to back.
func activityLine(id int, began, now time.Time) string {
	windows := 0
	if d := now.Sub(began); d > 0 {
		windows = int(d / activityCopyWindow)
	}
	n := len(activityCopyPool)
	i := (activityStart(id) + windows) % n
	if i < 0 {
		i += n
	}
	entry := activityCopyPool[i]
	return tr(entry.en, entry.zh)
}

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
// step and its own duration), the rotating self-description and the turn's
// meter when there is one. Pressing it opens the run's trajectory.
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
				ui.Text(func() string {
					return activityLine(t.id, t.began, a.now.Get())
				}).Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(1))
				ui.Show(func() bool { return a.meterText(t) != "" }, func() {
					ui.Text(func() string {
						_ = a.now.Get()
						return a.meterText(t)
					}).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(1))
				}, nil)
			})
	})
}
