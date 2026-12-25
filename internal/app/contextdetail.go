// The read-only drill-downs of the context panel: each part of the meter
// opens a listing of what is inside it. Nothing here edits the system prompt,
// the tool list or the messages; the only actions open a file in the panel,
// the settings page that holds the setting, or the compaction summary
// editor (summaryedit.go), which is the one message edit allowed.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/prompt"
	"yy/internal/transcript"
	"yy/internal/ui/kit"
)

// The keys of the context parts that open a detail under the legend.
const (
	ctxDetailSystem   = "system"
	ctxDetailTools    = "tools"
	ctxDetailMessages = "messages"
	ctxDetailMCP      = "mcp"
	ctxDetailSkills   = "skills"
)

// Bounds of the read-only drill-downs: the preview of the system prompt and
// of the compaction summary, and the height of the scrolling detail box.
const (
	contextDetailMaxRunes      = 1200
	contextDetailSummaryRunes  = 500
	contextDetailMaxHeight     = 150
	contextDetailOpenSettings  = "Open settings"
	contextDetailOpenAgentsDoc = "Open AGENTS.md"
)

// contextBlockInfo is one block of the <context> text of the first message.
type contextBlockInfo struct {
	Tag    string
	Path   string
	Tokens int64
}

// contextBlockTags are the blocks contextBlockList reports, in any order:
// the environment, the AGENTS.md files, the skills index, the memory index
// and the MCP server names.
var contextBlockTags = []string{"environment", "user_instructions", "project_instructions", "skills", "memory", "mcp"}

// toggleContextDetail opens or closes the drill-down of one part.
func (a *app) toggleContextDetail(key string) {
	if a.ctxDetail.Peek() == key {
		a.ctxDetail.Set("")
		return
	}
	a.ctxDetail.Set(key)
}

// contextDetailView is the drill-down under the legend: the part picked, its
// title and a read-only listing in a box that scrolls on its own.
func (a *app) contextDetailView() {
	ui.DynamicOn(func() string {
		id := a.ctxDetail.Get()
		if id == "" {
			return ""
		}
		return id + "|" + contextPartsKey(a.ctxUsage.Get())
	}, func(string) {
		id := a.ctxDetail.Peek()
		if id == "" {
			return
		}
		u := a.ctxUsage.Get()
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(contextDetailTitle(id, u)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText))
				ui.Spacer()
				a.messageButton(tr("Close details", "关闭明细"), kit.CloseIcon, func() { a.ctxDetail.Set("") })
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(contextDetailMaxHeight)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(8), s.Radius(8), s.Background(bgField)).Children(func() {
					a.contextDetailBody(id)
				})
			})
		})
	})
}

// contextDetailTitle names the part the drill-down belongs to and its tokens.
// The messages drill-down names the summary as editable, since that is the
// one edit its listing offers; every other part stays read-only.
func contextDetailTitle(id string, u contextUsage) string {
	for _, p := range u.Parts {
		if p.Key == id {
			if id == ctxDetailMessages {
				return fmt.Sprintf(tr("%s · %s tokens · summary editable", "%s · %s token · 摘要可编辑"), p.Name, fmtTokens(p.Tokens))
			}
			return fmt.Sprintf(tr("%s · %s tokens · read-only", "%s · %s token · 只读"), p.Name, fmtTokens(p.Tokens))
		}
	}
	return tr("Details · read-only", "明细 · 只读")
}

// contextDetailBody fills the drill-down box for one part.
func (a *app) contextDetailBody(id string) {
	switch id {
	case ctxDetailSystem:
		a.contextDetailSystem()
	case ctxDetailTools:
		a.contextDetailTools()
	case ctxDetailMessages:
		a.contextDetailMessages()
	case ctxDetailMCP:
		a.contextDetailMCP()
	case ctxDetailSkills:
		a.contextDetailSkills()
	}
}

// contextDetailSystem shows a read-only preview of the instructions the
// model gets, and opens an AGENTS.md that is part of them.
func (a *app) contextDetailSystem() {
	path := ""
	if a.cur != nil && a.cur.store != nil {
		path = a.cur.store.Path()
	}
	detailNote(tr("Read-only preview. The prompt is built from the mode, the tool surface, the reply style and AGENTS.md; it cannot be edited here.",
		"只读预览。提示词由当前模式、工具范围、回复风格与 AGENTS.md 组成，这里不能编辑。"))
	if p := a.agentsDocPath(); p != "" {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Button(tr(contextDetailOpenAgentsDoc, "打开 AGENTS.md")).OnClick(func() {
				a.ctxOpen.Set(false)
				a.showInPanel(p)
			})
		})
	} else {
		detailNote(tr("No AGENTS.md in this chat's folders or your yy folder.", "当前聊天文件夹与用户目录都没有 AGENTS.md。"))
	}
	ui.Text(contextPreview(a.instructions(path), contextDetailMaxRunes)).Style(s.FontSize(11), s.TextColor(fgMuted))
}

