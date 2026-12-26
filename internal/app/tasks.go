// The background strip's view state above the composer, and the buttons
// it shares: the strip lists the work still running behind the chat on
// show (a turn in another chat or a local background command) and folds
// each command's full line open. A command that ends leaves the strip at
// once; the task itself stays in the registry async.go keeps for
// task_status.
package app

import (
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// bgTasksUI is the strip's view state: whether it lists its tasks, and
// which task cards show their full command. It is zero-value ready: the
// signals are made on first use.
type bgTasksUI struct {
	list   *ui.Signal[bool]
	open   *ui.Signal[int]
	opened map[int]bool
}

// listSignal reports whether the strip lists its tasks. The strip starts
// folded, showing only its title, and opens when that title is clicked.
func (u *bgTasksUI) listSignal() *ui.Signal[bool] {
	if u.list == nil {
		u.list = ui.NewSignal(false)
	}
	return u.list
}

// isListOpen reports whether the strip lists its tasks.
func (u *bgTasksUI) isListOpen() bool { return u.listSignal().Get() }

// setListOpen folds the strip to its title or opens its task list.
func (u *bgTasksUI) setListOpen(open bool) { u.listSignal().Set(open) }

// openSignal counts the changes of the opened strip cards, so the strip
// rebuilds when one opens or folds.
func (u *bgTasksUI) openSignal() *ui.Signal[int] {
	if u.open == nil {
		u.open = ui.NewSignal(0)
	}
	return u.open
}

// isExpanded reports whether the strip card of task id shows its command.
func (u *bgTasksUI) isExpanded(id int) bool {
	u.openSignal().Get()
	return u.opened[id]
}

// toggleExpanded opens or folds the strip card of task id.
func (u *bgTasksUI) toggleExpanded(id int) {
	u.openSignal().Get()
	if u.opened == nil {
		u.opened = map[int]bool{}
	}
	if u.opened[id] {
		delete(u.opened, id)
	} else {
		u.opened[id] = true
	}
	u.openSignal().Set(u.openSignal().Peek() + 1)
}

// stopTaskButton stops a background task or chat: a labelled button, big
// enough to hit, with the stop icon and the word Stop.
func (a *app) stopTaskButton(label string, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Height(28), s.Padding(0, 10), s.Radius(8), s.Gap(6), s.Align(s.Center),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover)),
			ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.96))).
		Children(func() {
			ui.Icon(kit.StopIcon).Style(s.FontSize(11), s.TextColor(fgMuted))
			ui.Text(tr("Stop", "停止")).Style(s.FontSize(12), s.TextColor(fgText))
		})
}

// textButton is a small labelled button, for actions beside a line of text.
func (a *app) textButton(label string, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Height(26), s.Padding(0, 10), s.Radius(8), s.Align(s.Center),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(label).Style(s.FontSize(11.5), s.TextColor(fgText))
		})
}
