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
		{"/search", tr("Search chat history: /search <words or \"quoted phrase\"> [--all] [--tools]", "搜索聊天记录：/search <关键词或\"短语\"> [--all] [--tools]")},
		{"/fork", tr("Fork this chat", "复制并分叉当前聊天")},
		{"/rename", tr("Rename this chat: /rename <name>", "重命名当前聊天：/rename <名称>")},
		{"/undo", tr("Undo the last turn's file changes", "撤销上一轮的文件修改")},
		{"/rewind-files", tr("Undo the last turn's file changes", "撤销上一轮的文件修改")},
		{"/trash", tr("Shell deletes kept in .yy/trash: /trash [list|restore <id|latest>|empty]", "查看回收站 .yy/trash：/trash [list|restore <编号|latest>|empty]")},
		{"/skills", tr("List the skills this folder offers", "列出当前目录可用的技能")},
		{"/init", tr("Create this project's AGENTS.md from your ~/.yy/AGENTS.md", "基于 ~/.yy/AGENTS.md 创建本项目的 AGENTS.md")},
		{"/mcp", tr("List the configured MCP servers", "列出已配置的 MCP 服务器")},
		{"/model", tr("Show or change the model: /model [name]", "查看或切换模型：/model [名称]")},
		{"/context", tr("Show this chat's context, tokens and cost", "查看当前聊天的上下文、Token 与费用")},
		{"/diff", tr("List the file changes of this chat", "列出当前聊天的文件修改")},
		{"/export", tr("Export this chat to a Markdown file", "将当前聊天导出为 Markdown 文件")},
		{"/handover", tr("Write handover.md so another session or person can take over", "生成交接文档 handover.md，便于另一个会话或人接手")},
		{"/compact", tr("Summarize older history to free context", "总结较早的历史以释放上下文")},
		{"/memory", tr("Show yy's long-term memory: /memory [list|forget|tidy]", "查看 yy 的长期记忆：/memory [list|forget|tidy]")},
		{"/remember", tr("Save a note to long-term memory: /remember <text> [global|project]", "把一段话记入长期记忆：/remember <内容> [global|project]")},
		{"/worktree", tr("Work in a git worktree: /worktree [branch [base]|off [--force]|list]", "在独立 git 工作树中工作：/worktree [分支名 [基线]|off [--force]|list]")},
		{"/side", tr("Quick read-only side chat with a brief of this chat: /side [question|off]", "只读侧栏对话（带当前聊天简报，不污染主线）：/side [问题|off]")},
		{"/review", tr("Read-only code review in the side chat: /review [risk|tests|simplify] [focus]", "只读代码审查（在侧栏对话中进行）：/review [risk|tests|simplify] [关注点]")},
		{"/recap", tr("Recap this chat locally: questions, replies, changed files", "在本地回顾当前聊天：提问、回复与改动的文件")},
		{"/plan", tr("Read-only planning mode: /plan [on|off]", "只读规划模式：/plan [on|off]")},
		{"/grill-me", tr("Interview you about a plan before doing it: /grill-me [on|off|topic]", "先就方案逐题追问你，不直接动手：/grill-me [on|off|主题]")},
		{"/unsafe", tr("Turn the session-only unsafe mode on or off: /unsafe [on|off]", "开启或关闭仅本次会话的无限制模式：/unsafe [on|off]")},
		{"/tools", tr("Mount only the basic tools (read_file, write_file, edit_file, bash, rg): /tools [on|off]", "仅挂载基础工具（read_file、write_file、edit_file、bash、rg）：/tools [on|off]")},
		{"/schedule", tr("Timed prompts: /schedule [list|add|remove|on|off|run]", "定时任务：/schedule [list|add|remove|on|off|run]")},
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

// slashQuery is the / word the draft is typing, in lower case, or "" when
// the draft is not one word starting with /. The menu shows only while the
// draft is such a word, so a message being written never hides behind it.
func (a *app) slashQuery() string {
	d := a.draft.Get()
	if !strings.HasPrefix(d, "/") || strings.ContainsAny(d, " \t\n") {
		return ""
	}
	return strings.ToLower(d)
}

// slashMatchesFor are the items a / word matches, in order.
func (a *app) slashMatchesFor(query string) []slashItem {
	if query == "" {
		return nil
	}
	var out []slashItem
	for _, it := range a.slashItems() {
		if strings.HasPrefix(strings.ToLower(it.Name), query) {
			out = append(out, it)
		}
	}
	return out
}

// slashMatches are the items the draft's / word matches, in order.
func (a *app) slashMatches() []slashItem {
	return a.slashMatchesFor(a.slashQuery())
}

