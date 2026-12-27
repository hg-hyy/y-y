// The settings index: the titles of the four pages, their cards and rows,
// so the search box of the settings dialog finds a setting by name, in
// either language, and opens the page it lives on.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/toolsurface"
)

// settingsSpot is one place the settings index knows: the page (its tab
// and, on the security page, its sub-tab) and the card or row title
// there. Both languages are kept, so a search in either finds it whichever
// language the interface is in.
type settingsSpot struct {
	tab     int
	sub     int // the security sub-tab; -1 on the pages without one
	page    [2]string
	group   [2]string // the security sub-tab name; empty elsewhere
	section [2]string // the card a row sits in; empty for a card
	title   [2]string
}

// settingsIndexBuilder collects the spots in index order.
type settingsIndexBuilder struct{ spots []settingsSpot }

// card adds a card or section title of a page.
func (b *settingsIndexBuilder) card(tab, sub int, page, group, title [2]string) {
	b.spots = append(b.spots, settingsSpot{tab: tab, sub: sub, page: page, group: group, title: title})
}

// row adds the title of a row inside a card.
func (b *settingsIndexBuilder) row(tab, sub int, page, group, section, title [2]string) {
	b.spots = append(b.spots, settingsSpot{tab: tab, sub: sub, page: page, group: group, section: section, title: title})
}

