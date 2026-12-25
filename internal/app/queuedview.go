package app

import (
	"strconv"

	"yy/internal/audit"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// queuedView is the task queue card: messages typed while the run is in
// flight wait here, each one either a next turn (sent once the run ends) or a
// steer (injected at the next model call). An item folds to one line and
// opens on click; its buttons steer it, put it back into the composer, or
// drop it.
func (a *app) queuedView() {
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(8, 10), s.Gap(4)).Children(func() {
		ui.Text(func() string {
			return tr("Task queue", "任务队列") + " (" + strconv.Itoa(len(a.queued.Get())) + ")"
		}).Style(s.FontSize(11), s.TextColor(fgFaint))
		ui.For(a.queued, func(q queuedMsg) int { return q.id }, func(q queuedMsg) {
			a.queuedItem(q)
		})
	})
}

// queuedItem is one message in the task queue card: its text (click to open
// or fold it), its state, and the actions that steer it, edit it or drop it.
func (a *app) queuedItem(q queuedMsg) {
	status := tr("Queued · sent after this turn", "排队 · 本轮结束后发送")
	if q.kind == queueInject {
		status = tr("Steer · injected at the next model call", "插话 · 下次模型调用时注入")
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		a.queuedToggle(q)
		ui.Text(status).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(0))
		if q.kind != queueInject {
			a.queueButton(tr("Steer: ", "插话：")+oneLineText(q.text, 30), tr("Steer", "插话"), func() {
				a.injectQueued(a.cur, q.id)
			})
		}
		a.queueButton(tr("Edit queued message: ", "编辑排队消息：")+oneLineText(q.text, 30), tr("Edit", "编辑"), func() {
			a.editQueued(a.cur, q.id)
		})
		a.queueButton(tr("Delete queued message: ", "删除排队消息：")+oneLineText(q.text, 30), tr("Delete", "删除"), func() {
			a.dropQueued(a.cur, q.id)
		})
	})
}

// queuedToggle shows the message and opens or folds it: one line while
// folded, the whole text once opened. The open state lives in the queued
// message, so it survives other changes to the queue and is never saved.
func (a *app) queuedToggle(q queuedMsg) {
	label := tr("Expand queued message: ", "展开排队消息：") + oneLineText(q.text, 30)
	ic := kit.ChevronRightIcon
	if q.expanded {
		label = tr("Collapse queued message: ", "折叠排队消息：") + oneLineText(q.text, 30)
		ic = kit.ChevronDownIcon
	}
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() {
		a.toggleQueuedExpanded(a.cur, q.id)
	}).Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Padding(0, 2), s.Radius(6), s.Hover(s.Background(bgFieldHover))).Children(func() {
		ui.Icon(ic).Style(s.FontSize(11), s.TextColor(fgMuted))
		text := ui.Text(audit.MaskSecrets(q.text, false)).Style(s.FontSize(12.5), s.TextColor(fgText),
			s.Shrink(1), s.MinWidth(0))
		if !q.expanded {
			text.Style(s.MaxLines(1))
		}
	})
}

// queueButton is a small labelled button in the queue card; label names the
// item it acts on for assistive tools, text is what shows.
func (a *app) queueButton(label, text string, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Height(24), s.Padding(0, 8), s.Radius(7), s.Align(s.Center),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover)),
			ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.96))).
		Children(func() {
			ui.Text(text).Style(s.FontSize(11.5), s.TextColor(fgText))
		})
}
