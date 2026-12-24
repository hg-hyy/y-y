// The library page: the items a chat's workspace keeps in .yy/library,
// listed with their type, where they came from and when they were fetched,
// searchable, filterable by type, and openable in the panel; new sources
// are added from a file or a web address.
package app

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"yy/internal/library"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// libraryUI is the library page's state. It is zero-value ready.
type libraryUI struct {
	open    *ui.Signal[bool]
	group   *ui.Signal[int]
	kind    *ui.Signal[string]
	query   *ui.Signal[string]
	items   *ui.Signal[[]library.Item]
	note    *ui.Signal[string]
	addOpen *ui.Signal[bool]
	addURL  *ui.Signal[string]
	rev     *ui.Signal[int]
}

func (u *libraryUI) openSignal() *ui.Signal[bool] {
	if u.open == nil {
		u.open = ui.NewSignal(false)
	}
	return u.open
}

func (u *libraryUI) groupSignal() *ui.Signal[int] {
	if u.group == nil {
		u.group = ui.NewSignal(0)
	}
	return u.group
}

func (u *libraryUI) kindSignal() *ui.Signal[string] {
	if u.kind == nil {
		u.kind = ui.NewSignal("all")
	}
	return u.kind
}

func (u *libraryUI) querySignal() *ui.Signal[string] {
	if u.query == nil {
		u.query = ui.NewSignal("")
	}
	return u.query
}

func (u *libraryUI) itemsSignal() *ui.Signal[[]library.Item] {
	if u.items == nil {
		u.items = ui.NewSignalFunc[[]library.Item](nil, nil)
	}
	return u.items
}

func (u *libraryUI) noteSignal() *ui.Signal[string] {
	if u.note == nil {
		u.note = ui.NewSignal("")
	}
	return u.note
}

func (u *libraryUI) addOpenSignal() *ui.Signal[bool] {
	if u.addOpen == nil {
		u.addOpen = ui.NewSignal(false)
	}
	return u.addOpen
}

func (u *libraryUI) addURLSignal() *ui.Signal[string] {
	if u.addURL == nil {
		u.addURL = ui.NewSignal("")
	}
	return u.addURL
}

func (u *libraryUI) revSignal() *ui.Signal[int] {
	if u.rev == nil {
		u.rev = ui.NewSignal(0)
	}
	return u.rev
}

// libraryRoot is the folder whose .yy/library the page shows: the chat's
// folder, or the default workspace.
func (a *app) libraryRoot() string {
	root := defaultWorkspace()
	if a.cur != nil {
		if d := a.chatDir(a.cur); d != "" {
			root = d
		}
	}
	return root
}

// openLibraryPage shows the library page and reads the library again.
func (a *app) openLibraryPage() {
	a.libUI.addOpenSignal().Set(false)
	a.libUI.querySignal().Set("")
	a.reloadLibrary()
	a.libUI.openSignal().Set(true)
}

// reloadLibrary reads the chat's library items from disk. A folder with no
// library yet lists nothing and is not made to exist just by opening the
// page.
func (a *app) reloadLibrary() {
	u := &a.libUI
	root := a.libraryRoot()
	u.noteSignal().Set("")
	var items []library.Item
	if root != "" {
		store := library.Open(root)
		if _, err := os.Stat(store.Root()); err == nil {
			loaded, err := store.Load()
			if err != nil {
				u.noteSignal().Set(err.Error())
			} else {
				items = loaded
			}
		}
	}
	u.itemsSignal().Set(items)
	u.revSignal().Update(func(n int) int { return n + 1 })
}

// libraryDialog is the library page: the groups on the left, and on the
// right the title, the type filter, the search box, New, and the table.
func (a *app) libraryDialog() {
	u := &a.libUI
	ui.Dialog(u.openSignal(), func(panel ui.Element) {
		panel.Style(s.Width(900), s.MaxWidth(900), s.Height(600), s.Padding(0), s.Gap(0), s.Background(bgCard),
			s.Radius(18), s.BorderWidth(1), s.BorderColor(fgLine), s.Overflow(s.Clip))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(170), s.Height(s.Fill), s.Padding(12, 10), s.Gap(4),
				s.Background(bgSidebar), s.BorderWidth(0, 1, 0, 0), s.BorderColor(fgLine)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Padding(2, 6)).Children(func() {
					ui.Text(tr("Library", "资料库")).Style(s.FontSize(12), s.FontWeight(s.Semibold),
						s.LetterSpacing(0.6), s.TextColor(fgFaint), s.Grow(1))
					ui.ButtonBase().Label(tr("Refresh", "刷新")).Tooltip(tr("Refresh", "刷新")).
						OnClick(a.reloadLibrary).
						Style(s.Width(24), s.Height(24), s.Radius(6), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(bgField))).
						Children(func() { ui.Icon(kit.RefreshIcon).Style(s.FontSize(12), s.TextColor(fgMuted)) })
				})
				a.libraryGroup(tr("Recent", "最近"), 0)
				a.libraryGroup(tr("My items", "我的资料"), 1)
			})
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				a.libraryHeader()
				ui.Show(func() bool { return u.addOpenSignal().Get() }, a.libraryAddPanel, nil)
				ui.Show(func() bool { return u.noteSignal().Get() != "" }, func() {
					ui.Text(func() string { return u.noteSignal().Get() }).
						Style(s.FontSize(11.5), s.TextColor(fgDanger), s.Padding(4, 14), s.MaxLines(3))
				}, nil)
				a.libraryTable()
			})
		})
	})
}