// agentsDocPath is the AGENTS.md the Open button opens: the project file
// closest to the chat's folder when there is one, else the person's own.
func (a *app) agentsDocPath() string {
	f := a.folderFor(a.cur)
	files := prompt.ProjectFiles(f.cwd, f.gitRoot)
	for i := len(files) - 1; i >= 0; i-- {
		if info, err := os.Stat(files[i]); err == nil && !info.IsDir() {
			return files[i]
		}
	}
	if p := f.userFile(); p != "" {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// contextDetailTools lists every mounted tool with the tokens its name,
// description and schema take, largest first.
func (a *app) contextDetailTools() {
	list := a.tools()
	type toolLine struct {
		name   string
		tokens int64
	}
	lines := make([]toolLine, 0, len(list))
	for _, tl := range list {
		lines = append(lines, toolLine{tl.Name(), toolSchemaTokens(tl)})
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].tokens != lines[j].tokens {
			return lines[i].tokens > lines[j].tokens
		}
		return lines[i].name < lines[j].name
	})
	detailNote(fmt.Sprintf(tr("%d tools mounted for this chat: name, description and schema.",
		"当前聊天挂载了 %d 个工具：名称、说明与 schema。"), len(lines)))
	for _, ln := range lines {
		detailLine(ln.name, ln.tokens)
	}
}

// contextDetailMessages shows how many messages and turns are in the window,
// the compaction summary when there is one, and the blocks of <context>.
func (a *app) contextDetailMessages() {
	var items []*message.Message
	meta := transcript.Meta{}
	if a.cur != nil && a.cur.store != nil {
		items = a.cur.store.ItemsCopy()
		meta = a.cur.store.MetaCopy()
	}
	ctx := ""
	if len(items) > 0 {
		ctx = contextMessageText(items)
	} else if a.cur != nil {
		ctx = a.contextBlock(a.cur)
	}
	detailNote(fmt.Sprintf(tr("%d messages in the window · %d turns", "窗口内 %d 条消息 · %d 轮"), len(items), meta.Turn))
	if text, tokens, ok := contextSummary(items); ok {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Compaction summary", "压缩摘要")).Style(s.FontSize(11.5), s.TextColor(fgText))
			ui.Spacer()
			ui.Text(fmtTokens(tokens)).Style(s.FontSize(11), s.TextColor(fgFaint))
			ui.Button(tr("Edit summary", "编辑摘要")).OnClick(a.openSummaryEdit).
				Disabled(func() bool { return a.busy.Get() })
		})
		ui.Text(contextPreview(text, contextDetailSummaryRunes)).Style(s.FontSize(11), s.TextColor(fgMuted))
	} else {
		detailNote(tr("No compaction summary in this chat.", "此会话没有压缩摘要。"))
	}
	ui.Text(tr("Context block", "上下文块")).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(fgText))
	blocks := contextBlockList(ctx)
	if len(blocks) == 0 {
		detailNote(tr("No <context> block yet.", "还没有 <context> 块。"))
		return
	}
	for _, b := range blocks {
		label := contextBlockLabel(b.Tag)
		if b.Path != "" {
			label += " · " + filepath.Base(b.Path)
		}
		detailLine(label, b.Tokens)
	}
}

// contextDetailMCP lists the configured MCP servers, whether each is on and
// how it connects, with the way to the settings that change them.
func (a *app) contextDetailMCP() {
	cfg := a.cfgCopy()
	detailNote(tr("Source: config.json in your yy folder. Change servers in Settings.",
		"来源：用户 yy 目录的 config.json。修改请到设置。"))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Button(tr(contextDetailOpenSettings, "打开设置")).OnClick(a.contextOpenSettings)
	})
	names := mcpServerNames(cfg.MCPServers)
	if len(names) == 0 {
		detailNote(tr("No MCP servers configured.", "未配置 MCP 服务。"))
	}
	for _, name := range names {
		srv := cfg.MCPServers[name]
		state := tr("on", "启用")
		if !srv.EnabledOn() {
			state = tr("off", "已关闭")
		}
		kind := "stdio"
		if strings.TrimSpace(srv.URL) != "" {
			kind = "HTTP"
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(name).Style(s.FontSize(11.5), s.TextColor(fgText))
			ui.Text("· "+state).Style(s.FontSize(11), s.TextColor(fgMuted))
			ui.Spacer()
			ui.Text(kind).Style(s.FontSize(10.5), s.TextColor(fgFaint))
		})
	}
	mount := tr("off", "关")
	if cfg.MCP.mountTools() {
		mount = tr("on", "开")
	}
	detailNote(tr("Mount MCP tools: ", "挂载 MCP 工具：") + mount)
}

