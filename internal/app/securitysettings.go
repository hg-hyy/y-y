package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The three groups of the security page, in the order of its sub-navigation:
// approval policy, sandbox and rules, and the two logs.
const (
	securityPolicyTab = iota
	securityRulesTab
	securityLogsTab
)

// settingsSecurity is the page of the approval gate, split into three
// groups so no single page holds every card: approval policy, sandbox and
// rules, and the logs.
func (a *app) settingsSecurity() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(44), s.Padding(0, 18), s.Gap(6), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).Children(func() {
			a.securityNav(tr("Approval", "审批"), securityPolicyTab)
			a.securityNav(tr("Sandbox & rules", "沙箱与规则"), securityRulesTab)
			a.securityNav(tr("Logs", "日志"), securityLogsTab)
		})
		ui.TabPanels(a.securityTab, a.settingsSecurityPolicy, a.settingsSecurityRules, a.settingsSecurityLogs).
			Style(s.Grow(1), s.MinHeight(0))
	})
}

// securityNav is one button of the security page's sub-navigation, the
// group on show filled behind its label.
func (a *app) securityNav(label string, tab int) {
	ui.ButtonBase().Label(label).OnClick(func() { a.securityTab.Set(tab) }).
		Style(s.Height(28), s.Radius(8), s.Padding(0, 12), s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if a.securityTab.Get() == tab {
					return bgNavActive
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgNavHover))).
		Children(func() {
			ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(func() s.Weight {
				if a.securityTab.Get() == tab {
					return s.Semibold
				}
				return s.Regular
			}), s.TextColor(func() s.Color {
				if a.securityTab.Get() == tab {
					return fgText
				}
				return fgMuted
			}))
		})
}

// settingsSecurityPolicy is the first group: the approval mode and sandbox
// mode, the snapshot quota, the trusted folders and the hooks.
func (a *app) settingsSecurityPolicy() {
	settingsPage(func() {
		settingsCard(tr("Approval & sandbox", "审批与沙箱"), func() {
			a.selectField(tr("Approval mode", "审批模式"), a.fApproval, []string{"auto", "network", "always"}, approvalName)
			a.selectField(tr("Sandbox", "沙箱"), a.fSandbox, []string{"workspace_write", "off", "danger_full_access"}, sandboxName)
		})
		settingsCard(tr("Snapshots", "快照"), func() {
			settingsRow(tr("Snapshots kept per chat", "每个聊天保留快照数"), func() {
				ui.TextInput(a.fSnapKeep).Placeholder("20").
					Style(s.Width(220), s.Height(32), s.Padding(4, 9), s.Radius(9),
						s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
						s.FontSize(13), s.TextColor(fgText))
			})
		})
		settingsCard(tr("Trusted folders", "信任目录"), a.settingsTrust)
		settingsCard(tr("Hooks", "Hooks"), a.settingsHooks)
	})
}

// settingsSecurityRules is the second group: the sandbox rules, the
// standing allows and the three guard rule lists.
func (a *app) settingsSecurityRules() {
	settingsPage(func() {
		settingsCard(tr("Sandbox rules", "沙箱规则"), a.settingsRules)
		settingsCard(tr("Program blacklist", "程序黑名单"), a.settingsPrograms)
		settingsCard(tr("Command rules", "命令规则"), a.settingsCommands)
		settingsCard(tr("Network rules", "网络规则"), a.settingsNetworkRules)
		settingsCard(tr("Standing allows", "始终允许"), a.settingsStandingAllows)
	})
}

// settingsSecurityLogs is the third group: the approval records and the
// audit trail.
func (a *app) settingsSecurityLogs() {
	settingsPage(func() {
		a.settingsApprovalLog()
		a.settingsAuditLog()
	})
}