// libraryGroup is one group of the page's left navigation.
func (a *app) libraryGroup(label string, group int) {
	active := func() bool { return a.libUI.groupSignal().Get() == group }
	ui.ButtonBase().Label(label).OnClick(func() { a.libUI.groupSignal().Set(group) }).
		Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 9), s.Radius(8), s.Align(s.Center), s.Justify(s.Start), s.Gap(7),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover)),
			s.Background(func() s.Color {
				if active() {
					return bgFieldHover
				}
				return s.Transparent
			})).
		Children(func() {
			ui.Icon(kit.FolderIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if active() {
					return fgAccent
				}
				return fgMuted
			}))
			ui.Text(label).Style(s.FontSize(12.5), s.TextColor(func() s.Color {
				if active() {
					return fgText
				}
				return fgMuted
			}))
		})
}

// libraryKindSelectW keeps the type filter narrow enough that the header
// row leaves room for the title, the search box and New.
const libraryKindSelectW = 132

// libraryHeader is the page's top row: the group's title, the type filter,
// the search box and New.
func (a *app) libraryHeader() {
	u := &a.libUI
	ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Align(s.Center), s.Gap(10), s.Padding(0, 16),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).Children(func() {
		ui.Text(func() string {
			if u.groupSignal().Get() == 1 {
				return tr("My items", "我的资料")
			}
			return tr("Recent", "最近")
		}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(fgText))
		a.settingsSelectWidth(u.kindSignal(), []choiceOption{
			{key: "all", label: tr("All types", "全部类型")},
			{key: "url", label: tr("Web page", "网页")},
			{key: "file", label: tr("File", "文件")},
		}, tr("Type", "类型"), libraryKindSelectW)
		ui.Spacer()
		ui.TextInput(u.querySignal()).Placeholder(tr("Search the library", "搜索资料库")).
			Label(tr("Search the library", "搜索资料库")).
			Style(s.Width(170), s.Height(30), s.Padding(4, 8), s.Radius(8), s.Background(bgCard),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12), s.TextColor(fgText))
		ui.PrimaryButton(tr("New", "新建")).OnClick(func() { u.addOpenSignal().Update(func(v bool) bool { return !v }) })
	})
}

// libraryAddPanel adds a source to the library: a web address to fetch, or
// a file picked from disk.
func (a *app) libraryAddPanel() {
	u := &a.libUI
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(10, 16),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine), s.Background(bgSidebar)).Children(func() {
		ui.TextInput(u.addURLSignal()).Placeholder("https://…").
			Label(tr("Web address", "网页地址")).
			Style(s.Grow(1), s.Height(30), s.Padding(4, 8), s.Radius(8), s.Background(bgCard),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12), s.TextColor(fgText))
		ui.Button(tr("Add link", "添加链接")).OnClick(a.libraryAddLink)
		ui.Button(tr("Add file…", "添加文件…")).OnClick(a.libraryAddFile)
	})
}

// libraryAddLink fetches a web address into the library in the background.
func (a *app) libraryAddLink() {
	raw := strings.TrimSpace(a.libUI.addURLSignal().Peek())
	if raw == "" {
		return
	}
	root := a.libraryRoot()
	if root == "" {
		return
	}
	a.libUI.addURLSignal().Set("")
	go func() {
		store := library.Open(root)
		res, err := store.AddURL(context.Background(), raw, library.AddOptions{AllowHost: allowLibraryHost})
		a.post(func() {
			if err != nil {
				a.libUI.noteSignal().Set(tr("Could not add the link: ", "无法添加链接：") + err.Error())
				return
			}
			a.libUI.noteSignal().Set("")
			a.libUI.addOpenSignal().Set(false)
			a.reloadLibrary()
			if a.c != nil {
				a.c.Toast(tr("Added ", "已添加 ") + itoa(len(res.Added)) + tr(" page(s)", " 个页面"))
			}
		})
	}()
}

// libraryAddFile asks for a file and stores it in the library.
func (a *app) libraryAddFile() {
	root := a.libraryRoot()
	if root == "" {
		return
	}
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:  tr("Add a file to the library", "添加文件到资料库"),
			Parent: win,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		store := library.Open(root)
		var added, errMsg string
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				errMsg = err.Error()
				continue
			}
			name := filepath.ToSlash(path)
			if rel, err := filepath.Rel(root, path); err == nil && rel != ".." &&
				!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				name = filepath.ToSlash(rel)
			}
			it, isNew, err := store.AddFile(name, data, library.AddOptions{})
			if err != nil {
				errMsg = err.Error()
				continue
			}
			if isNew {
				added = it.Title
			} else {
				added = it.Title + tr(" (already in the library)", "（已在资料库中）")
			}
		}
		a.post(func() {
			if errMsg != "" {
				a.libUI.noteSignal().Set(tr("Could not add the file: ", "无法添加文件：") + errMsg)
			} else {
				a.libUI.noteSignal().Set("")
			}
			a.libUI.addOpenSignal().Set(false)
			a.reloadLibrary()
			if a.c != nil && added != "" {
				a.c.Toast(tr("Added ", "已添加 ") + added)
			}
		})
	}()
}

