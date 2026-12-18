// The network rules card of the security page: ordered host patterns with an
// allow, ask or deny verdict, plus the form that adds and edits them. The
// first matching rule wins; plain http to a non-loopback host is refused
// before any rule runs.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/audit"
	"yy/internal/guard"
)

// networkRuleLine is one network rule as a single line for the unsigned file
// listing.
func networkRuleLine(r guard.NetworkRule) string {
	line := r.ID + "  " + r.Verdict + "  " + r.Host
	if r.Note != "" {
		line += "  (" + r.Note + ")"
	}
	if r.Disabled {
		line += " · " + tr("disabled", "已禁用")
	}
	return line
}

// networkRuleCard is one network rule with its buttons: move it up or down
// the list, edit it in the form, switch it off or on, or delete it.
func (a *app) networkRuleCard(r guard.NetworkRule) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(4), s.Radius(8),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(r.Host).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Grow(1))
			ui.Button(tr("Up", "上移")).OnClick(func() { a.moveNetworkRule(r.ID, -1) })
			ui.Button(tr("Down", "下移")).OnClick(func() { a.moveNetworkRule(r.ID, 1) })
			ui.Button(tr("Edit", "修改")).OnClick(func() { a.editNetworkRule(r) })
			if r.Disabled {
				ui.Button(tr("Enable", "启用")).OnClick(func() { a.setNetworkDisabled(r.ID, false) })
			} else {
				ui.Button(tr("Disable", "禁用")).OnClick(func() { a.setNetworkDisabled(r.ID, true) })
			}
			ui.Button(tr("Delete", "删除")).OnClick(func() { a.removeNetworkRule(r.ID) })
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

// settingsNetworkRules is the network rules card of the security page: the
// ordered rules with the form that adds and edits them.
func (a *app) settingsNetworkRules() {
	ui.Dynamic(func() {
		_ = a.guard.rev.Get()
		rules, signed, err := guard.NetworkRules()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		switch {
		case !signed:
			ui.Text(tr("network_rules.json was changed outside yy and is ignored. Confirm it to let it apply:",
				"network_rules.json 在 yy 之外被改动，目前不会生效。确认后才会生效：")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			for _, r := range rules {
				ui.Text(networkRuleLine(r)).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			}
			ui.Button(tr("Confirm network rules", "确认网络规则")).OnClick(a.confirmNetworkRules)
		case len(rules) == 0:
			ui.Text(tr("No network rules yet.", "还没有网络规则。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		default:
			for _, r := range rules {
				a.networkRuleCard(r)
			}
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button(tr("Clear network rules", "清空网络规则")).OnClick(a.clearNetworkRules)
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Domain", "域名")).Style(s.FontSize(12.5), s.TextColor(fgText), s.NoShrink(true))
				ui.TextInput(a.guard.host).Placeholder("*.example.com").
					Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(4, 9), s.Radius(9),
						s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
						s.FontSize(13), s.TextColor(fgText))
			})
			settingsRow(tr("Verdict", "判定"), func() { verdictSelect(a.guard.hostVerdict) })
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					if a.guard.hostEdit.Get() != "" {
						ui.Button(tr("Cancel", "取消")).OnClick(a.cancelNetworkEdit)
						ui.Button(tr("Save changes", "保存修改")).OnClick(a.saveNetworkEdit)
						return
					}
					ui.Button(tr("Add network rule", "添加网络规则")).Style(s.Width(ruleActionWidth)).OnClick(a.addNetworkRule)
				})
			})
		})
	})
}

func (a *app) addNetworkRule() {
	host := strings.TrimSpace(a.guard.host.Peek())
	verdict := strings.TrimSpace(a.guard.hostVerdict.Peek())
	if err := guard.AddNetworkRule(host, verdict, ""); err != nil {
		applog.Printf("network rule not added: %v", err)
		a.toast(tr("Could not add the network rule: ", "无法添加网络规则：") + err.Error())
		return
	}
	a.guard.host.Set("")
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "network rule", "added", verdict+" "+host)
	a.toast(tr("Added network rule: ", "已添加网络规则：") + verdict + " " + host)
}

func (a *app) editNetworkRule(r guard.NetworkRule) {
	a.guard.hostEdit.Set(r.ID)
	a.guard.host.Set(r.Host)
	a.guard.hostVerdict.Set(r.Verdict)
}

func (a *app) cancelNetworkEdit() {
	a.guard.hostEdit.Set("")
	a.guard.host.Set("")
	a.guard.hostVerdict.Set("ask")
}

func (a *app) saveNetworkEdit() {
	id := a.guard.hostEdit.Peek()
	rule := guard.NetworkRule{
		ID:      id,
		Host:    strings.TrimSpace(a.guard.host.Peek()),
		Verdict: strings.TrimSpace(a.guard.hostVerdict.Peek()),
	}
	if err := guard.UpdateNetworkRule(rule); err != nil {
		applog.Printf("network rule not updated: %v", err)
		a.toast(tr("Could not update the network rule: ", "无法修改网络规则：") + err.Error())
		return
	}
	a.cancelNetworkEdit()
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "network rule", "updated", rule.Verdict+" "+rule.Host)
	a.toast(tr("Updated network rule ", "已修改网络规则 ") + id)
}

func (a *app) moveNetworkRule(id string, delta int) {
	if err := guard.MoveNetworkRule(id, delta); err != nil {
		applog.Printf("network rule not moved: %v", err)
		a.toast(tr("Could not move the network rule: ", "无法移动网络规则：") + err.Error())
		return
	}
	a.guardChanged()
}

func (a *app) setNetworkDisabled(id string, disabled bool) {
	if err := guard.SetNetworkRuleDisabled(id, disabled); err != nil {
		applog.Printf("network rule not switched: %v", err)
		a.toast(tr("Could not switch the network rule: ", "无法切换网络规则：") + err.Error())
		return
	}
	a.guardChanged()
	action := "enabled"
	if disabled {
		action = "disabled"
	}
	a.auditCurrent(audit.TypeApproval, "network rule", action, id)
}

func (a *app) removeNetworkRule(id string) {
	if err := guard.RemoveNetworkRule(id); err != nil {
		applog.Printf("network rule not removed: %v", err)
		a.toast(tr("Could not remove the network rule: ", "无法删除网络规则：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "network rule", "removed", id)
	a.toast(tr("Removed network rule ", "已删除网络规则 ") + id)
}

func (a *app) clearNetworkRules() {
	if err := guard.ClearNetworkRules(); err != nil {
		applog.Printf("network rules not cleared: %v", err)
		a.toast(tr("Could not clear the network rules: ", "无法清空网络规则：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "network rule", "cleared", "")
	a.toast(tr("Cleared the network rules.", "已清空网络规则。"))
}

func (a *app) confirmNetworkRules() {
	if err := guard.ConfirmNetworkRules(); err != nil {
		applog.Printf("network rules not confirmed: %v", err)
		a.toast(tr("Could not confirm the network rules: ", "无法确认网络规则：") + err.Error())
		return
	}
	a.guardChanged()
	a.auditCurrent(audit.TypeApproval, "network rule", "confirmed", "")
	a.toast(tr("Network rules confirmed.", "已确认网络规则。"))
}
