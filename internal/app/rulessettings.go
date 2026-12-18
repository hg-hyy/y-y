// The sandbox rules part of the security page: the read-only system rules,
// the person's own rules in ~/.yy/sandbox_rules.json (one path rule with a
// verdict for read, write and delete, ordered so the first match wins; add,
// move, edit, disable, delete, clear, confirm a file changed outside yy), a
// preview of what the rules say about a path, and the standing allows that
// keep a call allowed across sessions.
package app

import (
	"strings"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/sandbox"
)

// ruleForm is the form state and refresh counter of the rules section.
type ruleForm struct {
	path       *ui.Signal[string]
	read       *ui.Signal[string]
	write      *ui.Signal[string]
	del        *ui.Signal[string]
	check      *ui.Signal[string]
	rev        *ui.Signal[int]
	edit       *ui.Signal[string]
	open       *ui.Signal[bool]
	customOpen *ui.Signal[bool]
}

func newRuleForm() ruleForm {
	return ruleForm{
		path:       ui.NewSignal(""),
		read:       ui.NewSignal("allow"),
		write:      ui.NewSignal("ask"),
		del:        ui.NewSignal("ask"),
		check:      ui.NewSignal(""),
		rev:        ui.NewSignal(0),
		edit:       ui.NewSignal(""),
		open:       ui.NewSignal(false),
		customOpen: ui.NewSignal(true),
	}
}

// activeRoot is the workspace folder of the chat on show, or the default
// workspace folder; the rules section judges a path against it.
func (a *app) activeRoot() string {
	if a.cur != nil {
		if p := a.projectByID(a.cur.proj); p != nil && p.path != "" {
			if a.cur.worktree != "" {
				return a.cur.worktree
			}
			return p.path
		}
	}
	return defaultWorkspace()
}

// ruleVerdictsLine is the three actions of one rule, e.g. "read allow ·
// write ask · delete deny"; an action the rule leaves unset is skipped.
func ruleVerdictsLine(r sandbox.UserRule) string {
	var parts []string
	for _, a := range []struct{ op, verdict string }{
		{"read", r.Read}, {"write", r.Write}, {"delete", r.Delete},
	} {
		if a.verdict != "" {
			parts = append(parts, a.op+" "+a.verdict)
		}
	}
	return strings.Join(parts, " · ")
}

func userRuleLine(r sandbox.UserRule) string {
	line := r.ID + "  " + ruleVerdictsLine(r) + "  " + r.Path
	if r.Note != "" {
		line += "  (" + r.Note + ")"
	}
	return line
}

// ruleCard is one rule shown as a card: its name on the first line with a
// short tag at the right, the operation, verdict and path below, and the
// note when it has one.
func ruleCard(id, tag, line, note string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(4), s.Radius(8),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(id).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Grow(1))
			if tag != "" {
				ui.Text(tag).Style(s.FontSize(11.5), s.TextColor(fgFaint), s.NoShrink(true))
			}
		})
		ui.Text(line).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		if note != "" {
			ui.Text(note).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
		}
	})
}

// userRuleCard is one of the person's own rules with its buttons: move it up
// or down the list, edit it in the form, switch it off or on, or delete it.
// Move up and down stay on every card; at either end a move does nothing.
func (a *app) userRuleCard(r sandbox.UserRule) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(4), s.Radius(8),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(r.ID).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Grow(1))
			ui.Button(tr("Up", "上移")).OnClick(func() { a.moveRule(r.ID, -1) })
			ui.Button(tr("Down", "下移")).OnClick(func() { a.moveRule(r.ID, 1) })
			ui.Button(tr("Edit", "修改")).OnClick(func() { a.editRule(r) })
			if r.Disabled {
				ui.Button(tr("Enable", "启用")).OnClick(func() { a.setRuleDisabled(r.ID, false) })
			} else {
				ui.Button(tr("Disable", "禁用")).OnClick(func() { a.setRuleDisabled(r.ID, true) })
			}
			ui.Button(tr("Delete", "删除")).OnClick(func() { a.removeRule(r.ID) })
		})
		ui.Text(r.Path).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		line := ruleVerdictsLine(r)
		if r.Disabled {
			line += " · " + tr("disabled", "已禁用")
		}
		ui.Text(line).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		if r.Note != "" {
			ui.Text(r.Note).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
		}
	})
}

