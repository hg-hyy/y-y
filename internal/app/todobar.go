// The todo bar above the composer: the chat's todo list from the todo
// extension, folded into one line (done/total and the item in progress)
// that opens the full list on click. The open state lives in the window,
// so the choice stays as the person left it across chats and turns.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/agent/harness/todo"

	"yy/internal/ui/kit"
)

// todoItem is one item of the todo extension's list.
type todoItem = todo.Item

// todos returns the chat's todo list from the todo extension provider: nil
// while the extension is off or the chat has no session yet. It may be
// called from any goroutine; the provider serializes its session state.
func (m *model) todos(conv int) []todoItem {
	m.mu.Lock()
	p, sess := m.todo, m.sessions[conv]
	m.mu.Unlock()
	if p == nil || sess == nil {
		return nil
	}
	return p.AllTodos(sess)
}

// refreshTodos brings the todo bar up to date with the chat on show. It
// runs on the UI goroutine, where the bar's signal may be written.
func (a *app) refreshTodos() {
	if a.todos == nil {
		return
	}
	if a.cur == nil {
		a.todos.Set(nil)
		return
	}
	a.todos.Set(a.chatModel(a.cur).todos(a.cur.id))
}

// todoCounts returns how many items are complete and how many there are.
func todoCounts(items []todoItem) (done, total int) {
	for _, it := range items {
		if it.IsComplete {
			done++
		}
	}
	return done, len(items)
}

// todoCurrent is the title of the first item still open: the work in
// progress, or empty when every item is complete.
func todoCurrent(items []todoItem) string {
	for _, it := range items {
		if !it.IsComplete {
			return it.Title
		}
	}
	return ""
}

// todoSummary is the bar's one line: "3/7 · In progress: run tests" while
// an item is open, "7/7 · All done" once every item is complete.
func todoSummary(items []todoItem) string {
	done, total := todoCounts(items)
	line := itoa(done) + "/" + itoa(total) + " · "
	if cur := todoCurrent(items); cur != "" {
		return line + tr("In progress: ", "正在：") + cur
	}
	return line + tr("All done", "全部完成")
}

// todoBar is the folded todo bar above the composer: a summary line that
// opens and folds the full list. Nothing shows while the chat has no todos.
func (a *app) todoBar() {
	ui.Dynamic(func() {
		items := a.todos.Get()
		if len(items) == 0 {
			return
		}
		open := a.todoOpen.Get()
		ui.Column().Style(s.Width(s.Fill), s.Background(bgCard), s.BorderWidth(1),
			s.BorderColor(fgLine), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.ButtonBase().Label(tr("Todo list", "待办列表")).
				Tooltip(func() string {
					if a.todoOpen.Get() {
						return tr("Fold the todo list", "折叠待办列表")
					}
					return tr("Open the todo list", "展开待办列表")
				}()).
				OnClick(func() { a.todoOpen.Set(!a.todoOpen.Peek()) }).
				Style(s.Width(s.Fill), s.MinHeight(32), s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
					s.Padding(5, 12), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
				Children(func() {
					ui.Icon(kit.DoneIcon).Style(s.FontSize(12), s.TextColor(fgMuted))
					ui.Text(todoSummary(items)).Style(s.FontSize(12), s.TextColor(fgMuted),
						s.MaxLines(1), s.Grow(1), s.MinWidth(0))
					ui.Icon(func() *ui.SVG {
						if open {
							return kit.ChevronDownIcon
						}
						return kit.ChevronRightIcon
					}).Style(s.FontSize(11), s.TextColor(fgFaint))
				})
			ui.Show(func() bool { return a.todoOpen.Get() }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(0, 12, 8, 12)).Children(func() {
					for _, it := range items {
						todoRow(it)
					}
				})
			}, nil)
		})
	})
}

// todoRow is one item of the unfolded list: a check for a completed item
// or an open circle for one still to do, its title and its description.
func todoRow(it todoItem) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(14), s.Height(14), s.Margin(2, 0, 0, 0), s.Radius(7),
			s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1.5),
			s.BorderColor(func() s.Color {
				if it.IsComplete {
					return fgMuted
				}
				return fgFaint
			})).Children(func() {
			if it.IsComplete {
				ui.Icon(kit.DoneIcon).Style(s.FontSize(9), s.TextColor(fgMuted))
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(it.Title).Style(s.FontSize(12), s.MaxLines(2),
				s.TextColor(func() s.Color {
					if it.IsComplete {
						return fgFaint
					}
					return fgText
				}))
			if it.Description != "" {
				ui.Text(it.Description).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(2))
			}
		})
	})
}
