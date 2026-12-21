// The guard lists of the security page: the program blacklist (program names
// or patterns a shell command may not run), the command rules (ordered
// allow/ask/deny patterns over a shell command line) and their forms. A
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
	program     *ui.Signal[string]
	command     *ui.Signal[string]
	cmdVerdict  *ui.Signal[string]
	cmdEdit     *ui.Signal[string]
	host        *ui.Signal[string]
	hostVerdict *ui.Signal[string]
	hostEdit    *ui.Signal[string]
	rev         *ui.Signal[int]
}

func newGuardForm() guardForm {
	return guardForm{
		program:     ui.NewSignal(""),
		command:     ui.NewSignal(""),
		cmdVerdict:  ui.NewSignal("ask"),
		cmdEdit:     ui.NewSignal(""),
		host:        ui.NewSignal(""),
		hostVerdict: ui.NewSignal("ask"),
		hostEdit:    ui.NewSignal(""),
		rev:         ui.NewSignal(0),
	}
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
			ui.Text(tr("program_blacklist.json was changed outside yy. Until you confirm it, the last confirmed list and the entries in this file both stay enforced:",
				"program_blacklist.json 在 yy 之外被改动。确认前，上一次确认的列表和该文件里的条目都会继续生效：")).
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
			ui.Button(tr("Block program", "添加黑名单")).OnClick(a.addProgram)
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

// commandRuleLine is one command rule as a single line for the unsigned
// file listing.
func commandRuleLine(r guard.CommandRule) string {
	line := r.ID + "  " + r.Verdict + "  " + r.Pattern
	if r.Note != "" {
		line += "  (" + r.Note + ")"
	}
	if r.Disabled {
		line += " · " + tr("disabled", "已禁用")
	}
	return line
}

// commandRuleCard is one command rule with its buttons: move it up or down
// the list, edit it in the form, switch it off or on, or delete it.
func (a *app) commandRuleCard(r guard.CommandRule) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(4), s.Radius(8),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(r.Pattern).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Grow(1))
			ui.Button(tr("Up", "上移")).OnClick(func() { a.moveCommandRule(r.ID, -1) })
			ui.Button(tr("Down", "下移")).OnClick(func() { a.moveCommandRule(r.ID, 1) })
			ui.Button(tr("Edit", "修改")).OnClick(func() { a.editCommandRule(r) })
			if r.Disabled {
				ui.Button(tr("Enable", "启用")).OnClick(func() { a.setCommandDisabled(r.ID, false) })
			} else {
				ui.Button(tr("Disable", "禁用")).OnClick(func() { a.setCommandDisabled(r.ID, true) })
			}
			ui.Button(tr("Delete", "删除")).OnClick(func() { a.removeCommandRule(r.ID) })
		})
		line := r.ID + "  " + r.Verdict
		if r.Disabled {
			line += " · " + tr("disabled", "已禁用")
		}
		ui.Text(line).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		if r.Note != "" {
			ui.Text(r.Note).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
		}
	})
}

// settingsCommands is the command rules card of the security page: the
// ordered rules with the form that adds and edits them. The first rule that
// matches a shell command wins.
func (a *app) settingsCommands() {
	ui.Dynamic(func() {
		_ = a.guard.rev.Get()
		rules, signed, err := guard.CommandRules()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		switch {
		case !signed:
			ui.Text(tr("command_rules.json was changed outside yy and is ignored. Confirm it to let it apply:",
				"command_rules.json 在 yy 之外被改动，目前不会生效。确认后才会生效：")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			for _, r := range rules {
				ui.Text(commandRuleLine(r)).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			}
			ui.Button(tr("Confirm command rules", "确认命令规则")).OnClick(a.confirmCommandRules)
		case len(rules) == 0:
			ui.Text(tr("No command rules yet.", "还没有命令规则。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		default:
			for _, r := range rules {
				a.commandRuleCard(r)
			}
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button(tr("Clear command rules", "清空命令规则")).OnClick(a.clearCommandRules)
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Command pattern", "命令模式")).Style(s.FontSize(12.5), s.TextColor(fgText), s.NoShrink(true))
				ui.TextInput(a.guard.command).Placeholder("git status*").
					Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(4, 9), s.Radius(9),
						s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
						s.FontSize(13), s.TextColor(fgText))
			})
			settingsRow(tr("Verdict", "判定"), func() { verdictSelect(a.guard.cmdVerdict) })
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					if a.guard.cmdEdit.Get() != "" {
						ui.Button(tr("Cancel", "取消")).OnClick(a.cancelCommandEdit)
						ui.Button(tr("Save changes", "保存修改")).OnClick(a.saveCommandEdit)
						return
					}
					ui.Button(tr("Add command rule", "添加命令规则")).OnClick(a.addCommandRule)
				})
			})
		})
	})
}

