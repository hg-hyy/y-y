// The tools card of the model page: the switchable tool groups the model is
// given, each a foldable card with its switch at the heading and the list of
// its tools (name and description) inside.
package app

import (
	"encoding/json"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/desktop"
	"yy/internal/toolsurface"
)

// settingsTools is the tools card: the per-turn tool call budget, then one
// foldable card per switchable group from the tool surface table. A click
// on a group's title opens and closes its tool list, and the switch at the
// right turns the group on or off. Core is always on; the MCP gateway
// follows the mount switch.
func (a *app) settingsTools() {
	settingsRow(tr("Tool calls per turn", "每轮工具调用上限"), func() {
		a.settingsSelect(a.fToolCalls, a.toolCallOptions(), tr("Tool calls per turn", "每轮工具调用上限"))
	})
	ui.Text(tr("When a turn reaches the limit, tools stop and the reply offers Continue to start a new turn with a fresh budget.",
		"达到上限时本轮停止调用工具，回复下方提供“继续”按钮开始新一轮，工具调用次数重新计算。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	ui.Text(tr("Choose the tool groups the model gets. Core tools are always on.",
		"选择模型可用的工具组；核心工具始终开启。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	for _, g := range toolsurface.All() {
		if !g.Switchable() {
			continue
		}
		a.toolGroupCard(g)
	}
}

// toolGroupCard is one switchable tool group: a foldable heading with the
// group's switch at its right, opening onto the list of the group's tools.
func (a *app) toolGroupCard(g toolsurface.Group) {
	disabled := g.Requires == toolsurface.RequiresWindows && !desktop.Supported()
	label := toolGroupLabel(g)
	if disabled {
		label += tr(" (Windows only)", "（仅 Windows）")
	}
	open := ui.NewSignal(false)
	settingsCardOpen(label, "", func() {
		el := settingsSwitch(a.toolGroupSignal(g.Name), label)
		if disabled {
			el.Disabled(true)
		}
	}, open, func() {
		for _, name := range g.Tools {
			toolItem(name)
		}
	})
}

// toolItem is one tool in a group's list: its name at the left and what it
// does beside it.
func toolItem(name string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
		ui.Text(name).Style(s.Width(150), s.NoShrink(true), s.FontSize(12),
			s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(1))
		ui.Text(toolDescription(name)).Style(s.Grow(1), s.MinWidth(0),
			s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3))
	})
}

// toolDescription says what a tool does in the interface language.
func toolDescription(name string) string {
	if d, ok := toolTexts[name]; ok {
		return tr(d[0], d[1])
	}
	return ""
}