// slashIndex is the item the / menu selects, kept within the matches on show.
func (a *app) slashIndex(n int) int {
	if n <= 0 {
		return 0
	}
	i := a.slashSel.Get()
	if i < 0 || i >= n {
		return 0
	}
	return i
}

// moveSlashSel moves the / menu's selection by delta, wrapping around it.
// It reports whether there was a menu to move in.
func (a *app) moveSlashSel(delta int) bool {
	items := a.slashMatches()
	if len(items) == 0 {
		return false
	}
	i := (a.slashIndex(len(items)) + delta + len(items)) % len(items)
	a.slashSel.Set(i)
	return true
}

// fillSlash puts a / item in the composer, ready for arguments or Enter,
// with the caret at its end so typing an argument goes after the command.
func (a *app) fillSlash(it slashItem) {
	text := it.Name + " "
	a.slashSel.Set(0)
	if a.field != nil {
		a.field.Focus()
		a.field.ReplaceText(0, len([]rune(a.draft.Peek())), text)
		n := len([]rune(text))
		a.field.SetTextSelection(n, n)
		return
	}
	a.draft.Set(text)
}

// completeSlash fills the composer with the item the / menu selects. A draft
// that already names the item exactly is left alone, so Enter runs it instead.
func (a *app) completeSlash() bool {
	items := a.slashMatches()
	if len(items) == 0 {
		return false
	}
	it := items[a.slashIndex(len(items))]
	if strings.EqualFold(strings.TrimSpace(a.draft.Get()), it.Name) {
		return false
	}
	a.fillSlash(it)
	return true
}

// composerKey handles the keys pressed in the composer: sending, completing
// the / or @ menu with Tab or Enter, and moving in them with Up and Down.
func (a *app) composerKey(k ui.TextKey) bool {
	if a.searchKey(k) {
		return true
	}
	// Any key other than Up and Down ends a walk through the input history.
	if k.Key != ui.KeyUp && k.Key != ui.KeyDown {
		a.inputHist.reset()
	}
	if a.isSendKey(k.Key, k.Mods) {
		if a.completeSlash() {
			return true
		}
		if a.completeAt() {
			return true
		}
		a.send()
		return true
	}
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyTab:
		if items := a.slashMatches(); len(items) > 0 {
			a.fillSlash(items[a.slashIndex(len(items))])
			return true
		}
		if items := a.atMatches(); len(items) > 0 {
			a.fillAt(items[a.atIndex(len(items))].Path)
			return true
		}
	case ui.KeyUp:
		if a.inputHist.browsing() {
			return a.recallInput(-1)
		}
		if a.moveSlashSel(-1) {
			return true
		}
		if a.moveAtSel(-1) {
			return true
		}
		return a.recallInput(-1)
	case ui.KeyDown:
		if a.inputHist.browsing() {
			return a.recallInput(1)
		}
		if a.moveSlashSel(1) {
			return true
		}
		return a.moveAtSel(1)
	}
	return false
}

// slashMenu lists the / items the draft matches; clicking one fills the
// composer with it, ready for arguments or Enter. The list is rebuilt as
// the word typed changes, clipped to a scroll view so it never draws over
// the composer, and the selected item is kept in view as Up and Down move.
func (a *app) slashMenu(query string) {
	items := a.slashMatchesFor(query)
	if len(items) == 0 {
		return
	}
	refs := make([]ui.Element, len(items))
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6)).Children(func() {
		ui.ScrollView().Style(s.MaxHeight(208)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				for i, it := range items {
					item, idx := it, i
					ui.ButtonBase().Label(item.Name).OnClick(func() {
						a.fillSlash(item)
					}).Ref(&refs[idx]).Style(s.Padding(6, 10), s.Radius(9), s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if idx == a.slashIndex(len(items)) {
								return bgFieldHover
							}
							return s.Transparent
						}),
						s.Hover(s.Background(bgFieldHover))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Text(item.Name).Style(s.FontSize(13), s.Font("monospace"), s.TextColor(fgText),
								s.NoWrap(true), s.MaxLines(1), s.Shrink(0))
							if item.Description != "" {
								ui.Text(item.Description).Style(s.FontSize(12), s.TextColor(fgMuted),
									s.NoWrap(true), s.MaxLines(1), s.Shrink(1), s.Grow(1))
							}
						})
					})
				}
			})
		})
	})
	ui.Watch(func() int { return a.slashIndex(len(items)) }, func(sel, _ int) {
		if sel >= 0 && sel < len(refs) {
			refs[sel].ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}