func (a *app) addCommandRule() {
	pattern := strings.TrimSpace(a.guard.command.Peek())
	verdict := strings.TrimSpace(a.guard.cmdVerdict.Peek())
	if err := guard.AddCommandRule(pattern, verdict, ""); err != nil {
		applog.Printf("command rule not added: %v", err)
		a.toast(tr("Could not add the command rule: ", "无法添加命令规则：") + err.Error())
		return
	}
	a.guard.command.Set("")
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "command rule", "added", verdict+" "+pattern)
	a.toast(tr("Added command rule: ", "已添加命令规则：") + verdict + " " + pattern)
}

func (a *app) editCommandRule(r guard.CommandRule) {
	a.guard.cmdEdit.Set(r.ID)
	a.guard.command.Set(r.Pattern)
	a.guard.cmdVerdict.Set(r.Verdict)
}

func (a *app) cancelCommandEdit() {
	a.guard.cmdEdit.Set("")
	a.guard.command.Set("")
	a.guard.cmdVerdict.Set("ask")
}

func (a *app) saveCommandEdit() {
	id := a.guard.cmdEdit.Peek()
	rule := guard.CommandRule{
		ID:      id,
		Pattern: strings.TrimSpace(a.guard.command.Peek()),
		Verdict: strings.TrimSpace(a.guard.cmdVerdict.Peek()),
	}
	if err := guard.UpdateCommandRule(rule); err != nil {
		applog.Printf("command rule not updated: %v", err)
		a.toast(tr("Could not update the command rule: ", "无法修改命令规则：") + err.Error())
		return
	}
	a.cancelCommandEdit()
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "command rule", "updated", rule.Verdict+" "+rule.Pattern)
	a.toast(tr("Updated command rule ", "已修改命令规则 ") + id)
}

func (a *app) moveCommandRule(id string, delta int) {
	if err := guard.MoveCommandRule(id, delta); err != nil {
		applog.Printf("command rule not moved: %v", err)
		a.toast(tr("Could not move the command rule: ", "无法移动命令规则：") + err.Error())
		return
	}
	a.guardChanged()
}

func (a *app) setCommandDisabled(id string, disabled bool) {
	if err := guard.SetCommandRuleDisabled(id, disabled); err != nil {
		applog.Printf("command rule not switched: %v", err)
		a.toast(tr("Could not switch the command rule: ", "无法切换命令规则：") + err.Error())
		return
	}
	a.guardChanged()
	action := "enabled"
	if disabled {
		action = "disabled"
	}
	a.auditCurrent(audit.TypeApproval, "command rule", action, id)
}

func (a *app) removeCommandRule(id string) {
	if err := guard.RemoveCommandRule(id); err != nil {
		applog.Printf("command rule not removed: %v", err)
		a.toast(tr("Could not remove the command rule: ", "无法删除命令规则：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "command rule", "removed", id)
	a.toast(tr("Removed command rule ", "已删除命令规则 ") + id)
}

func (a *app) clearCommandRules() {
	if err := guard.ClearCommandRules(); err != nil {
		applog.Printf("command rules not cleared: %v", err)
		a.toast(tr("Could not clear the command rules: ", "无法清空命令规则：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "command rule", "cleared", "")
	a.toast(tr("Cleared the command rules.", "已清空命令规则。"))
}

func (a *app) confirmCommandRules() {
	if err := guard.ConfirmCommandRules(); err != nil {
		applog.Printf("command rules not confirmed: %v", err)
		a.toast(tr("Could not confirm the command rules: ", "无法确认命令规则：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "command rule", "confirmed", "")
	a.toast(tr("Command rules confirmed.", "已确认命令规则。"))
}
