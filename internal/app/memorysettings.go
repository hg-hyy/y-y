package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// memoryListPreview is how many notes a scope lists in the settings card
// before pointing at /memory list for the rest.
const memoryListPreview = 20

// settingsMemory is the long-term memory card on the model page: the switch,
// where the notes live, the notes of each scope with a Forget button, and
// the work-log counts. The list is what makes memory visible: without it the
// only way to see what yy remembered was /memory in the chat.
func (a *app) settingsMemory() {
	ui.Checkbox(a.fMemory, tr("Keep long-term memory between chats", "在聊天之间保留长期记忆"))
	ui.Text(tr("Use /remember <text> in a chat, or Remember this reply in a reply's menu, to save a note yourself.",
		"在聊天里输入 /remember <内容>，或用回复菜单里的「记住这条」，可手动记入一条记忆。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(2))
	root, err := memoryRoot()
	if err != nil {
		ui.Text(tr("Memory folder unavailable: ", "记忆文件夹不可用：")+err.Error()).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		return
	}
	store := memory.New(root)
	project := a.folderFor(a.cur).project
	rev := ui.NewSignal(0)
	a.memoryScopeList(store, memory.Global, "", tr("Global", "全局"), rev)
	if project != "" {
		a.memoryScopeList(store, memory.Project, project, tr("This project", "本项目"), rev)
	}
	if days, bytes := store.WorklogCounts(); days > 0 {
		ui.Text(fmt.Sprintf(tr("Work log: %d days, %d KB in %s", "工作日志：%d 天，%d KB，位于 %s"), days, bytes/1024, store.WorklogDir())).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(2))
	}
}

// memoryScopeList shows one scope of the settings card: its count and folder,
// then its notes, newest first, each with a Forget button. rev is bumped by
// Forget so the list redraws from disk.
func (a *app) memoryScopeList(store *memory.Store, scope memory.Scope, project, label string, rev *ui.Signal[int]) {
	dir := memoryDirPath(store, scope, project)
	ui.Dynamic(func() {
		_ = rev.Get()
		entries, _ := store.List(scope, project)
		idx, _ := store.Index(scope, project)
		ui.Text(fmt.Sprintf(tr("%s: %d notes, %s, in %s", "%s：%d 条，%s，位于 %s"), label, len(entries), memoryIndexUsage(idx), dir)).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(2))
		if len(entries) == 0 {
			ui.Text(tr("No notes yet.", "还没有记忆。")).
				Style(s.FontSize(11.5), s.TextColor(fgFaint))
			return
		}
		shown := entries
		if len(shown) > memoryListPreview {
			shown = shown[:memoryListPreview]
		}
		for _, e := range shown {
			a.memoryNoteRow(store, scope, project, e, rev)
		}
		if len(entries) > len(shown) {
			ui.Text(fmt.Sprintf(tr("... and %d more; see /memory list", "……还有 %d 条，可用 /memory list 查看"), len(entries)-len(shown))).
				Style(s.FontSize(11.5), s.TextColor(fgFaint))
		}
	})
}

// memoryIndexUsage says how much of the scope's index budget the notes use
// and, when the index is full, how many notes the prompt actually sees: the
// one number that explains why a note is missing from <memory>.
func memoryIndexUsage(idx memory.Index) string {
	used := 0
	for _, line := range idx.Lines {
		used += len(line) + 1
	}
	out := fmt.Sprintf(tr("index %s of %s", "索引 %s / %s"), memorySize(used), memorySize(memory.MaxIndexBytes))
	if idx.Shown < idx.Total {
		out += fmt.Sprintf(tr(" (full: %d of %d notes shown)", "（已满：仅注入 %d/%d 条）"), idx.Shown, idx.Total)
	}
	return out
}

// memorySize prints a byte count as bytes or kilobytes.
func memorySize(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n%1024 == 0 {
		return fmt.Sprintf("%d KB", n/1024)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}

// memoryNoteRow is one note of the settings list: its type and name, its
// description, and the Forget button that deletes the note file.
func (a *app) memoryNoteRow(store *memory.Store, scope memory.Scope, project string, e memory.Entry, rev *ui.Signal[int]) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text("["+e.Type+"] "+e.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(e.Description).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		})
		ui.Button(tr("Forget", "忘记")).OnClick(func() {
			if err := store.Delete(scope, project, e.Name); err != nil {
				a.toastMemory(tr("Could not forget the note: ", "无法删除该记忆：") + err.Error())
				return
			}
			rev.Set(rev.Peek() + 1)
			a.toastMemory(tr("Forgot memory: ", "已忘记记忆：") + e.Name)
		}).Style(s.FontSize(11.5), s.NoShrink(true))
	})
}
