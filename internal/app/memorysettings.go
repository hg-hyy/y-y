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

// settingsMemory is the long-term memory card on the model page: the switch
// and a hint, then one card per scope with its notes and a Forget button,
// and a card for the work log. The cards keep each scope apart instead of
// running the counts, paths and notes together as plain lines. The list is
// what makes memory visible: without it the only way to see what yy
// remembered was /memory in the chat.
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
	ui.Show(func() bool { return !a.fMemory.Get() }, func() {
		g, p := store.Counts(project)
		if g+p == 0 {
			return
		}
		memoryCard(func() {
			ui.Text(tr("Memory is off: saved notes exist but are not injected into chats until memory is turned on.",
				"记忆当前已关闭：已有笔记在开启前不会注入聊天。")).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			ui.Button(tr("Enable memory", "开启记忆")).OnClick(func() { a.fMemory.Set(true) })
		})
	}, nil)
	rev := ui.NewSignal(0)
	a.memoryScopeList(store, memory.Global, "", tr("Global", "全局"), rev)
	if project != "" {
		a.memoryScopeList(store, memory.Project, project, tr("This project", "本项目"), rev)
	}
	if days, bytes := store.WorklogCounts(); days > 0 {
		dayText := itoa(days) + tr(" days", " 天")
		if days == 1 {
			dayText = tr("1 day", "1 天")
		}
		memoryCard(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Work log", "工作日志")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(fgText))
				ui.Spacer()
				ui.Text(dayText+" · "+itoa(bytes/1024)+" KB").
					Style(s.FontSize(11.5), s.TextColor(fgMuted))
			})
			ui.Text(store.WorklogDir()).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
		})
	}
}

// memoryCard is one card inside the long-term memory card: a scope of
// notes or the work log, on a surface of its own so the scopes do not run
// together.
func memoryCard(body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6), s.Radius(10),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(body)
}

// memoryNoteCount names how many notes a scope holds.
func memoryNoteCount(n int) string {
	if n == 1 {
		return tr("1 note", "1 条")
	}
	return itoa(n) + tr(" notes", " 条")
}

// memoryScopeList shows one scope of the settings card: its label and count
// with the index usage, its folder, then its notes, newest first, each with
// a Forget button. rev is bumped by Forget so the list redraws from disk.
func (a *app) memoryScopeList(store *memory.Store, scope memory.Scope, project, label string, rev *ui.Signal[int]) {
	dir := memoryDirPath(store, scope, project)
	ui.Dynamic(func() {
		_ = rev.Get()
		entries, _ := store.List(scope, project)
		idx, _ := store.Index(scope, project)
		memoryCard(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(fgText))
				ui.Spacer()
				ui.Text(memoryNoteCount(len(entries))+" · "+memoryIndexUsage(idx)).
					Style(s.FontSize(11.5), s.TextColor(fgMuted))
				ui.Button(tr("Add", "新增")).OnClick(func() {
					a.beginMemoryEdit(store, scope, project, memory.Entry{}, true)
				}).Style(s.FontSize(11.5), s.NoShrink(true))
			})
			ui.Text(dir).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
			ui.Show(func() bool { return a.memoryEditing(scope, project) }, func() {
				a.memoryEditForm(store, scope, project, rev)
			}, nil)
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

// memoryNoteRow is one note of the settings list, in a card of its own: its
// type and name, its description, and the Forget button that deletes the
// note file.
func (a *app) memoryNoteRow(store *memory.Store, scope memory.Scope, project string, e memory.Entry, rev *ui.Signal[int]) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Radius(8),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text("["+e.Type+"] "+e.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(e.Description).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		})
		ui.Button(tr("Edit", "编辑")).Label(tr("Edit memory ", "编辑记忆 ")+e.Name).OnClick(func() {
			a.beginMemoryEdit(store, scope, project, e, false)
		}).Style(s.FontSize(11.5), s.NoShrink(true))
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
