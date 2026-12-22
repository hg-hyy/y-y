package app

import (
	"yy/internal/approval"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The four groups of the security page, in the order of its sub-navigation:
// approval, sandbox, guard rules, and trust and records.
const (
	securityPolicyTab = iota
	securitySandboxTab
	securityRulesTab
	securityRecordsTab
)

// settingsSecurity is the page of the security settings, split into four
// groups so no single page holds every card: the approval gate, the sandbox,
// the guard rules, and trust and records.
func (a *app) settingsSecurity() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(44), s.Padding(0, 18), s.Gap(6), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).Children(func() {
			a.securityNav(tr("Approval", "审批"), securityPolicyTab)
			a.securityNav(tr("Sandbox", "沙箱"), securitySandboxTab)
			a.securityNav(tr("Guard rules", "拦截规则"), securityRulesTab)
			a.securityNav(tr("Trust & records", "信任与记录"), securityRecordsTab)
		})
		ui.TabPanels(a.securityTab, a.settingsSecurityPolicy, a.settingsSecuritySandbox, a.settingsSecurityRules, a.settingsSecurityRecords).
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

// settingsSecurityPolicy is the first group: the approval mode, the standing
// allows and the approval records at the bottom.
func (a *app) settingsSecurityPolicy() {
	settingsPage(func() {
		settingsCard(tr("Approval policy", "审批策略"), func() {
			a.selectField(tr("Approval mode", "审批模式"), a.fApproval, []string{"auto", "ask"}, approvalName)
			a.settingsUnsafeNote()
		})
		settingsCard(tr("Standing allows", "始终允许"), a.settingsStandingAllows)
		a.settingsApprovalLog()
	})
}

// settingsSecuritySandbox is the second group: the sandbox mode and its path
// rules.
func (a *app) settingsSecuritySandbox() {
	settingsPage(func() {
		settingsCard(tr("Sandbox mode", "沙箱模式"), func() {
			a.selectField(tr("Sandbox", "沙箱"), a.fSandbox, []string{"workspace_write", "off", "danger_full_access"}, sandboxName)
			a.selectField(tr("Shell network", "命令网络"), a.fSandboxNet, []string{"allow", "block"}, sandboxNetName)
			a.settingsUnsafeNote()
		})
		settingsCard(tr("Sandbox rules", "沙箱规则"), a.settingsRules)
	})
}

// settingsUnsafeNote tells the person that the session-only unsafe mode is
// running, and that choosing another approval or sandbox mode here and
// saving leaves it.
func (a *app) settingsUnsafeNote() {
	if a.modeShown() != approval.Unsafe {
		return
	}
	ui.Text(tr("Unsafe mode is on for this session: tools run without asking and the sandbox is off. Choosing another mode here and saving turns it off.",
		"本次会话已开启无限制模式：工具不再询问，沙箱也处于关闭状态。在此选择其他模式并保存后会退出无限制模式。")).
		Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(3))
}

// settingsSecurityRules is the third group: the program blacklist, the
// command rules and the network rules.
func (a *app) settingsSecurityRules() {
	settingsPage(func() {
		settingsCard(tr("Program blacklist", "程序黑名单"), a.settingsPrograms)
		settingsCard(tr("Command rules", "命令规则"), a.settingsCommands)
		settingsCard(tr("Network rules", "网络规则"), a.settingsNetworkRules)
	})
}

// settingsSecurityRecords is the fourth group: the trusted folders, the hooks,
// the snapshot quota and the audit trail at the bottom.
func (a *app) settingsSecurityRecords() {
	settingsPage(func() {
		settingsCard(tr("Trusted folders", "信任目录"), a.settingsTrust)
		settingsCard(tr("Hooks", "Hooks"), a.settingsHooks)
		a.settingsRemote()
		settingsCard(tr("Snapshots", "快照"), func() {
			settingsRow(tr("Snapshots kept per chat", "每个聊天保留快照数"), func() {
				ui.TextInput(a.fSnapKeep).Placeholder("20").
					Style(s.Width(96), s.Height(32), s.Padding(4, 9), s.Radius(9),
						s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
						s.FontSize(13), s.TextColor(fgText))
			})
		})
		a.settingsAuditLog()
	})
}
