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
// steer (injected at the next model call). The chevron in the card's top
// right corner folds the card to its title; an item folds to one line and
// opens on click, and its icon actions steer it, put it back into the
// composer, or drop it.
func (a *app) queuedView() {
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(8, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Text(func() string {
				return tr("Task queue", "任务队列") + " (" + strconv.Itoa(len(a.queued.Get())) + ")"
			}).Style(s.FontSize(11), s.TextColor(fgFaint))
			a.queueFoldButton()
		})
		ui.Show(func() bool { return !a.queueFolded.Get() }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.For(a.queued, func(q queuedMsg) int { return q.id }, func(q queuedMsg) {
					a.queuedItem(q)
				})
			})
		}, nil)
	})
}

// queueFoldButton is the round chevron in the card's top right corner:
// pointing down while the list shows, right once the card is folded to its
// title.
func (a *app) queueFoldButton() {
	label := func() string {
		if a.queueFolded.Get() {
			return tr("Expand task queue", "展开任务队列")
		}
		return tr("Fold task queue", "折叠任务队列")
	}
	ui.ButtonBase().Label(func() string { return label() }).Tooltip(func() string { return label() }).
		OnClick(func() { a.queueFolded.Set(!a.queueFolded.Get()) }).
		Style(s.Width(22), s.Height(22), s.Radius(11), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if a.queueFolded.Get() {
					return s.Transparent
				}
				return bgField
			}), s.Hover(s.Background(bgFieldHover)),
			ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.94))).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.queueFolded.Get() {
					return kit.ChevronRightIcon
				}
				return kit.ChevronDownIcon
			}).Style(s.FontSize(12), s.TextColor(fgMuted))
		})
}

// queuedItem is one message in the task queue card: its text (left aligned,
// click to open or fold it), its state, and the icon actions that steer it,
// edit it or drop it.
func (a *app) queuedItem(q queuedMsg) {
	status := tr("Queued · sent after this turn", "排队 · 本轮结束后发送")
	if q.kind == queueInject {
		status = tr("Steer · injected at the next model call", "插话 · 下次模型调用时注入")
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		a.queuedToggle(q)
		ui.Text(status).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(0))
		if q.kind != queueInject {
			a.queueAction(tr("Steer: ", "插话：")+oneLineText(q.text, 30), tr("Steer", "插话"), kit.ArrowUpIcon, func() {
				a.injectQueued(a.cur, q.id)
			})
		}
		a.queueAction(tr("Edit queued message: ", "编辑排队消息：")+oneLineText(q.text, 30), "", kit.EditIcon, func() {
			a.editQueued(a.cur, q.id)
		})
		a.queueAction(tr("Delete queued message: ", "删除排队消息：")+oneLineText(q.text, 30), "", kit.CloseIcon, func() {
			a.dropQueued(a.cur, q.id)
		})
	})
}

// queuedToggle shows the message and opens or folds it: one line while
// folded, the whole text once opened, starting at the left edge of the card.
// The open state lives in the queued message, so it survives other changes
// to the queue and is never saved.
func (a *app) queuedToggle(q queuedMsg) {
	label := tr("Expand queued message: ", "展开排队消息：") + oneLineText(q.text, 30)
	if q.expanded {
		label = tr("Collapse queued message: ", "折叠排队消息：") + oneLineText(q.text, 30)
	}
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() {
		a.toggleQueuedExpanded(a.cur, q.id)
	}).Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Padding(0, 2), s.Radius(6),
		s.Hover(s.Background(bgFieldHover))).Children(func() {
		text := ui.Text(audit.MaskSecrets(q.text, false)).Style(s.FontSize(12.5), s.TextColor(fgText),
			s.Shrink(1), s.MinWidth(0))
		if !q.expanded {
			text.Style(s.MaxLines(1))
		}
	})
}

// queueAction is one icon action on a queued message, plain until hovered
// like the message action row; an optional short text follows the icon.
// label names the item it acts on for assistive tools.
func (a *app) queueAction(label, text string, ic *ui.SVG, fn func()) {
	st := s.Of(s.Height(24), s.Radius(7), s.Gap(4), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover)),
		ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.96)))
	if text == "" {
		st = s.Of(st, s.Width(24), s.Justify(s.Center))
	} else {
		st = s.Of(st, s.Padding(0, 6))
	}
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).Style(st).Children(func() {
		ui.Icon(ic).Style(s.FontSize(12.5), s.TextColor(fgMuted))
		if text != "" {
			ui.Text(text).Style(s.FontSize(11.5), s.TextColor(fgText))
		}
	})
}