// toolTexts are the tool descriptions the settings list shows, in English
// and Chinese, keyed by tool name. The English is the tool's own description
// (TestToolsSettingsListsTools checks it stays in sync).
var toolTexts = map[string][2]string{
	"browser_open":       {"Open a URL or local HTML file in the right-panel browser and wait.", "在右侧面板浏览器中打开网址或本地 HTML 文件并等待加载"},
	"browser_snapshot":   {"Read the right-panel page: title, URL, text, numbered elements.", "读取右侧面板页面：标题、网址、文本和带编号的元素"},
	"browser_screenshot": {"Take a PNG screenshot of the right-panel browser page as an image.", "截取右侧面板浏览器页面的 PNG 截图"},
	"browser_click":      {"Click an element by snapshot ref or CSS selector.", "按快照编号或 CSS 选择器点击页面元素"},
	"browser_type":       {"Type text into a page input; optionally press Enter.", "向页面输入框输入文本，可选按回车"},
	"browser_eval":       {"Run JavaScript in the right-panel page and return its result.", "在右侧面板页面中运行 JavaScript 并返回结果"},
	"desktop_screenshot": {"Take a PNG screenshot of this computer's screen as an image.", "截取本机屏幕的 PNG 截图"},
	"desktop_windows":    {"List visible top-level windows: id, title, class, bounds.", "列出可见的顶层窗口：编号、标题、类名、位置尺寸"},
	"desktop_focus":      {"Bring a window from desktop_windows to the front.", "将 desktop_windows 列出的窗口切到前台"},
	"desktop_mouse":      {"Move, click or scroll the mouse at a screen pixel.", "在屏幕像素位置移动、点击或滚动鼠标"},
	"desktop_keyboard":   {"Type text into the focused window or press a key chord.", "向焦点窗口输入文本或按下组合键"},
	"desktop_uia":        {"Read a window's controls or invoke, set or read one by ref.", "读取窗口控件，或按编号操作、设置、读取某个控件"},
	"desktop_window":     {"Move, resize, close, minimize, maximize or restore a window; list monitors.", "移动、缩放、关闭、最小化、最大化或还原窗口；列出显示器"},
	"desktop_clipboard":  {"Read, replace or clear the clipboard text.", "读取、替换或清空剪贴板文本"},
	"desktop_procs":      {"List running processes or end one.", "列出运行中的进程或结束某个进程"},
	"memory_read":        {"Read one long-term memory note by name (without .md). Scope defaults to the project.", "按名称读取一条长期记忆（不含 .md），范围默认为当前项目"},
	"memory_search":      {"Search long-term memory notes by text (case-insensitive) across name, description and content. Scope defaults to the project.", "按文本搜索长期记忆（不区分大小写，匹配名称、描述和内容），范围默认为当前项目"},
	"memory_list":        {"List the long-term memory notes of a scope (name, type, description, updated date). Scope defaults to the project.", "列出某个范围内的长期记忆（名称、类型、描述、更新时间），范围默认为当前项目"},
	"memory_write":       {"Create or update a long-term memory note (type: user, feedback, project or reference). Scope defaults to the project; use global only for facts that apply to every project. source defaults to assistant; use tool for a note distilled from a tool result; a note the person stated (source: user) cannot be overwritten by a model write. Numbers, paths, ports, error codes and version numbers in the note must appear in this chat's user messages or tool results.", "创建或更新一条长期记忆（类型：user、feedback、project、reference）；范围默认为当前项目，global 仅用于对所有项目都成立的事实；source 默认为 assistant，来自工具结果的笔记写 tool，用户亲口陈述的笔记（source: user）模型写入不能覆盖；笔记中的数字、路径、端口、错误码与版本号必须出现在本次聊天的用户消息或工具结果中"},
	"memory_delete":      {"Delete a long-term memory note by name. Scope defaults to the project.", "按名称删除一条长期记忆，范围默认为当前项目"},
	"worklog_search":     {"Search the task work log (newest day first) for lines matching a query; returns the day and the line.", "在任务工作日志中搜索匹配的行（最新日期优先），返回日期和该行"},
	"worklog_read":       {"Read one day of the task work log (YYYY-MM-DD); omit day for today.", "读取某一天的任务工作日志（YYYY-MM-DD），省略日期则读今天"},
	"worklog_write":      {"Append one work-log entry for a finished task: task and result required; decisions, dead_ends, environment, open, cost are one short line each (entry under 1 KB).", "为完成的任务追加一条工作日志：task 和 result 必填；decisions、dead_ends、environment、open、cost 各一行短文本（每条不超过 1 KB）"},
	"ssh":                {"Run a shell command on a remote host over SSH (host key checked).", "通过 SSH 在远程主机上执行 shell 命令（校验主机密钥）"},
	"ssh_file":           {"Read, write or list a remote path over SFTP (op: read/write/list).", "通过 SFTP 读取、写入或列出远程路径（op：read/write/list）"},
	"run_script":         {"Run a read-only JavaScript snippet (read, search, fetch, store, load, print); only its output returns.", "运行只读 JavaScript 片段（read、search、fetch、store、load、print），仅返回其输出"},
	"skill_install":      {"Install a skill from SKILL.md text into the user's skills folder.", "根据 SKILL.md 文本把技能安装到用户技能目录"},
	"mcp_add":            {"Add a stdio or HTTP MCP server to config.json (replaces same name).", "向 config.json 添加 stdio 或 HTTP MCP 服务（同名则替换）"},
	"research":           {"Delegate a research question to a read-only subagent with its own context; it reads files, memory or the web and returns a report. It cannot write files, run commands or ask the user.", "把调研问题交给只读子代理（独立上下文）；它可读取文件、记忆或网页并返回报告，不能写文件、执行命令或询问用户"},
	"fanout":             {"Run 1-3 independent research questions in parallel, each in its own read-only subagent context, and return their numbered reports together. Use when the questions do not depend on each other's answers; it cannot write files, run commands or ask the user.", "并行运行 1–3 个独立调研问题（各自独立的只读子代理上下文），按序号合并返回报告；各问题互不依赖时使用，不能写文件、执行命令或询问用户"},
	"library_add":        {"Store a URL (optional same-host crawl) or a workspace file in .yy/library, deduplicated; returns lib:<id>.", "把 URL（可选同站爬取）或工作区文件存入 .yy/library，按内容去重；返回用于引用的 lib:<id>"},
	"library_search":     {"Search library items by words and tags; returns ids, titles and snippets.", "按关键词与标签检索资料库条目，返回 id、标题与片段"},
	"library_open":       {"Read a library item by id, with line numbers for lib:<id> #L12-L20 citations.", "按 id 读取资料库条目，带行号以便用 lib:<id> #L12-L20 引用"},
	"library_index":      {"Rebuild the library index from items/*.md and report the item count.", "从 items/*.md 重建资料库索引并报告条目数"},
	"search_chats":       {"Search past chats by words (every word must match; quote a phrase) across titles, messages and archived turns; returns chat id, turn and snippet. Give chat_id with from_turn/to_turn to read those turns in full.", "按关键词搜索历史会话（多个词需同时命中，可用引号短语），覆盖标题、消息与压缩归档，返回会话 id、轮次与片段；给出 chat_id 与 from_turn/to_turn 可读取这些轮次的完整原文"},
}

