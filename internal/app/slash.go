package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// slashItem is one line of the / menu: a command of yy's own, a skill, or a
// custom command, with what it does.
type slashItem struct {
	Name        string
	Description string
}

// builtinSlashItems are yy's own commands, with what they do.
func builtinSlashItems() []slashItem {
	return []slashItem{
		{"/new", tr("Start a new chat", "开始新聊天")},
		{"/clear", tr("Clear this chat's messages", "清空当前聊天的消息")},
		{"/resume", tr("Resume a chat: /resume [name or id]", "恢复聊天：/resume [名称或 ID]")},
		{"/fork", tr("Fork this chat", "复制并分叉当前聊天")},
		{"/rename", tr("Rename this chat: /rename <name>", "重命名当前聊天：/rename <名称>")},
		{"/undo", tr("Undo the last turn's file changes", "撤销上一轮的文件修改")},
		{"/rewind-files", tr("Undo the last turn's file changes", "撤销上一轮的文件修改")},
		{"/skills", tr("List the skills this folder offers", "列出当前目录可用的技能")},
		{"/init", tr("Create this project's AGENTS.md from your ~/.yy/AGENTS.md", "基于 ~/.yy/AGENTS.md 创建本项目的 AGENTS.md")},
		{"/mcp", tr("List the configured MCP servers", "列出已配置的 MCP 服务器")},
		{"/model", tr("Show or change the model: /model [name]", "查看或切换模型：/model [名称]")},
		{"/context", tr("Show this chat's context, tokens and cost", "查看当前聊天的上下文、Token 与费用")},
		{"/diff", tr("List the file changes of this chat", "列出当前聊天的文件修改")},
		{"/export", tr("Export this chat to a Markdown file", "将当前聊天导出为 Markdown 文件")},
		{"/compact", tr("Summarize older history to free context", "总结较早的历史以释放上下文")},
		{"/worktree", tr("Work in a git worktree: /worktree [branch|off]", "在独立 git 工作树中工作：/worktree [分支名|off]")},
		{"/plan", tr("Read-only planning mode: /plan [on|off]", "只读规划模式：/plan [on|off]")},
		{"/unsafe", tr("Turn the session-only unsafe mode on or off: /unsafe [on|off]", "开启或关闭仅本次会话的无限制模式：/unsafe [on|off]")},
		{"/tools", tr("Mount only the four basic tools: /tools [on|off]", "仅挂载四个基础工具：/tools [on|off]")},
		{"/doctor", tr("Show yy's configuration and environment", "查看 yy 的配置与运行环境")},
		{"/help", tr("List the commands", "列出所有命令")},
		{"/stop", tr("Stop the run in flight", "停止正在运行的任务")},
		{"/exit", tr("Quit yy", "退出 yy")},
	}
}

// slashItems is what the / menu offers: the chat's skills and its custom
// commands first (they are the most specific), then yy's commands.
func (a *app) slashItems() []slashItem {
	var items []slashItem
	for _, sk := range a.skillsFor(a.cur) {
		items = append(items, slashItem{Name: "/" + sk.Name, Description: sk.Description})
	}
	for _, c := range a.commandsFor(a.cur) {
		items = append(items, slashItem{Name: "/" + c.Name, Description: c.Description})
	}
	return append(items, builtinSlashItems()...)
}

// slashMatches are the items the draft's / word matches, in order. The menu
// shows only while the draft is one word that starts with /, so a message
// being written never hides behind it.
func (a *app) slashMatches() []slashItem {
	d := strings.TrimSpace(a.draft.Get())
	if !strings.HasPrefix(d, "/") || strings.ContainsAny(d, " \t\n") {
		return nil
	}
	lower := strings.ToLower(d)
	var out []slashItem
	for _, it := range a.slashItems() {
		if strings.HasPrefix(strings.ToLower(it.Name), lower) {
			out = append(out, it)
		}
	}
	return out
}

// slashMenu lists the / items the draft matches; clicking one fills the
// composer with it, ready for arguments or Enter.
func (a *app) slashMenu() {
	items := a.slashMatches()
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6), s.Gap(2), s.MaxHeight(220)).Children(func() {
		for _, it := range items {
			item := it
			ui.ButtonBase().Label(item.Name).OnClick(func() {
				a.draft.Set(item.Name + " ")
				if a.field != nil {
					a.field.Focus()
				}
			}).Style(s.Padding(6, 10), s.Radius(9), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgFieldHover))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(item.Name).Style(s.FontSize(13), s.Font("monospace"), s.TextColor(fgText))
					if item.Description != "" {
						ui.Text(item.Description).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1))
					}
				})
			})
		}
	})
}