// settingsIndex is every title the settings pages show, in the order of
// the navigation, the security sub-tabs and the cards on each page. The
// titles match the ones the pages render: TestSettingsIndexMatchesPages
// walks the index and checks each one shows on its page.
func settingsIndex() []settingsSpot {
	var b settingsIndexBuilder
	general := [2]string{"General", "通用"}
	model := [2]string{"Model", "模型"}
	security := [2]string{"Security", "安全"}
	usage := [2]string{"Usage", "用量"}
	empty := [2]string{}
	none := -1

	// General: appearance, language, reply style, shortcuts, startup,
	// notifications, the preference cards and updates.
	appearance := [2]string{"Appearance", "外观"}
	b.card(settingsGeneralTab, none, general, empty, appearance)
	b.row(settingsGeneralTab, none, general, empty, appearance, [2]string{"Glass blur", "玻璃模糊"})
	b.row(settingsGeneralTab, none, general, empty, appearance, [2]string{"Minimap", "小地图"})
	b.row(settingsGeneralTab, none, general, empty, appearance, [2]string{"Separate folder per chat", "每个聊天独立工作目录"})
	b.card(settingsGeneralTab, none, general, empty, [2]string{"Language", "语言"})
	reply := [2]string{"Reply style", "回复风格"}
	b.card(settingsGeneralTab, none, general, empty, reply)
	b.row(settingsGeneralTab, none, general, empty, reply, [2]string{"Style", "风格"})
	shortcuts := [2]string{"Shortcuts", "快捷键"}
	b.card(settingsGeneralTab, none, general, empty, shortcuts)
	for _, t := range [][2]string{
		{"Filter shortcuts", "筛选快捷键"},
		{"Send message", "发送消息"},
		{"Voice input", "语音输入"},
		{"Show window", "显示窗口"},
		{"New chat", "新建聊天"},
		{"Stop task", "停止任务"},
		{"Stop generating", "停止生成"},
		{"Search in chats", "在聊天中搜索"},
		{"Open settings", "打开设置"},
		{"Toggle sidebar", "切换侧栏"},
		{"Toggle panel", "切换面板"},
		{"Full screen", "全屏"},
		{"Screenshot", "截图"},
		{"Previous chat", "上一个聊天"},
		{"Next chat", "下一个聊天"},
		{"Locate current chat", "定位当前聊天"},
		{"Voice input toggle", "语音输入开关"},
		{"Reset to defaults", "恢复默认"},
	} {
		b.row(settingsGeneralTab, none, general, empty, shortcuts, t)
	}
	startup := [2]string{"Startup", "启动"}
	b.card(settingsGeneralTab, none, general, empty, startup)
	b.row(settingsGeneralTab, none, general, empty, startup, [2]string{"Start on login", "开机启动"})
	notify := [2]string{"Notifications", "通知"}
	b.card(settingsGeneralTab, none, general, empty, notify)
	for _, t := range [][2]string{
		{"Desktop notifications", "桌面通知"},
		{"Notification sound", "提示音"},
	} {
		b.row(settingsGeneralTab, none, general, empty, notify, t)
	}
	b.card(settingsGeneralTab, none, general, empty, [2]string{"Persona", "人设"})
	b.card(settingsGeneralTab, none, general, empty, [2]string{"Instructions", "用户指令"})
	followUps := [2]string{"Follow-ups", "后续推荐"}
	b.card(settingsGeneralTab, none, general, empty, followUps)
	b.row(settingsGeneralTab, none, general, empty, followUps, [2]string{"Suggest follow-ups", "推荐后续问题"})
	fileChanges := [2]string{"File changes", "文件修改"}
	b.card(settingsGeneralTab, none, general, empty, fileChanges)
	b.row(settingsGeneralTab, none, general, empty, fileChanges, [2]string{"Show file changes in steps", "在步骤中显示文件修改"})
	diagnostics := [2]string{"Diagnostics", "诊断"}
	b.card(settingsGeneralTab, none, general, empty, diagnostics)
	b.row(settingsGeneralTab, none, general, empty, diagnostics, [2]string{"Record model requests", "记录模型请求"})
	updates := [2]string{"Updates", "更新"}
	b.card(settingsGeneralTab, none, general, empty, updates)
	for _, t := range [][2]string{
		{"Check for updates", "检查更新"},
		{"Check for updates automatically", "自动检查更新"},
		{"Release notes", "更新内容"},
	} {
		b.row(settingsGeneralTab, none, general, empty, updates, t)
	}

	// Model: the configured models, speech-to-text, MCP servers, skills,
	// memory and the tool groups.
	models := [2]string{"Models", "模型"}
	b.card(settingsModelTab, none, model, empty, models)
	for _, t := range [][2]string{
		{"Add model", "新增模型"},
		{"Export config", "导出配置"},
		{"Import config", "导入配置"},
		{"Active", "当前"},
		{"Edit", "编辑"},
		{"Delete", "删除"},
	} {
		b.row(settingsModelTab, none, model, empty, models, t)
	}
	stt := [2]string{"Speech-to-text", "语音转写"}
	b.card(settingsModelTab, none, model, empty, stt)
	for _, t := range [][2]string{
		{"Speech-to-text base URL", "语音转写接口地址"},
		{"Speech-to-text model", "语音转写模型"},
		{"Speech-to-text API key", "语音转写 API 密钥"},
	} {
		b.row(settingsModelTab, none, model, empty, stt, t)
	}
	mcp := [2]string{"MCP servers", "MCP 服务"}
	b.card(settingsModelTab, none, model, empty, mcp)
	b.row(settingsModelTab, none, model, empty, mcp, [2]string{"Mount MCP tools", "挂载 MCP 工具"})
	skills := [2]string{"Skills", "技能"}
	b.card(settingsModelTab, none, model, empty, skills)
	b.row(settingsModelTab, none, model, empty, skills, [2]string{"Use the skills provider", "使用技能提供器"})
	memory := [2]string{"Long-term memory", "长期记忆"}
	b.card(settingsModelTab, none, model, empty, memory)
	b.row(settingsModelTab, none, model, empty, memory, [2]string{"Keep long-term memory between chats", "在聊天之间保留长期记忆"})
	toolsCard := [2]string{"Tools", "工具"}
	b.card(settingsModelTab, none, model, empty, toolsCard)
	b.row(settingsModelTab, none, model, empty, toolsCard, [2]string{"Tool calls per turn", "每轮工具调用上限"})
	for _, g := range toolsurface.All() {
		if g.Switchable() {
			b.row(settingsModelTab, none, model, empty, toolsCard, toolGroupName(g))
		}
	}

	// Security: approval, sandbox, guard rules, trust and records.
	approval := [2]string{"Approval", "审批"}
	policy := [2]string{"Approval policy", "审批策略"}
	b.card(settingsSecurityTab, securityPolicyTab, security, approval, policy)
	b.row(settingsSecurityTab, securityPolicyTab, security, approval, policy, [2]string{"Approval mode", "审批模式"})
	b.card(settingsSecurityTab, securityPolicyTab, security, approval, [2]string{"Standing allows", "始终允许"})
	b.card(settingsSecurityTab, securityPolicyTab, security, approval, [2]string{"Approval log", "审批记录"})
	sandbox := [2]string{"Sandbox", "沙箱"}
	sandboxMode := [2]string{"Sandbox mode", "沙箱模式"}
	b.card(settingsSecurityTab, securitySandboxTab, security, sandbox, sandboxMode)
	b.row(settingsSecurityTab, securitySandboxTab, security, sandbox, sandboxMode, [2]string{"Shell network", "命令网络"})
	sandboxRules := [2]string{"Sandbox rules", "沙箱规则"}
	b.card(settingsSecurityTab, securitySandboxTab, security, sandbox, sandboxRules)
	b.row(settingsSecurityTab, securitySandboxTab, security, sandbox, sandboxRules, [2]string{"System rules", "系统规则"})
	b.row(settingsSecurityTab, securitySandboxTab, security, sandbox, sandboxRules, [2]string{"Custom rules", "自定义规则"})
	guard := [2]string{"Guard rules", "拦截规则"}
	b.card(settingsSecurityTab, securityRulesTab, security, guard, [2]string{"Program blacklist", "程序黑名单"})
	b.card(settingsSecurityTab, securityRulesTab, security, guard, [2]string{"Command rules", "命令规则"})
	b.card(settingsSecurityTab, securityRulesTab, security, guard, [2]string{"Network rules", "网络规则"})
	records := [2]string{"Trust & records", "信任与记录"}
	b.card(settingsSecurityTab, securityRecordsTab, security, records, [2]string{"Trusted folders", "信任目录"})
	b.card(settingsSecurityTab, securityRecordsTab, security, records, [2]string{"Hooks", "Hooks"})
	b.card(settingsSecurityTab, securityRecordsTab, security, records, [2]string{"Remote access", "远程接管"})
	snapshots := [2]string{"Snapshots", "快照"}
	b.card(settingsSecurityTab, securityRecordsTab, security, records, snapshots)
	b.row(settingsSecurityTab, securityRecordsTab, security, records, snapshots, [2]string{"Snapshots kept per chat", "每个聊天保留快照数"})
	b.card(settingsSecurityTab, securityRecordsTab, security, records, [2]string{"Audit log", "审计日志"})

	// Usage: the token cards.
	b.card(settingsUsageTab, none, usage, empty, [2]string{"Token usage", "Token 消耗"})
	b.card(settingsUsageTab, none, usage, empty, [2]string{"Overview", "总览"})
	b.card(settingsUsageTab, none, usage, empty, [2]string{"Discipline metrics", "纪律度量"})
	b.card(settingsUsageTab, none, usage, empty, [2]string{"Top chats", "用量排行"})
	b.card(settingsUsageTab, none, usage, empty, [2]string{"Chats", "聊天明细"})
	return b.spots
}