// ruleFold is a foldable list inside a card: a chevron heading with the
// count, opening onto its body.
func ruleFold(title, summary string, open *ui.Signal[bool], body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		var fold *ui.CollapsibleParts
		fold = ui.CollapsibleBase(open)
		fold.Trigger.Label(title).
			Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer)).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if open.Get() {
						return kit.ChevronDownIcon
					}
					return kit.ChevronRightIcon
				}).Style(s.FontSize(11), s.TextColor(fgMuted))
				ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fgText))
				ui.Spacer()
				ui.Text(summary).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			})
		fold.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill), s.Gap(6))
			body()
		})
	})
}

// verdictName is the label of a verdict in the rule form and cards.
func verdictName(v string) string {
	switch v {
	case "allow":
		return tr("Allow", "允许")
	case "ask":
		return tr("Ask", "询问")
	case "deny":
		return tr("Deny", "拒绝")
	}
	return v
}

// ruleActionWidth is the shared width of the verdict drop-downs and the Add rule button.
const ruleActionWidth = 96

// verdictSelect is a drop-down of the rule form.
func verdictSelect(value *ui.Signal[string]) {
	ui.SelectNamed(value, []string{"allow", "ask", "deny"}, verdictName).
		Style(s.Width(ruleActionWidth), s.MinWidth(ruleActionWidth), s.Height(32), s.Radius(9), s.Padding(4, 9),
			s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.Justify(s.Center), s.Gap(6))
}

// settingsRules is the sandbox rules card of the security page: the
// read-only system rules on top, then the person's own custom rules with
// the form that adds and edits them.
func (a *app) settingsRules() {
	ui.Dynamic(func() {
		_ = a.rules.rev.Get()
		rules, signed, err := sandbox.UserRules()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		system := sandbox.SystemRules(a.activeRoot())
		ruleFold(tr("System rules", "系统规则"), itoa(len(system))+tr(" rules", " 条"), a.rules.open, func() {
			for _, r := range system {
				ruleCard(r.ID, "["+r.Source+"]", r.Op.String()+" "+r.Verdict.String()+" · "+r.Path, r.Note)
			}
		})
		ruleFold(tr("Custom rules", "自定义规则"), itoa(len(rules))+tr(" rules", " 条"), a.rules.customOpen, func() {
			if !signed {
				ui.Text(tr("sandbox_rules.json was changed outside yy and is ignored. Confirm these rules to let them apply:",
					"sandbox_rules.json 在 yy 之外被改动，目前不会生效。确认以下规则后才会生效：")).
					Style(s.FontSize(11.5), s.TextColor(fgDanger))
				for _, r := range rules {
					ui.Text(userRuleLine(r)).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
				}
				ui.Button(tr("Confirm rules", "确认规则")).OnClick(a.confirmRules)
			} else if len(rules) == 0 {
				ui.Text(tr("No rules of your own yet.", "还没有自定义规则。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			} else {
				for _, r := range rules {
					a.userRuleCard(r)
				}
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					ui.Button(tr("Clear rules", "清空规则")).OnClick(a.clearRules)
				})
			}
			// The add form: the path pattern takes a full line of three
			// columns (name, input, Check path); the three actions sit at
			// the right of their names, as wide as the Add rule button.
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingTop(4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Path pattern", "路径模式")).
						Style(s.FontSize(12.5), s.TextColor(fgText), s.NoShrink(true))
					ui.TextInput(a.rules.path).Placeholder(`C:/data/**`).
						Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(4, 9), s.Radius(9),
							s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
							s.FontSize(13), s.TextColor(fgText))
					ui.Button(tr("Check path", "检查路径")).OnClick(a.checkRulePath)
				})
				settingsRow(tr("Read", "读取"), func() { verdictSelect(a.rules.read) })
				settingsRow(tr("Write", "写入"), func() { verdictSelect(a.rules.write) })
				settingsRow(tr("Delete", "删除"), func() { verdictSelect(a.rules.del) })
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
					ui.Dynamic(func() {
						if a.rules.edit.Get() != "" {
							ui.Button(tr("Cancel", "取消")).OnClick(a.cancelRuleEdit)
							ui.Button(tr("Save changes", "保存修改")).OnClick(a.saveRuleEdit)
							return
						}
						ui.Button(tr("Add rule", "添加规则")).Style(s.Width(ruleActionWidth)).OnClick(a.addRule)
					})
				})
			})
			ui.Show(func() bool { return a.rules.check.Get() != "" }, func() {
				ui.Text(func() string { return a.rules.check.Get() }).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3))
			})
		})
	})
}