// libraryMatches reports whether an item matches a lower-case search query.
func libraryMatches(it library.Item, q string) bool {
	if strings.Contains(strings.ToLower(it.Title), q) ||
		strings.Contains(strings.ToLower(it.Origin), q) ||
		strings.Contains(strings.ToLower(it.Summary), q) {
		return true
	}
	for _, t := range it.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// libraryShown is the items the page lists: filtered by type and search,
// newest first under Recent and by title under My items.
func (a *app) libraryShown() []library.Item {
	u := &a.libUI
	_ = u.revSignal().Get()
	items := u.itemsSignal().Get()
	kind := u.kindSignal().Get()
	q := strings.ToLower(strings.TrimSpace(u.querySignal().Get()))
	out := make([]library.Item, 0, len(items))
	for _, it := range items {
		if kind != "all" && kind != "" && it.Source != kind {
			continue
		}
		if q != "" && !libraryMatches(it, q) {
			continue
		}
		out = append(out, it)
	}
	if u.groupSignal().Get() == 1 {
		sort.SliceStable(out, func(i, j int) bool {
			return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
		})
	} else {
		sort.SliceStable(out, func(i, j int) bool { return out[i].FetchedAt > out[j].FetchedAt })
	}
	return out
}

// libraryTable is the list of the library's items: a header row, then one
// row per item; a press opens the item in the panel.
func (a *app) libraryTable() {
	ui.Dynamic(func() {
		list := a.libraryShown()
		if len(list) == 0 {
			msg := tr("The library is empty. Press New to add a file or a web page.",
				"资料库还是空的。点击「新建」添加文件或网页。")
			if len(a.libUI.itemsSignal().Get()) > 0 {
				msg = tr("No item matches.", "没有匹配的资料。")
			}
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Icon(kit.FileIcon).Style(s.FontSize(22), s.TextColor(fgFaint))
				ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(fgMuted))
			})
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 16),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).Children(func() {
				ui.Text(tr("Name", "名称")).Style(s.FontSize(11), s.TextColor(fgFaint), s.Grow(1), s.MinWidth(0))
				ui.Text(tr("Type", "类型")).Style(s.FontSize(11), s.TextColor(fgFaint), s.Width(56), s.NoShrink(true))
				ui.Text(tr("Location", "位置")).Style(s.FontSize(11), s.TextColor(fgFaint), s.Width(170), s.NoShrink(true))
				ui.Text(tr("Added", "访问时间")).Style(s.FontSize(11), s.TextColor(fgFaint), s.Width(130), s.NoShrink(true))
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(6, 10)).Children(func() {
					for _, it := range list {
						a.libraryRow(it)
					}
				})
			})
		})
	})
}

// libraryRow is one item of the table; a press opens its Markdown item in
// the panel.
func (a *app) libraryRow(it library.Item) {
	title := it.Title
	if strings.TrimSpace(title) == "" {
		title = it.Short()
	}
	ui.ButtonBase().Label(tr("Open ", "打开 ")+title).OnClick(func() { a.openLibraryItem(it) }).
		Style(s.Width(s.Fill), s.Padding(8, 6), s.Radius(8), s.Gap(10), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(fgAccent))
				ui.Text(title).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			})
			kind := tr("File", "文件")
			if it.Source == "url" {
				kind = tr("Web page", "网页")
			}
			ui.Text(kind).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.Width(56), s.NoShrink(true), s.MaxLines(1))
			loc := it.Origin
			if loc == "" {
				loc = it.Path
			}
			ui.Text(loc).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.Width(170), s.NoShrink(true), s.MaxLines(1))
			ui.Text(a.libraryTimeText(it.FetchedAt)).Style(s.FontSize(11.5), s.TextColor(fgFaint),
				s.Width(130), s.NoShrink(true), s.MaxLines(1))
		})
}

// libraryTimeText formats an item's fetch time as the table shows it.
func (a *app) libraryTimeText(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	t = t.In(time.Local)
	if a.lang.Peek() == languageChinese {
		return t.Format("2006年01月02日 15:04")
	}
	return t.Format("2006-01-02 15:04")
}

// openLibraryItem closes the page and shows the item's Markdown in the
// panel, beside the chat.
func (a *app) openLibraryItem(it library.Item) {
	root := a.libraryRoot()
	if root == "" || it.Path == "" {
		return
	}
	abs := filepath.Join(library.Open(root).Root(), filepath.FromSlash(it.Path))
	if _, err := os.Stat(abs); err != nil {
		a.libUI.noteSignal().Set(tr("Could not open the item: ", "无法打开该资料：") + err.Error())
		return
	}
	a.libUI.openSignal().Set(false)
	a.showInPanel(abs)
}