// toolGroupLabel names a tool group in the interface language.
// toolGroupName is the name of a tool group in both languages: the card
// heading and the settings index both read it from here.
func toolGroupName(g toolsurface.Group) [2]string {
	switch g.Name {
	case "browser":
		return [2]string{"Browser", "浏览器"}
	case "desktop":
		return [2]string{"Desktop", "桌面"}
	case "memory":
		return [2]string{"Memory", "记忆"}
	case "remote":
		return [2]string{"Remote (SSH)", "远程 (SSH)"}
	case "script":
		return [2]string{"Script", "脚本"}
	case "install":
		return [2]string{"Install", "安装"}
	case "research":
		return [2]string{"Research", "调研"}
	case "library":
		return [2]string{"Library", "资料库"}
	}
	return [2]string{g.Label, g.Label}
}

// toolGroupLabel is the name of a tool group in the interface language.
func toolGroupLabel(g toolsurface.Group) string {
	p := toolGroupName(g)
	return tr(p[0], p[1])
}

// toolGroupSignal is the settings signal of a switchable tool group.
func (a *app) toolGroupSignal(name string) *ui.Signal[bool] {
	switch name {
	case "browser":
		return a.fToolBrowser
	case "desktop":
		return a.fToolDesktop
	case "memory":
		return a.fMemory
	case "remote":
		return a.fToolRemote
	case "script":
		return a.fToolScript
	case "install":
		return a.fToolInstall
	case "research":
		return a.fToolResearch
	case "library":
		return a.fToolLibrary
	}
	return nil
}

// fullToolConfig is a config with every switchable tool group on, for the
// tests.
func fullToolConfig() config {
	flag := func() *bool { v := true; return &v }
	return config{Tools: toolConfig{
		Browser: flag(), Desktop: flag(), Memory: flag(), Remote: flag(),
		Script: flag(), Install: flag(), Research: flag(), Library: flag(),
	}}
}

// toolSchemaChars is how many characters the mounted tools' descriptions and
// JSON schemas take for cfg.
func toolSchemaChars(cfg config) int {
	a := &app{cfg: cfg}
	total := 0
	for _, tl := range a.tools() {
		st, ok := tl.(tool.SchemaTool)
		if !ok {
			continue
		}
		raw, err := json.Marshal(st.Schema())
		if err != nil {
			continue
		}
		total += len(raw) + len(tl.Description())
	}
	return total
}
