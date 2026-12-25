// Editing a long-term memory note in the settings card: an inline form
// that adds a new note or edits one already listed, writing through the
// same memory.Store as /remember, so validation and the size caps match.
package app

import (
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

// memoryEditState is the open edit form's state; its zero value works and
// its signals are made on first use.
type memoryEditState struct {
	once    sync.Once
	open    *ui.Signal[bool]
	isNew   *ui.Signal[bool]
	scope   *ui.Signal[string]
	project *ui.Signal[string]
	name    *ui.Signal[string]
	typ     *ui.Signal[string]
	desc    *ui.Signal[string]
	content *ui.Signal[string]
}

// memoryEditUI returns the form's signals, making them on first use.
func (a *app) memoryEditUI() *memoryEditState {
	st := &a.memEdit
	st.once.Do(func() {
		st.open = ui.NewSignal(false)
		st.isNew = ui.NewSignal(false)
		st.scope = ui.NewSignal("")
		st.project = ui.NewSignal("")
		st.name = ui.NewSignal("")
		st.typ = ui.NewSignal("user")
		st.desc = ui.NewSignal("")
		st.content = ui.NewSignal("")
	})
	return st
}

// memoryEditing reports whether the form is open for this scope card.
func (a *app) memoryEditing(scope memory.Scope, project string) bool {
	st := a.memoryEditUI()
	return st.open.Get() && st.scope.Get() == string(scope) && st.project.Get() == project
}

// beginMemoryEdit opens the form for a new note or for an existing one,
// reading the note from the store so the form shows what is saved.
func (a *app) beginMemoryEdit(store *memory.Store, scope memory.Scope, project string, e memory.Entry, creating bool) {
	st := a.memoryEditUI()
	if !creating {
		if cur, err := store.Read(scope, project, e.Name); err == nil {
			e = cur
		}
	}
	if e.Type == "" {
		e.Type = "user"
	}
	st.open.Set(true)
	st.isNew.Set(creating)
	st.scope.Set(string(scope))
	st.project.Set(project)
	st.name.Set(e.Name)
	st.typ.Set(e.Type)
	st.desc.Set(e.Description)
	st.content.Set(e.Content)
}

// cancelMemoryEdit closes the form without writing anything.
func (a *app) cancelMemoryEdit() {
	a.memoryEditUI().open.Set(false)
}

// saveMemoryEdit writes the form's note through the store; an error keeps
// the form open with the reason in a toast.
func (a *app) saveMemoryEdit(store *memory.Store, scope memory.Scope, project string, rev *ui.Signal[int]) {
	st := a.memoryEditUI()
	name := strings.TrimSpace(st.name.Peek())
	if _, err := store.Write(scope, project, memory.Entry{
		Name:        name,
		Type:        st.typ.Peek(),
		Description: strings.TrimSpace(st.desc.Peek()),
		Content:     strings.TrimSpace(st.content.Peek()),
		Source:      memory.SourceUser,
	}); err != nil {
		a.toastMemory(tr("Could not save the note: ", "无法保存该记忆：") + err.Error())
		return
	}
	st.open.Set(false)
	rev.Set(rev.Peek() + 1)
	a.toastMemory(tr("Saved memory: ", "已保存记忆：") + name)
}

// memoryEditForm is the inline form inside a scope card: the name (only
// editable for a new note), the type, the description and the content.
func (a *app) memoryEditForm(store *memory.Store, scope memory.Scope, project string, rev *ui.Signal[int]) {
	st := a.memoryEditUI()
	fieldStyle := s.Of(s.Width(s.Fill), s.Padding(5, 9), s.Radius(8), s.Background(bgCard),
		s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12.5), s.TextColor(fgText))
	labelStyle := s.Of(s.FontSize(11.5), s.TextColor(fgMuted))
	memoryCard(func() {
		ui.Text(func() string {
			if st.isNew.Get() {
				return tr("New note", "新增记忆")
			}
			return tr("Edit note", "编辑记忆")
		}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Show(func() bool { return st.isNew.Get() }, func() {
			ui.Text(tr("Name", "名称")).Style(labelStyle)
			ui.TextInput(st.name).Placeholder(tr("short-name", "简短名称")).
				Label(tr("Memory name", "记忆名称")).Style(fieldStyle)
		}, func() {
			ui.Text(func() string { return "[" + st.typ.Get() + "] " + st.name.Get() }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1))
		})
		ui.Text(tr("Type", "类型")).Style(labelStyle)
		ui.SelectNamed(st.typ, memory.Types, func(v string) string { return v }).
			Label(tr("Memory type", "记忆类型")).
			Style(s.Height(32), s.Padding(4, 9), s.Radius(8), s.Background(bgCard), s.BorderWidth(1),
				s.BorderColor(fgBorder), s.FontSize(12.5), s.Justify(s.Center), s.Gap(6))
		ui.Text(tr("Description", "描述")).Style(labelStyle)
		ui.TextInput(st.desc).
			Placeholder(tr("One short line saying what the note holds", "一句话说明这条记忆记了什么")).
			Label(tr("Memory description", "记忆描述")).Style(fieldStyle)
		ui.Text(tr("Content", "内容")).Style(labelStyle)
		ui.TextArea(st.content).Lines(3, 8).
			Placeholder(tr("What to remember", "要记住的内容")).
			Label(tr("Memory content", "记忆内容")).Style(fieldStyle)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(tr("Cancel note", "取消编辑")).OnClick(a.cancelMemoryEdit).
				Style(s.FontSize(11.5))
			ui.PrimaryButton(tr("Save note", "保存记忆")).OnClick(func() {
				a.saveMemoryEdit(store, scope, project, rev)
			}).Style(s.FontSize(11.5))
		})
	})
}