// settingsSpotHas reports whether a lower-case word is found in the spot's
// title, card, sub-tab or page name, in either language.
func settingsSpotHas(sp settingsSpot, word string) bool {
	for _, f := range [][2]string{sp.title, sp.section, sp.group, sp.page} {
		if strings.Contains(strings.ToLower(f[0]), word) || strings.Contains(strings.ToLower(f[1]), word) {
			return true
		}
	}
	return false
}

// settingsSpotStarts reports whether the spot's title starts with the
// lower-case query, in either language: those results come first.
func settingsSpotStarts(sp settingsSpot, query string) bool {
	return strings.HasPrefix(strings.ToLower(sp.title[0]), query) ||
		strings.HasPrefix(strings.ToLower(sp.title[1]), query)
}

// settingsSearch returns the spots matching query, every word of it found
// in the spot in either language: the ones whose title starts with the
// query first, the rest in index order.
func settingsSearch(query string) []settingsSpot {
	q := strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(q)
	if len(words) == 0 {
		return nil
	}
	var starts, rest []settingsSpot
	for _, sp := range settingsIndex() {
		match := true
		for _, w := range words {
			if !settingsSpotHas(sp, w) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if settingsSpotStarts(sp, q) {
			starts = append(starts, sp)
		} else {
			rest = append(rest, sp)
		}
	}
	return append(starts, rest...)
}

// settingsSpotTrail says where a spot is, as a result row shows it: the
// page, its sub-tab and the card, in the interface language.
func settingsSpotTrail(sp settingsSpot) string {
	parts := []string{tr(sp.page[0], sp.page[1])}
	if sp.group[0] != "" {
		parts = append(parts, tr(sp.group[0], sp.group[1]))
	}
	if sp.section[0] != "" {
		parts = append(parts, tr(sp.section[0], sp.section[1]))
	}
	return strings.Join(parts, " › ")
}

// openSettingsSpot shows the page of a spot and clears the search, so the
// navigation is back beside the page found.
func (a *app) openSettingsSpot(sp settingsSpot) {
	if sp.tab == settingsUsageTab {
		a.refreshUsage()
	}
	if sp.tab == settingsSecurityTab {
		if sp.sub >= 0 {
			a.securityTab.Set(sp.sub)
		} else {
			a.securityTab.Set(securityPolicyTab)
		}
	}
	a.settingsTab.Set(sp.tab)
	a.settingsQuery.Set("")
}

// settingsSearchBox is the search field at the top of the settings
// navigation: what is typed filters the index into the results below.
func (a *app) settingsSearchBox() {
	ui.TextInput(a.settingsQuery).
		Placeholder(tr("Search settings", "搜索设置")).
		Label(tr("Search settings", "搜索设置")).
		Style(s.Width(s.Fill), s.Height(30), s.Padding(4, 8), s.Radius(8),
			s.Margin(0, 0, 6, 0), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.FontSize(12), s.TextColor(fgText))
}

// settingsResults lists the spots matching query in place of the
// navigation; a click opens the page the spot is on.
func (a *app) settingsResults(query string) {
	spots := settingsSearch(query)
	if len(spots) == 0 {
		ui.Text(tr("No settings match.", "没有匹配的设置。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Padding(4, 8))
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		for _, sp := range spots {
			title := tr(sp.title[0], sp.title[1])
			ui.ButtonBase().Label(title).OnClick(func() { a.openSettingsSpot(sp) }).
				Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start),
					s.Gap(1), s.Padding(5, 8), s.Radius(8), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(bgNavHover))).
				Children(func() {
					ui.Text(title).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
					ui.Text(settingsSpotTrail(sp)).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
				})
		}
	})
}