// settingsStandingAllows is the standing allows card of the security page.
func (a *app) settingsStandingAllows() {
	ui.Dynamic(func() {
		_ = a.rules.rev.Get()
		keys, signed, err := approval.StandingKeys()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		if !signed {
			ui.Text(tr("standing_rules.json was changed outside yy and is ignored.", "standing_rules.json 在 yy 之外被改动，目前不会生效。")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			ui.Button(tr("Clear standing allows", "清空始终允许")).OnClick(a.clearStanding)
			return
		}
		if len(keys) == 0 {
			ui.Text(tr("Nothing is allowed across sessions.", "没有跨会话允许的调用。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			return
		}
		for _, k := range keys {
			key := k
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("· "+key).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0), s.Grow(1))
				ui.Button(tr("Forget", "取消允许")).OnClick(func() { a.removeStanding(key) })
			})
		}
		ui.Button(tr("Clear standing allows", "清空始终允许")).OnClick(a.clearStanding)
	})
}

func (a *app) rulesChanged() {
	a.rules.rev.Set(a.rules.rev.Get() + 1)
}

func (a *app) formRule() sandbox.UserRule {
	return sandbox.UserRule{
		Path:   strings.TrimSpace(a.rules.path.Peek()),
		Read:   strings.ToLower(strings.TrimSpace(a.rules.read.Peek())),
		Write:  strings.ToLower(strings.TrimSpace(a.rules.write.Peek())),
		Delete: strings.ToLower(strings.TrimSpace(a.rules.del.Peek())),
	}
}

func (a *app) addRule() {
	rule := a.formRule()
	if err := sandbox.AddUserRule(rule); err != nil {
		applog.Printf("sandbox rule not added: %v", err)
		a.toast(tr("Could not add the rule: ", "无法添加规则：") + err.Error())
		return
	}
	a.rules.path.Set("")
	a.rules.check.Set("")
	a.rulesChanged()
	detail := ruleVerdictsLine(rule) + " " + rule.Path
	a.auditCurrent(audit.TypeApproval, "rule", "added", detail)
	a.toast(tr("Added rule: ", "已添加规则：") + detail)
}

func (a *app) editRule(r sandbox.UserRule) {
	a.rules.edit.Set(r.ID)
	a.rules.path.Set(r.Path)
	a.rules.read.Set(orDefault(r.Read, "allow"))
	a.rules.write.Set(orDefault(r.Write, "ask"))
	a.rules.del.Set(orDefault(r.Delete, "ask"))
	a.rules.check.Set("")
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func (a *app) cancelRuleEdit() {
	a.rules.edit.Set("")
	a.rules.path.Set("")
	a.rules.read.Set("allow")
	a.rules.write.Set("ask")
	a.rules.del.Set("ask")
	a.rules.check.Set("")
}

func (a *app) saveRuleEdit() {
	id := a.rules.edit.Peek()
	rule := a.formRule()
	rule.ID = id
	if err := sandbox.UpdateUserRule(rule); err != nil {
		applog.Printf("sandbox rule not updated: %v", err)
		a.toast(tr("Could not update the rule: ", "无法修改规则：") + err.Error())
		return
	}
	a.cancelRuleEdit()
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "updated", ruleVerdictsLine(rule)+" "+rule.Path)
	a.toast(tr("Updated rule ", "已修改规则 ") + id)
}

