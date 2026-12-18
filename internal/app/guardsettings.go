// The guard lists of the security page: the program blacklist (program names
// or patterns a shell command may not run) and the form that adds them. A
// blocked program is refused in every approval mode.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/audit"
	"yy/internal/guard"
)

// guardForm is the form state and refresh counter of the guard lists.
type guardForm struct {
	program *ui.Signal[string]
	rev     *ui.Signal[int]
}

func newGuardForm() guardForm {
	return guardForm{program: ui.NewSignal(""), rev: ui.NewSignal(0)}
}

func (a *app) guardChanged() {
	a.guard.rev.Set(a.guard.rev.Get() + 1)
}

// settingsPrograms is the program blacklist card of the security page.
func (a *app) settingsPrograms() {
	ui.Dynamic(func() {
		_ = a.guard.rev.Get()
		list, signed, err := guard.Programs()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		switch {
		case !signed:
			ui.Text(tr("program_blacklist.json was changed outside yy and is ignored. Confirm it to let it apply:",
				"program_blacklist.json 在 yy 之外被改动，目前不会生效。确认后才会生效：")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			for _, p := range list {
				ui.Text(programLine(p)).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			}
			ui.Button(tr("Confirm blacklist", "确认黑名单")).OnClick(a.confirmPrograms)
		case len(list) == 0:
			ui.Text(tr("No blocked programs yet.", "还没有黑名单程序。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		default:
			for _, p := range list {
				a.programCard(p)
			}
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button(tr("Clear blacklist", "清空黑名单")).OnClick(a.clearPrograms)
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Text(tr("Program", "程序名")).Style(s.FontSize(12.5), s.TextColor(fgText), s.NoShrink(true))
			ui.TextInput(a.guard.program).Placeholder("curl").
				Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(4, 9), s.Radius(9),
					s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
					s.FontSize(13), s.TextColor(fgText))
			ui.Button(tr("Block program", "添加黑名单")).Style(s.Width(ruleActionWidth)).OnClick(a.addProgram)
		})
	})
}

func programLine(p guard.Program) string {
	line := p.Name
	if p.Note != "" {
		line += "  (" + p.Note + ")"
	}
	if p.Disabled {
		line += " · " + tr("disabled", "已禁用")
	}
	return line
}

// programCard is one blacklist entry with its switch and delete buttons.
func (a *app) programCard(p guard.Program) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(4), s.Radius(8),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(p.Name).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Grow(1))
			if p.Disabled {
				ui.Button(tr("Enable", "启用")).OnClick(func() { a.setProgramDisabled(p.Name, false) })
			} else {
				ui.Button(tr("Disable", "禁用")).OnClick(func() { a.setProgramDisabled(p.Name, true) })
			}
			ui.Button(tr("Delete", "删除")).OnClick(func() { a.removeProgram(p.Name) })
		})
		if p.Note != "" {
			ui.Text(p.Note).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
		}
	})
}

func (a *app) addProgram() {
	name := strings.TrimSpace(a.guard.program.Peek())
	if err := guard.AddProgram(name, ""); err != nil {
		applog.Printf("program not blocked: %v", err)
		a.toast(tr("Could not block the program: ", "无法添加黑名单：") + err.Error())
		return
	}
	a.guard.program.Set("")
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "program", "added", name)
	a.toast(tr("Blocked program: ", "已加入黑名单：") + name)
}

func (a *app) setProgramDisabled(name string, disabled bool) {
	if err := guard.SetProgramDisabled(name, disabled); err != nil {
		applog.Printf("program blacklist not switched: %v", err)
		a.toast(tr("Could not switch the program: ", "无法切换黑名单：") + err.Error())
		return
	}
	a.guardChanged()
	action := "enabled"
	if disabled {
		action = "disabled"
	}
	a.auditCurrent(audit.TypeApproval, "program", action, name)
}

func (a *app) removeProgram(name string) {
	if err := guard.RemoveProgram(name); err != nil {
		applog.Printf("program blacklist not removed: %v", err)
		a.toast(tr("Could not remove the program: ", "无法删除黑名单：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "program", "removed", name)
	a.toast(tr("Removed from the blacklist: ", "已移出黑名单：") + name)
}

func (a *app) clearPrograms() {
	if err := guard.ClearPrograms(); err != nil {
		applog.Printf("program blacklist not cleared: %v", err)
		a.toast(tr("Could not clear the blacklist: ", "无法清空黑名单：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "program", "cleared", "")
	a.toast(tr("Cleared the program blacklist.", "已清空程序黑名单。"))
}

func (a *app) confirmPrograms() {
	if err := guard.ConfirmPrograms(); err != nil {
		applog.Printf("program blacklist not confirmed: %v", err)
		a.toast(tr("Could not confirm the blacklist: ", "无法确认黑名单：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "program", "confirmed", "")
	a.toast(tr("Program blacklist confirmed.", "已确认程序黑名单。"))
}
