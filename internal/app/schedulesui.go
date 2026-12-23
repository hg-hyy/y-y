// The schedules page: a window for the timed prompts /schedule keeps, with
// a card per schedule to switch it on or off, run it now, edit it or delete
// it, and the history of its runs.
package app

import (
	"strings"
	"time"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The tabs and filters of the schedules page.
const (
	schedTabList = iota
	schedTabRuns
)

const (
	schedFilterAll = iota
	schedFilterOn
	schedFilterOff
)

// schedulesUI is the schedules page's state. It is zero-value ready: the
// signals are made on first use.
type schedulesUI struct {
	open     *ui.Signal[bool]
	tab      *ui.Signal[int]
	filter   *ui.Signal[int]
	editOpen *ui.Signal[bool]
	editID   *ui.Signal[int]
	formKind *ui.Signal[string]
	formWhen *ui.Signal[string]
	formText *ui.Signal[string]
	formSame *ui.Signal[bool]
	formNote *ui.Signal[string]
	rev      *ui.Signal[int]
}

func (u *schedulesUI) openSignal() *ui.Signal[bool] {
	if u.open == nil {
		u.open = ui.NewSignal(false)
	}
	return u.open
}

func (u *schedulesUI) tabSignal() *ui.Signal[int] {
	if u.tab == nil {
		u.tab = ui.NewSignal(schedTabList)
	}
	return u.tab
}

func (u *schedulesUI) filterSignal() *ui.Signal[int] {
	if u.filter == nil {
		u.filter = ui.NewSignal(schedFilterAll)
	}
	return u.filter
}

func (u *schedulesUI) editOpenSignal() *ui.Signal[bool] {
	if u.editOpen == nil {
		u.editOpen = ui.NewSignal(false)
	}
	return u.editOpen
}

func (u *schedulesUI) editIDSignal() *ui.Signal[int] {
	if u.editID == nil {
		u.editID = ui.NewSignal(0)
	}
	return u.editID
}

func (u *schedulesUI) formKindSignal() *ui.Signal[string] {
	if u.formKind == nil {
		u.formKind = ui.NewSignal("every")
	}
	return u.formKind
}

func (u *schedulesUI) formWhenSignal() *ui.Signal[string] {
	if u.formWhen == nil {
		u.formWhen = ui.NewSignal("")
	}
	return u.formWhen
}

func (u *schedulesUI) formTextSignal() *ui.Signal[string] {
	if u.formText == nil {
		u.formText = ui.NewSignal("")
	}
	return u.formText
}

func (u *schedulesUI) formSameSignal() *ui.Signal[bool] {
	if u.formSame == nil {
		u.formSame = ui.NewSignal(false)
	}
	return u.formSame
}

func (u *schedulesUI) formNoteSignal() *ui.Signal[string] {
	if u.formNote == nil {
		u.formNote = ui.NewSignal("")
	}
	return u.formNote
}

// revSignal counts the changes of the list and its history, so the page
// redraws after a schedule is added, switched, removed or run.
func (u *schedulesUI) revSignal() *ui.Signal[int] {
	if u.rev == nil {
		u.rev = ui.NewSignal(0)
	}
	return u.rev
}

// changed tells the page the schedules changed.
func (u *schedulesUI) changed() {
	u.revSignal().Update(func(n int) int { return n + 1 })
}

// openSchedulesPage shows the schedules page.
func (a *app) openSchedulesPage() {
	a.schedUI.editOpenSignal().Set(false)
	a.schedUI.changed()
	a.schedUI.openSignal().Set(true)
}

// schedulesDialog is the schedules page: its tabs, the filter of the list,
// the cards, the run history, and the form for a new or edited schedule.
func (a *app) schedulesDialog() {
	u := &a.schedUI
	ui.Dialog(u.openSignal(), func(panel ui.Element) {
		panel.Style(s.Width(860), s.MaxWidth(860), s.Height(600), s.Padding(0), s.Gap(0), s.Background(bgCard),
			s.Radius(18), s.BorderWidth(1), s.BorderColor(fgLine), s.Overflow(s.Clip))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Align(s.Center), s.Gap(4),
				s.Padding(0, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).Children(func() {
				a.schedTabButton(tr("Schedules", "定时任务"), schedTabList)
				a.schedTabButton(tr("Run history", "运行记录"), schedTabRuns)
				ui.Spacer()
				ui.ButtonBase().Label(tr("Close", "关闭")).Tooltip(tr("Close", "关闭")).
					OnClick(func() { u.openSignal().Set(false) }).
					Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(bgField))).
					Children(func() { ui.Icon(kit.CloseIcon).Style(s.FontSize(13), s.TextColor(fgMuted)) })
			})
			ui.Show(func() bool { return u.editOpenSignal().Get() }, a.scheduleForm, func() {
				ui.Show(func() bool { return u.tabSignal().Get() == schedTabRuns }, a.scheduleRunsView, a.scheduleListView)
			})
		})
	})
}

