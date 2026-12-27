package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"yy/internal/ui/kit"
)

// hasBackgroundTasks reports whether the chat on show has a local background
// command still running. Every chat is its own: a turn in flight in another
// chat stays in that chat (its sidebar row shows the spinner, and opening it
// shows its own activity strip), never as background work in this one. The
// strip above the composer shows while this chat's command runs; a command
// that ended leaves the strip at once.
func (a *app) hasBackgroundTasks() bool {
	return a.backgroundTaskCounts() > 0
}

// backgroundTaskCounts returns how many items the strip above the composer
// lists: this chat's local background commands still running. Finished
// commands are not counted, so the pill leaves on its own as soon as nothing
// runs.
func (a *app) backgroundTaskCounts() int {
	if a.bgTasks == nil {
		return 0
	}
	active := a.active.Get()
	running := 0
	for _, t := range a.bgTasks.Get() {
		if !t.done && t.convID == active {
			running++
		}
	}
	return running
}

// backgroundCountLine names the count beside the strip's title: how many
// tasks still run.
func backgroundCountLine(running int) string {
	return fmt.Sprintf(tr("%d running", "%d 个运行中"), running)
}

// backgroundTasksView is the strip above the composer for this chat's local
// background commands still running. Folded it is one pill with the title
// and the count; clicking it opens the card that lists them.
func (a *app) backgroundTasksView() {
	ui.Dynamic(func() {
		running := a.backgroundTaskCounts()
		if running == 0 {
			return
		}
		if !a.bgUI.isListOpen() {
			a.backgroundTasksPill(running)
			return
		}
		a.backgroundTasksCard(running)
	})
}

// backgroundTasksPill is the folded strip: one pill with the clock, the
// title and the count, which opens the task list when clicked.
func (a *app) backgroundTasksPill(running int) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.ButtonBase().Label(tr("Expand background tasks", "展开后台任务")).
			Tooltip(tr("Show the background tasks", "查看后台任务")).
			OnClick(func() { a.bgUI.setListOpen(true) }).
			Style(s.Height(30), s.Padding(0, 12), s.Radius(15), s.Gap(6), s.Align(s.Center),
				s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover)),
				ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.97))).
			Children(func() {
				ui.Icon(kit.ClockIcon).Style(s.FontSize(12), s.TextColor(fgMuted))
				ui.Text(tr("Background tasks", "后台任务")).Style(s.FontSize(12), s.TextColor(fgText))
				ui.Text(backgroundCountLine(running)).Style(s.FontSize(12), s.TextColor(fgMuted))
			})
	})
}

// backgroundTasksCard is the opened strip: a header with the clock, the
// title, the count and a button that folds it back to the pill, then one
// row per running command of this chat, each folding its full command line
// open.
func (a *app) backgroundTasksCard(running int) {
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(8, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(kit.ClockIcon).Style(s.FontSize(11), s.TextColor(fgMuted))
			ui.Text(tr("Background tasks", "后台任务")).
				Style(s.FontSize(11), s.TextColor(fgFaint), s.Grow(1), s.MinWidth(0))
			ui.Text(backgroundCountLine(running)).
				Style(s.FontSize(11), s.TextColor(fgFaint))
			a.messageButton(tr("Fold background tasks", "折叠后台任务"), kit.CloseIcon, func() {
				a.bgUI.setListOpen(false)
			})
		})
		ui.For(a.bgTasks, func(t bgTask) int { return t.id }, func(t bgTask) {
			ui.Show(func() bool { return !t.done && t.convID == a.active.Get() }, func() {
				a.backgroundTaskRow(t)
			}, nil)
		})
	})
}

// backgroundTaskRow is one running local background command in the strip:
// its title and state, a chevron, and a stop button. The whole row folds
// the full command line open and shut. A command that ends leaves the
// strip at once, so no finished row waits here to be dismissed.
func (a *app) backgroundTaskRow(t bgTask) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.ButtonBase().
				Label(func() string {
					if a.bgUI.isExpanded(t.id) {
						return tr("Collapse background task: ", "折叠后台任务：") + t.title
					}
					return tr("Expand background task: ", "展开后台任务：") + t.title
				}).
				Tooltip(tr("Show or hide the full command line", "展开或收起完整命令行")).
				OnClick(func() { a.bgUI.toggleExpanded(t.id) }).
				Style(s.Grow(1), s.MinWidth(0), s.Padding(3, 4), s.Radius(8), s.Gap(8), s.Align(s.Center),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
				Children(func() {
					ui.Spinner().Label(tr("Running", "正在运行")).
						Style(s.FontSize(11), s.TextColor(fgAccent))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(t.title).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1), s.MinWidth(0))
						ui.Text(func() string { return taskState(t, a.now.Get()) }).
							Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0))
					})
					ui.Icon(func() *ui.SVG {
						if a.bgUI.isExpanded(t.id) {
							return kit.ChevronUpIcon
						}
						return kit.ChevronDownIcon
					}).Style(s.FontSize(12), s.TextColor(fgMuted))
				})
			a.stopTaskButton(tr("Stop background task: ", "停止后台任务：")+t.title, func() {
				a.stopTask(t.id)
			})
		})
		ui.Show(func() bool { return a.bgUI.isExpanded(t.id) }, func() {
			ui.Text(t.command).Tooltip(t.command).
				Style(s.Width(s.Fill), s.Padding(7, 9), s.Radius(8),
					s.Background(bgField), s.Font("monospace"), s.FontSize(11), s.TextColor(fgMuted),
					s.MaxLines(6), s.MinWidth(0))
		}, nil)
	})
}
