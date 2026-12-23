// The form of the schedules page: a new timed prompt, or one being edited.
package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// openScheduleForm opens the form for the schedule with id, or a new one
// when id is 0.
func (a *app) openScheduleForm(id int) {
	u := &a.schedUI
	u.editIDSignal().Set(id)
	u.formNoteSignal().Set("")
	u.formKindSignal().Set("every")
	u.formWhenSignal().Set("")
	u.formTextSignal().Set("")
	u.formSameSignal().Set(false)
	if i := a.scheduleIndex(id); i >= 0 {
		s := a.schedules[i]
		if s.Daily != "" {
			u.formKindSignal().Set("daily")
			u.formWhenSignal().Set(s.Daily)
		} else {
			u.formWhenSignal().Set(s.Every)
		}
		u.formTextSignal().Set(s.Prompt)
		u.formSameSignal().Set(s.SameChat)
	}
	u.editOpenSignal().Set(true)
}

// scheduleForm is the form of a new or edited schedule: its prompt, whether
// it repeats every interval or daily at a time, and whether runs continue
// one chat.
func (a *app) scheduleForm() {
	u := &a.schedUI
	title := tr("New schedule", "新建定时任务")
	if u.editIDSignal().Get() > 0 {
		title = tr("Edit schedule", "编辑定时任务")
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(18, 22), s.Gap(14)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(tr("Prompt", "提示词")).Style(s.FontSize(12), s.TextColor(fgMuted))
				ui.TextArea(u.formTextSignal()).Lines(3, 6).
					Placeholder(tr("What should yy do each time?", "每次运行时让 yy 做什么？")).
					Label(tr("Prompt", "提示词")).
					Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(9), s.Background(bgCard),
						s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(tr("Repeat", "重复")).Style(s.FontSize(12.5), s.TextColor(fgText), s.Width(60))
				a.settingsSelect(u.formKindSignal(), []choiceOption{
					{key: "every", label: tr("Every interval", "按间隔")},
					{key: "daily", label: tr("Every day", "每天")},
				}, tr("Repeat", "重复"))
				ui.TextInput(u.formWhenSignal()).
					Placeholder(func() string {
						if u.formKindSignal().Get() == "daily" {
							return "09:00"
						}
						return "30m / 2h"
					}()).
					Label(tr("Time", "时间")).
					Style(s.Width(140), s.Height(32), s.Padding(4, 9), s.Radius(9), s.Background(bgCard),
						s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
				ui.Text(func() string {
					if u.formKindSignal().Get() == "daily" {
						return tr("HH:MM, e.g. 09:00", "HH:MM，例如 09:00")
					}
					return tr("e.g. 30m, 2h, 1h30m", "例如 30m、2h、1h30m")
				}).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				settingsSwitch(u.formSameSignal(), tr("Continue the same chat", "在同一聊天中继续"))
				ui.Text(tr("Off: every run starts a new chat", "关闭时：每次运行新建聊天")).
					Style(s.FontSize(11.5), s.TextColor(fgFaint))
			})
			ui.Show(func() bool { return u.formNoteSignal().Get() != "" }, func() {
				ui.Text(func() string { return u.formNoteSignal().Get() }).
					Style(s.FontSize(12), s.TextColor(fgDanger), s.MaxLines(3))
			}, nil)
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button(tr("Cancel", "取消")).OnClick(func() { u.editOpenSignal().Set(false) })
				ui.PrimaryButton(tr("Save", "保存")).OnClick(a.saveScheduleForm)
			})
		})
	})
}

// saveScheduleForm checks the form and saves the new or edited schedule.
func (a *app) saveScheduleForm() {
	u := &a.schedUI
	prompt := strings.TrimSpace(u.formTextSignal().Peek())
	if prompt == "" {
		u.formNoteSignal().Set(tr("Write the prompt to run.", "请填写要运行的提示词。"))
		return
	}
	s := schedule{
		Prompt:   prompt,
		SameChat: u.formSameSignal().Peek(),
		Enabled:  true,
	}
	when := strings.TrimSpace(u.formWhenSignal().Peek())
	if u.formKindSignal().Peek() == "daily" {
		s.Daily = when
	} else {
		s.Every = when
	}
	next, err := s.nextRun(time.Now())
	if err != nil {
		u.formNoteSignal().Set(err.Error())
		return
	}
	if id := u.editIDSignal().Peek(); id > 0 {
		i := a.scheduleIndex(id)
		if i < 0 {
			u.editOpenSignal().Set(false)
			return
		}
		old := a.schedules[i]
		s.ID = old.ID
		s.Project = old.Project
		s.Enabled = old.Enabled
		s.LastRun = old.LastRun
		if s.Enabled {
			s.NextRun = next
		} else {
			s.NextRun = old.NextRun
		}
		a.schedules[i] = s
	} else {
		s.ID = a.nextScheduleID()
		s.Project = a.scheduleProject()
		s.NextRun = next
		a.schedules = append(a.schedules, s)
	}
	a.persistSchedules()
	a.ensureScheduler()
	u.formNoteSignal().Set("")
	u.editOpenSignal().Set(false)
}