// schedTabButton is one tab of the schedules page's header.
func (a *app) schedTabButton(label string, tab int) {
	active := func() bool { return a.schedUI.tabSignal().Get() == tab && !a.schedUI.editOpenSignal().Get() }
	ui.ButtonBase().Label(label).OnClick(func() {
		a.schedUI.tabSignal().Set(tab)
		a.schedUI.editOpenSignal().Set(false)
	}).
		Style(s.Height(28), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if active() {
					return bgFieldHover
				}
				return s.Transparent
			}), s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if active() {
					return fgText
				}
				return fgMuted
			}))
		})
}

// scheduleCounts is how many schedules there are, how many are on and how
// many are paused.
func (a *app) scheduleCounts() (all, on, off int) {
	for _, s := range a.schedules {
		all++
		if s.Enabled {
			on++
		} else {
			off++
		}
	}
	return all, on, off
}

// scheduleListView is the page's list: the filter row with the counts, then
// a card per schedule.
func (a *app) scheduleListView() {
	u := &a.schedUI
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 16)).Children(func() {
			ui.Dynamic(func() {
				_ = u.revSignal().Get()
				all, on, off := a.scheduleCounts()
				a.schedFilterChip(tr("All", "全部"), all, schedFilterAll)
				a.schedFilterChip(tr("Active", "进行中"), on, schedFilterOn)
				a.schedFilterChip(tr("Paused", "已暂停"), off, schedFilterOff)
			})
			ui.Spacer()
			ui.PrimaryButton(tr("New", "新建")).OnClick(func() { a.openScheduleForm(0) })
		})
		ui.Dynamic(func() {
			_ = u.revSignal().Get()
			list := a.visibleSchedules()
			if len(list) == 0 {
				a.schedulesEmpty()
				return
			}
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 16, 16, 16)).Children(func() {
					for _, s := range list {
						a.scheduleCard(s)
					}
				})
			})
		})
	})
}

// schedFilterChip is one filter of the list with its count; a press picks it.
func (a *app) schedFilterChip(label string, n, filter int) {
	active := func() bool { return a.schedUI.filterSignal().Get() == filter }
	text := label + " (" + itoa(n) + ")"
	ui.ButtonBase().Label(text).OnClick(func() { a.schedUI.filterSignal().Set(filter) }).
		Style(s.Height(26), s.Padding(0, 10), s.Radius(999), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover)),
			s.Background(func() s.Color {
				if active() {
					return bgFieldHover
				}
				return bgField
			})).
		Children(func() {
			ui.Text(text).Style(s.FontSize(12), s.TextColor(func() s.Color {
				if active() {
					return fgText
				}
				return fgMuted
			}))
		})
}

// visibleSchedules is the schedules the filter keeps.
func (a *app) visibleSchedules() []schedule {
	f := a.schedUI.filterSignal().Get()
	out := make([]schedule, 0, len(a.schedules))
	for _, s := range a.schedules {
		switch f {
		case schedFilterOn:
			if !s.Enabled {
				continue
			}
		case schedFilterOff:
			if s.Enabled {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// schedulesEmpty is what the list shows when there is no schedule to show.
func (a *app) schedulesEmpty() {
	msg := tr("No scheduled prompts yet. Press New to add one.",
		"还没有定时任务。点击「新建」添加一个。")
	if len(a.schedules) > 0 {
		msg = tr("No schedule matches this filter.", "此筛选下没有定时任务。")
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
		ui.Icon(kit.ClockIcon).Style(s.FontSize(22), s.TextColor(fgFaint))
		ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(fgMuted))
	})
}

// scheduleTitle is a schedule's one-line title: its prompt's first line.
func scheduleTitle(s schedule) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(s.Prompt), "\n", 2)[0])
	if line == "" {
		line = s.whenText()
	}
	return oneLineText(line, 60)
}

// scheduleDesc is the rest of a schedule's prompt, for the card's second
// line; empty when the title already says it all.
func scheduleDesc(s schedule) string {
	text := strings.TrimSpace(s.Prompt)
	lines := strings.SplitN(text, "\n", 2)
	if len(lines) > 1 {
		return oneLineText(strings.TrimSpace(lines[1]), 120)
	}
	if len([]rune(text)) > 60 {
		return text
	}
	return ""
}

