// The Tasks tab of the panel and the opened cards of the background strip:
// the commands bash_async started, with their full command line, state and
// saved output, where each can be stopped or dismissed.
package app

import (
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// bgTasksUI is the panel's Tasks view state, whether the strip above the
// composer lists its tasks, and which strip cards show their command. It is
// zero-value ready: the signals are made on first use.
type bgTasksUI struct {
	focus  *ui.Signal[int]
	open   *ui.Signal[int]
	list   *ui.Signal[bool]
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

// focusSignal is the id of the task the panel highlights: the one whose
// card was clicked.
func (u *bgTasksUI) focusSignal() *ui.Signal[int] {
	if u.focus == nil {
		u.focus = ui.NewSignal(0)
	}
	return u.focus
}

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

// openTaskDetail shows one background task in the panel's Tasks tab: the
// card was clicked, so the panel comes up on its full command line.
func (a *app) openTaskDetail(t bgTask) {
	a.bgUI.focusSignal().Set(t.id)
	a.panel.Set(true)
	a.panelTab.Set(tabTasks)
}

// tasksPanel is the panel's Tasks tab: every background command of the
// window with its full command line, state, saved output, and the buttons
// to stop or dismiss it. The task whose card was clicked is marked.
func (a *app) tasksPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return len(a.bgTasks.Get()) == 0 }, a.tasksEmpty, func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(10, 12)).Children(func() {
					ui.For(a.bgTasks, func(t bgTask) int { return t.id }, func(t bgTask) {
						a.taskDetail(t)
					})
				})
			})
		})
	})
}

// tasksEmpty is what the Tasks tab shows before a background command runs.
func (a *app) tasksEmpty() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
		ui.Icon(kit.ClockIcon).Style(s.FontSize(22), s.TextColor(fgFaint))
		ui.Text(tr("No background tasks", "暂无后台任务")).Style(s.FontSize(12.5), s.TextColor(fgMuted))
		ui.Text(tr("Commands the agent starts in the background show here with their full command line.",
			"Agent 在后台启动的命令会显示在这里，包括完整命令行。")).
			Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(3), s.TextAlign(s.Center))
	})
}

// taskDetail is one background task in the Tasks tab: its title and state,
// the stop or dismiss button, the full command line and where its output
// was saved.
func (a *app) taskDetail(t bgTask) {
	focused := func() bool { return a.bgUI.focusSignal().Get() == t.id }
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(12), s.Gap(8),
		s.Background(bgCard), s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if focused() {
				return fgAccent
			}
			return fgBorder
		})).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return !t.done }, func() {
				ui.Spinner().Label(tr("Running", "正在运行")).
					Style(s.FontSize(11), s.TextColor(fgAccent))
			}, func() {
				ic, col := kit.DoneIcon, fgMuted
				if taskFailed(t) {
					ic, col = kit.CloseIcon, fgDanger
				}
				ui.Icon(ic).Style(s.FontSize(12), s.TextColor(col))
			})
			ui.Text(t.title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			ui.Show(func() bool { return !t.done }, func() {
				a.stopTaskButton(tr("Stop background task: ", "停止后台任务：")+t.title, func() {
					a.stopTask(t.id)
				})
			}, func() {
				a.messageButton(tr("Dismiss background task: ", "移除后台任务：")+t.title, kit.CloseIcon, func() {
					a.dismissTask(t.id)
				})
			})
		})
		ui.Text(func() string { return taskState(t, a.now.Get()) }).
			Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0))
		ui.Text(t.command).Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
			s.Background(bgField), s.Font("monospace"), s.FontSize(11), s.TextColor(fgText))
		ui.Show(func() bool { return t.output != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(shortPath(t.output)).Style(s.FontSize(10.5), s.TextColor(fgFaint),
					s.MaxLines(1), s.Grow(1), s.MinWidth(0))
				a.textButton(tr("Open output", "打开输出"), func() { a.openFile(t.output) })
			})
		}, nil)
	})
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