// contextDetailSkills lists the skills this chat's folders offer, where each
// came from and whether it enters the model's context, with the way to the
// settings that change the provider.
func (a *app) contextDetailSkills() {
	cfg := a.cfgCopy()
	detailNote(tr("Source: your yy folder and, in a trusted project, its .agents/skills and .yy/skills folders.",
		"来源：用户 yy 目录，以及受信任项目的 .agents/skills 与 .yy/skills 目录。"))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Button(tr(contextDetailOpenSettings, "打开设置")).OnClick(a.contextOpenSettings)
	})
	list := a.skillsFor(a.cur)
	if len(list) == 0 {
		detailNote(tr("No skills found for this chat's folders.", "当前聊天文件夹没有技能。"))
	}
	f := a.folderFor(a.cur)
	userRoot := filepath.Clean(f.userSkills())
	for _, sk := range list {
		source := tr("project", "项目")
		if userRoot != "." && strings.HasPrefix(filepath.Clean(sk.Path), userRoot+string(filepath.Separator)) {
			source = tr("user", "用户")
		}
		if !sk.ModelInvocation {
			source += tr(" · not in the model context", " · 不进入模型上下文")
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(sk.Name).Style(s.FontSize(11.5), s.TextColor(fgText))
				ui.Text("· "+source).Style(s.FontSize(11), s.TextColor(fgMuted))
			})
			ui.Text(sk.Path).Style(s.FontSize(10), s.TextColor(fgFaint))
		})
	}
	prov := tr("off", "关")
	if cfg.Skills.provider() {
		prov = tr("on", "开")
	}
	detailNote(tr("Skills provider: ", "技能提供器：") + prov)
}

// contextOpenSettings closes the panel and opens the Model page of the
// settings, where the MCP servers and the skills provider live.
func (a *app) contextOpenSettings() {
	a.ctxOpen.Set(false)
	a.openSettingsOn(settingsModelTab)
}

// detailLine is one name-and-tokens row of a drill-down.
func detailLine(label string, tokens int64) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(fgText))
		ui.Spacer()
		ui.Text(fmtTokens(tokens)).Style(s.FontSize(11), s.TextColor(fgFaint))
	})
}

// detailNote is one muted line of a drill-down.
func detailNote(text string) {
	ui.Text(text).Style(s.FontSize(10.5), s.TextColor(fgFaint))
}

// contextPreview cuts text to max runes and marks the cut with an ellipsis.
func contextPreview(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	return string(r[:max]) + "…"
}

// contextSummary finds the compaction summary in the transcript: the message
// that starts with the [Summary] marker. It returns its text without the
// marker and the tokens the whole message takes.
func contextSummary(items []*message.Message) (string, int64, bool) {
	_, text, ok := summaryMessage(items)
	if !ok {
		return "", 0, false
	}
	return strings.TrimSpace(strings.TrimPrefix(text, "[Summary]\n")), int64(textTokens(text)), true
}

// contextBlockList lists the blocks of the <context> text in order: the tag,
// the path attribute when the block names a file, and the tokens the block
// takes.
func contextBlockList(ctx string) []contextBlockInfo {
	var out []contextBlockInfo
	pos := 0
	for pos < len(ctx) {
		i := strings.IndexByte(ctx[pos:], '<')
		if i < 0 {
			break
		}
		i += pos
		if i+1 >= len(ctx) || ctx[i+1] == '/' {
			pos = i + 1
			continue
		}
		j := i + 1
		for j < len(ctx) && isTagByte(ctx[j]) {
			j++
		}
		tag := ctx[i+1 : j]
		if !isContextBlockTag(tag) {
			pos = i + 1
			continue
		}
		gt := strings.IndexByte(ctx[i:], '>')
		if gt < 0 {
			break
		}
		openTag := ctx[i : i+gt+1]
		closeTag := "</" + tag + ">"
		k := strings.Index(ctx[i:], closeTag)
		if k < 0 {
			pos = i + 1
			continue
		}
		span := ctx[i : i+k+len(closeTag)]
		out = append(out, contextBlockInfo{Tag: tag, Path: contextBlockPath(openTag), Tokens: int64(textTokens(span))})
		pos = i + k + len(closeTag)
	}
	return out
}

// isTagByte reports whether b can be part of a tag name.
func isTagByte(b byte) bool {
	return b == '_' || b == '-' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// isContextBlockTag reports whether tag is one contextBlockList reports.
func isContextBlockTag(tag string) bool {
	for _, t := range contextBlockTags {
		if t == tag {
			return true
		}
	}
	return false
}

// contextBlockPath reads the path attribute of an opening tag.
func contextBlockPath(openTag string) string {
	const key = `path="`
	i := strings.Index(openTag, key)
	if i < 0 {
		return ""
	}
	rest := openTag[i+len(key):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return ""
	}
	return rest[:j]
}

// contextBlockLabel names a <context> block in the interface language.
func contextBlockLabel(tag string) string {
	switch tag {
	case "environment":
		return tr("Environment", "环境")
	case "user_instructions":
		return tr("User instructions", "用户指令")
	case "project_instructions":
		return tr("Project instructions", "项目指令")
	case "skills":
		return tr("Skills index", "技能索引")
	case "memory":
		return tr("Memory index", "记忆索引")
	case "mcp":
		return tr("MCP servers", "MCP 服务")
	}
	return tag
}