// scheduleCard is one schedule: its title and switch, its description, its
// timing and state, and the buttons to run, edit or delete it.
func (a *app) scheduleCard(sc schedule) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8), s.Radius(12),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(scheduleTitle(sc)).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			a.schedSwitch(sc)
		})
		ui.Show(func() bool { return scheduleDesc(sc) != "" }, func() {
			ui.Text(scheduleDesc(sc)).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(2))
		}, nil)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(kit.ClockIcon).Style(s.FontSize(12), s.TextColor(fgFaint))
			ui.Text(sc.whenText()).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			ui.Text(func() string {
				if sc.Enabled {
					return tr("Active", "进行中")
				}
				return tr("Paused", "已暂停")
			}).Style(s.FontSize(11.5), s.TextColor(func() s.Color {
				if sc.Enabled {
					return fgAccent
				}
				return fgFaint
			}))
			ui.Spacer()
			a.textButton(tr("Run now", "立即运行"), func() { a.scheduleRunByID(sc.ID) })
			a.textButton(tr("Edit", "编辑"), func() { a.openScheduleForm(sc.ID) })
			a.textButton(tr("Delete", "删除"), func() { a.scheduleDelete(sc.ID) })
		})
	})
}

// schedSwitch is the card's on/off switch: on runs the schedule, off pauses
// it.
func (a *app) schedSwitch(sc schedule) {
	label := tr("Pause schedule: ", "暂停定时任务：") + scheduleTitle(sc)
	if !sc.Enabled {
		label = tr("Start schedule: ", "启用定时任务：") + scheduleTitle(sc)
	}
	ui.ButtonBase().Label(label).Tooltip(label).
		OnClick(func() { a.scheduleSetEnabled(sc.ID, !sc.Enabled) }).
		Style(s.Width(36), s.Height(20), s.Radius(10), s.NoShrink(true), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if sc.Enabled {
					return fgAccent
				}
				return fgLine
			})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			knob := r.H - 4
			x := r.X + 2
			if sc.Enabled {
				x = r.X + r.W - knob - 2
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: knob, H: knob}, s.Hex("#FFFFFF"), knob/2)
		})
}

// scheduleRunsView lists the run history, newest first.
func (a *app) scheduleRunsView() {
	ui.Dynamic(func() {
		_ = a.schedUI.revSignal().Get()
		if len(a.schedRuns) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Icon(kit.ClockIcon).Style(s.FontSize(22), s.TextColor(fgFaint))
				ui.Text(tr("No runs yet", "还没有运行记录")).Style(s.FontSize(12.5), s.TextColor(fgMuted))
			})
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12, 16)).Children(func() {
				for _, r := range a.schedRuns {
					a.scheduleRunRow(r)
				}
			})
		})
	})
}

// scheduleRunRow is one run of the history: its prompt, when it ran and how
// it ended.
func (a *app) scheduleRunRow(r scheduleRun) {
	ok := r.Status == "ok"
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.Radius(10),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		if ok {
			ui.Icon(kit.DoneIcon).Style(s.FontSize(12), s.TextColor(fgStepAdd))
		} else {
			ui.Icon(kit.CloseIcon).Style(s.FontSize(12), s.TextColor(fgDanger))
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(oneLineText(r.Prompt, 80)).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
			detail := scheduleTime(r.At) + " · " + tr("ran", "已运行")
			if !ok {
				detail = scheduleTime(r.At) + " · " + tr("skipped: ", "已跳过：") + r.Detail
			}
			ui.Text(detail).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
		})
	})
}

// scheduleIndex is the position of the schedule with id, or -1.
func (a *app) scheduleIndex(id int) int {
	for i := range a.schedules {
		if a.schedules[i].ID == id {
			return i
		}
	}
	return -1
}

// scheduleSetEnabled switches one schedule on (with a fresh next run) or
// pauses it.
func (a *app) scheduleSetEnabled(id int, on bool) bool {
	i := a.scheduleIndex(id)
	if i < 0 {
		return false
	}
	s := &a.schedules[i]
	if on {
		next, err := s.nextRun(time.Now())
		if err != nil {
			if a.c != nil {
				a.c.Toast(err.Error())
			}
			return false
		}
		s.Enabled = true
		s.NextRun = next
	} else {
		s.Enabled = false
	}
	a.persistSchedules()
	a.ensureScheduler()
	return true
}

// scheduleDelete removes one schedule and its chat binding.
func (a *app) scheduleDelete(id int) {
	i := a.scheduleIndex(id)
	if i < 0 {
		return
	}
	a.schedules = append(a.schedules[:i], a.schedules[i+1:]...)
	delete(a.schedChats, id)
	a.persistSchedules()
	if len(a.schedules) == 0 {
		a.stopScheduler()
	}
}

// scheduleRunByID runs one schedule now, in its own chat.
func (a *app) scheduleRunByID(id int) {
	i := a.scheduleIndex(id)
	if i < 0 {
		return
	}
	s := &a.schedules[i]
	s.LastRun = time.Now()
	a.persistSchedules()
	a.runSchedule(*s)
}
