package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"yy/internal/ui/kit"
)

// runningTurnOf returns the assistant turn still in flight in the chat, or
// nil when none is.
func runningTurnOf(c *conversation) *turn {
	if c == nil {
		return nil
	}
	for i := len(c.turns) - 1; i >= 0; i-- {
		t := c.turns[i]
		if !t.mine && !t.done.Peek() {
			return t
		}
	}
	return nil
}

// hasBackgroundTasks reports whether any work is running behind the chat on
// show: a turn in flight in another chat, or a local background command.
// The strip above the composer shows while it does.
func (a *app) hasBackgroundTasks() bool {
	active := a.active.Get()
	for _, c := range a.convs.Get() {
		if c.id != active && c.isRunning() {
			return true
		}
	}
	return a.bgTasks != nil && len(a.bgTasks.Get()) > 0
}

// backgroundTaskCounts returns how many items the strip above the composer
// lists and how many of them still run: a turn in flight in another chat,
// or a local background command.
func (a *app) backgroundTaskCounts() (running, total int) {
	active := a.active.Get()
	for _, c := range a.convs.Get() {
		if c.id != active && c.isRunning() {
			running++
			total++
		}
	}
	if a.bgTasks != nil {
		for _, t := range a.bgTasks.Get() {
			total++
			if !t.done {
				running++
			}
		}
	}
	return running, total
}

// backgroundCountLine names the count beside the strip's title: how many
// tasks still run, or how many ended and wait to be dismissed.
func backgroundCountLine(running, total int) string {
	if running > 0 {
		return fmt.Sprintf(tr("%d running", "%d 个运行中"), running)
	}
	return fmt.Sprintf(tr("%d finished", "%d 个已结束"), total)
}

// backgroundTasksView is the strip above the composer for work running
// behind the chat on show: a turn in flight in another chat, or a local
// background command. Folded it is one pill with the title and the count;
// clicking it opens the card that lists every task.
func (a *app) backgroundTasksView() {
	ui.Dynamic(func() {
		running, total := a.backgroundTaskCounts()
		if total == 0 {
			return
		}
		if !a.bgUI.isListOpen() {
			a.backgroundTasksPill(running, total)
			return
		}
		a.backgroundTasksCard(running, total)
	})
}

// backgroundTasksPill is the folded strip: one pill with the clock, the
// title and the count, which opens the task list when clicked.
func (a *app) backgroundTasksPill(running, total int) {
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
				ui.Text(backgroundCountLine(running, total)).Style(s.FontSize(12), s.TextColor(fgMuted))
			})
	})
}

// backgroundTasksCard is the opened strip: a header with the clock, the
// title, the count and a button that folds it back to the pill, then one
// row per task.
func (a *app) backgroundTasksCard(running, total int) {
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(8, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(kit.ClockIcon).Style(s.FontSize(11), s.TextColor(fgMuted))
			ui.Text(tr("Background tasks", "后台任务")).
				Style(s.FontSize(11), s.TextColor(fgFaint), s.Grow(1), s.MinWidth(0))
			ui.Text(backgroundCountLine(running, total)).
				Style(s.FontSize(11), s.TextColor(fgFaint))
			a.messageButton(tr("Fold background tasks", "折叠后台任务"), kit.CloseIcon, func() {
				a.bgUI.setListOpen(false)
			})
		})
		ui.For(a.convs, func(c *conversation) int { return c.id }, func(c *conversation) {
			ui.Show(func() bool { return c.id != a.active.Get() && c.isRunning() }, func() {
				a.backgroundChatRow(c)
			}, nil)
		})
		ui.For(a.bgTasks, func(t bgTask) int { return t.id }, func(t bgTask) {
			a.backgroundTaskRow(t)
		})
	})
}

