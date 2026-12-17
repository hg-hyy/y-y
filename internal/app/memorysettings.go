package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// settingsMemory is the long-term memory switch on the model page, with
// where the notes live and how many each scope holds.
func (a *app) settingsMemory() {
	ui.Text(tr("Long-term memory", "长期记忆")).Style(s.FontSize(12), s.TextColor(fgMuted))
	ui.Checkbox(a.fMemory, tr("Keep long-term memory between chats", "在聊天之间保留长期记忆"))
	root, err := memoryRoot()
	if err != nil {
		ui.Text(tr("Memory folder unavailable: ", "记忆文件夹不可用：")+err.Error()).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		return
	}
	store := memory.New(root)
	project := ""
	if f := a.folderFor(a.cur); f.project != "" {
		project = f.project
	}
	global, proj := store.Counts(project)
	ui.Text(fmt.Sprintf(tr("Global: %d notes in %s", "全局：%d 条，位于 %s"), global, store.GlobalDir())).
		Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(2))
	if project != "" {
		ui.Text(fmt.Sprintf(tr("This project: %d notes in %s", "本项目：%d 条，位于 %s"), proj, store.ProjectDir(project))).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(2))
	}
	ui.Text(tr("The model reads and writes notes with the memory_* tools; /memory lists, forgets or tidies them. Writes to the global scope always ask first.",
		"模型通过 memory_* 工具读写记忆；/memory 可列出、删除或整理记忆。写入全局作用域前总会询问。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
}