func (a *app) moveRule(id string, delta int) {
	if err := sandbox.MoveUserRule(id, delta); err != nil {
		applog.Printf("sandbox rule not moved: %v", err)
		a.toast(tr("Could not move the rule: ", "无法移动规则：") + err.Error())
		return
	}
	a.rulesChanged()
}

// checkRulePath previews what the rules say about the typed path for reading,
// writing and deleting.
func (a *app) checkRulePath() {
	p := strings.TrimSpace(a.rules.path.Peek())
	if p == "" {
		a.rules.check.Set(tr("Type a path first.", "请先输入路径。"))
		return
	}
	root := a.activeRoot()
	mode := a.cfg.sandboxMode()
	if a.mode() == approval.Unsafe {
		mode = sandbox.Off
	}
	rs := sandbox.NewRuleset(root)
	var parts []string
	for _, op := range []sandbox.Op{sandbox.OpRead, sandbox.OpWrite, sandbox.OpDelete} {
		d := rs.DecideForMode(mode, op, p)
		line := op.String() + " " + d.Verdict.String() + " · " + d.RuleID
		if d.Reason != "" {
			line += " · " + d.Reason
		}
		parts = append(parts, line)
	}
	line := strings.Join(parts, "  |  ")
	if root != "" {
		line = tr("Mode ", "模式 ") + mode.String() + " · " + line
	}
	a.rules.check.Set(line)
}

func (a *app) setRuleDisabled(id string, disabled bool) {
	if err := sandbox.SetUserRuleDisabled(id, disabled); err != nil {
		applog.Printf("sandbox rule not switched: %v", err)
		a.toast(tr("Could not switch the rule: ", "无法切换规则：") + err.Error())
		return
	}
	a.rulesChanged()
	if disabled {
		a.auditCurrent(audit.TypeApproval, "rule", "disabled", id)
		a.toast(tr("Disabled rule ", "已禁用规则 ") + id)
		return
	}
	a.auditCurrent(audit.TypeApproval, "rule", "enabled", id)
	a.toast(tr("Enabled rule ", "已启用规则 ") + id)
}

func (a *app) removeRule(id string) {
	if err := sandbox.RemoveUserRule(id); err != nil {
		applog.Printf("sandbox rule not removed: %v", err)
		a.toast(tr("Could not remove the rule: ", "无法删除规则：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "removed", id)
	a.toast(tr("Removed rule ", "已删除规则 ") + id)
}

func (a *app) clearRules() {
	if err := sandbox.ClearUserRules(); err != nil {
		applog.Printf("sandbox rules not cleared: %v", err)
		a.toast(tr("Could not clear the rules: ", "无法清空规则：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "cleared", "")
	a.toast(tr("Cleared your sandbox rules.", "已清空自定义沙箱规则。"))
}

func (a *app) confirmRules() {
	if err := sandbox.ConfirmUserRules(); err != nil {
		applog.Printf("sandbox rules not confirmed: %v", err)
		a.toast(tr("Could not confirm the rules: ", "无法确认规则：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "confirmed", "")
	a.toast(tr("Sandbox rules confirmed.", "已确认沙箱规则。"))
}

func (a *app) removeStanding(key string) {
	if err := approval.RemoveStanding(key); err != nil {
		applog.Printf("standing allow not removed: %v", err)
		a.toast(tr("Could not remove the standing allow: ", "无法删除始终允许：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "standing", "removed", key)
	a.toast(tr("Removed standing allow: ", "已删除始终允许：") + key)
}

func (a *app) clearStanding() {
	if err := approval.ClearStanding(); err != nil {
		applog.Printf("standing allows not cleared: %v", err)
		a.toast(tr("Could not clear the standing allows: ", "无法清空始终允许：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "standing", "cleared", "")
	a.toast(tr("Cleared the standing allows.", "已清空始终允许。"))
}