// backgroundChatRow is one chat whose turn is running behind the chat on
// show: its name, how long it has run and what it is on, a click to open it,
// and a stop button. A running turn still calls the model, so the row says
// it is using tokens; a local command does not.
func (a *app) backgroundChatRow(c *conversation) {
	title := convTitle(c.title.Peek())
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.ButtonBase().Label(tr("Open background chat: ", "打开后台聊天：")+title).
			OnClick(func() { a.openConversation(c) }).
			Style(s.Grow(1), s.MinWidth(0), s.Padding(3, 4), s.Radius(8), s.Gap(8), s.Align(s.Center),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Spinner().Label(tr("Running", "正在运行")).
					Style(s.FontSize(11), s.TextColor(fgAccent))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(func() string { return convTitle(c.title.Get()) }).
						Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1), s.MinWidth(0))
					ui.Text(func() string {
						line := tr("Starting…", "正在启动…")
						if t := runningTurnOf(c); t != nil {
							line = a.runningLine(t)
						}
						return tr("Still using tokens · ", "仍在消耗 token · ") + line
					}).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0))
				})
			})
		a.stopTaskButton(tr("Stop background chat: ", "停止后台聊天：")+title, func() {
			a.stopBackgroundChat(c)
		})
	})
}

// stopBackgroundChat cancels the turn in flight in a chat that is not on
// show. The chat stays open; its turn ends the way a stopped turn does.
func (a *app) stopBackgroundChat(c *conversation) {
	if c == nil || !c.isRunning() {
		return
	}
	a.cancelRun(c.id)
}

// backgroundTaskRow is one local background command in the strip: its title
// and state while it runs with a stop button; once it ended, a dismiss
// button takes it off the strip. Clicking the row shows the command in the
// panel's Tasks tab; the chevron folds the command line open and shut here.
func (a *app) backgroundTaskRow(t bgTask) {
	ic, col := kit.DoneIcon, fgMuted
	if taskFailed(t) {
		ic, col = kit.CloseIcon, fgDanger
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.ButtonBase().Label(tr("Open background task: ", "打开后台任务：")+t.title).
				OnClick(func() { a.openTaskDetail(t) }).
				Style(s.Grow(1), s.MinWidth(0), s.Padding(3, 4), s.Radius(8), s.Gap(8), s.Align(s.Center),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
				Children(func() {
					ui.Show(func() bool { return !t.done }, func() {
						ui.Spinner().Label(tr("Running", "正在运行")).
							Style(s.FontSize(11), s.TextColor(fgAccent))
					}, func() {
						ui.Icon(ic).Style(s.FontSize(11), s.TextColor(col))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(t.title).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1), s.MinWidth(0))
						ui.Text(func() string { return taskState(t, a.now.Get()) }).
							Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0))
					})
				})
			a.taskFoldButton(t)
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
		ui.Show(func() bool { return a.bgUI.isExpanded(t.id) }, func() {
			ui.Text(t.command).Style(s.Width(s.Fill), s.Padding(7, 9), s.Radius(8),
				s.Background(bgField), s.Font("monospace"), s.FontSize(11), s.TextColor(fgMuted),
				s.MaxLines(3), s.MinWidth(0))
		}, nil)
	})
}

// taskFoldButton opens and folds a background task's command line in the
// strip.
func (a *app) taskFoldButton(t bgTask) {
	ui.ButtonBase().
		Label(func() string {
			if a.bgUI.isExpanded(t.id) {
				return tr("Collapse background task: ", "折叠后台任务：") + t.title
			}
			return tr("Expand background task: ", "展开后台任务：") + t.title
		}).
		Tooltip(tr("Show or hide the command line", "展开或收起命令行")).
		OnClick(func() { a.bgUI.toggleExpanded(t.id) }).
		Style(s.Width(24), s.Height(24), s.Radius(8), s.NoShrink(true), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.bgUI.isExpanded(t.id) {
					return kit.ChevronUpIcon
				}
				return kit.ChevronDownIcon
			}).Style(s.FontSize(12), s.TextColor(fgMuted))
		})
}
