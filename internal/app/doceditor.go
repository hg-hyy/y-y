package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// docTab is one file open in the editor: its path (empty for an untitled
// document), the text it was loaded or last saved with, and the text being
// edited now. The tab is shown as dirty while those differ.
type docTab struct {
	id    int
	path  string
	saved string
	text  string
}

func (t *docTab) dirty() bool { return t != nil && t.text != t.saved }
func (t *docTab) name() string {
	if t == nil || t.path == "" {
		return tr("Untitled.md", "未命名.md")
	}
	return filepath.Base(t.path)
}

// activeDoc returns the tab on show, or nil when no file is open.
func (a *app) activeDoc() *docTab {
	if a.docTabs == nil {
		return nil
	}
	id := a.docSel.Peek()
	for _, t := range a.docTabs.Peek() {
		if t.id == id {
			return t
		}
	}
	if ts := a.docTabs.Peek(); len(ts) > 0 {
		return ts[0]
	}
	return nil
}

// docPanel is the editor with its file tabs: the text, or what Markdown makes
// of it, and the file it saves to.
func (a *app) docPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Gap(4),
			s.Padding(0, 5)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Padding(0, 4)).Children(func() {
				ui.Icon(docIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
				ui.Text(func() string { return a.docName() }).
					Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
				ui.Show(func() bool { return a.docDirty.Get() }, func() {
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(fgAccent))
				}, nil)
			})
			a.iconToggleButton(func() string {
				if a.docView.Get() == 0 {
					return tr("Preview", "预览")
				}
				return tr("Edit", "编辑")
			}, func() *ui.SVG {
				if a.docView.Get() == 0 {
					return eyeIcon
				}
				return pencilIcon
			}, func() {
				if a.docView.Peek() == 0 {
					a.docView.Set(1)
				} else {
					a.docView.Set(0)
				}
			})
			a.iconButton(tr("Open a file", "打开文件"), folderIcon, a.openDoc)
			a.iconButton(tr("Save", "保存"), saveIcon, a.saveDoc)
		})
		ui.Show(func() bool { return len(a.docTabs.Get()) > 0 }, a.docTabBar, nil)
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.docView.Get() == 0 }, a.docEditor, a.docPreview)
	})
}

// docTabBar lists the open files, the one on show marked, each with a close
// button. A dirty file keeps a dot until it is saved.
func (a *app) docTabBar() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 5)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.For(a.docTabs, func(t *docTab) int { return t.id }, func(t *docTab) {
				a.docTabRow(t)
			})
		})
	})
}

func (a *app) docTabRow(t *docTab) {
	ui.Row().Style(s.Align(s.Center), s.Radius(7),
		s.Background(func() s.Color {
			if a.docSel.Get() == t.id {
				return bgFieldHover
			}
			return s.Transparent
		})).Children(func() {
		ui.ButtonBase().Label(t.name()).Tooltip(t.path).
			OnClick(func() { a.activateDoc(t.id) }).
			Style(s.Height(24), s.Padding(0, 8), s.Radius(7), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgField))).Children(func() {
			ui.Text(t.name()).Style(s.FontSize(11.5), s.MaxLines(1), s.TextColor(fgText))
			ui.Show(func() bool { return t.dirty() }, func() {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.MarginLeft(2), s.Background(fgAccent))
			}, nil)
		})
		ui.ButtonBase().Label(tr("Close ", "关闭 ")+t.name()).Tooltip(tr("Close", "关闭")).
			OnClick(func() { a.requestCloseDoc(t) }).
			Style(s.Width(20), s.Height(20), s.Radius(6), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgField))).
			Children(func() { ui.Icon(closeIcon).Style(s.FontSize(10), s.TextColor(fgMuted)) })
	})
}

// docEditor is the document in mygo's code editor: syntax highlighting, line
// numbers, find and replace, and the usual editing keys.
func (a *app) docEditor() {
	// The editor edits its buffer; mirror each version into the document
	// signals so Save and Preview see what was typed, and the dirty dot
	// follows the buffer's saved text. The write happens in the Watch apply
	// step, outside the tracked compute, so it is not a signal write inside
	// a tracking effect.
	ui.Watch(a.docEd.Version, func(_, _ uint64) {
		text := a.docEd.Buffer.String()
		dirty := a.docEd.Buffer.Modified()
		if a.docText.Peek() != text {
			a.docText.Set(text)
		}
		if a.docDirty.Peek() != dirty {
			a.docDirty.Set(dirty)
		}
		a.syncDocToActive()
	})
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8, 8, 8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Overflow(s.Clip)).Children(func() {
			editor.View(a.docEd).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
		})
	})
}

// syncDocToActive keeps the active tab's text current with the editor buffer,
// so switching tabs or closing one never loses what was typed.
func (a *app) syncDocToActive() {
	t := a.activeDoc()
	if t == nil {
		return
	}
	text := a.docEd.Buffer.String()
	if t.text == text {
		return
	}
	t.text = text
	a.refreshDocTabs()
}

// refreshDocTabs publishes the tab list so the tab bar redraws its dots.
func (a *app) refreshDocTabs() {
	ts := append([]*docTab(nil), a.docTabs.Peek()...)
	a.docTabs.Set(ts)
}

// loadDoc opens a file in a new tab, or switches to the tab already showing
// it. An untitled document being edited becomes the tab of the file when it
// is saved or another file is opened over it.
func (a *app) loadDoc(path, text string) {
	if path != "" {
		for _, t := range a.docTabs.Peek() {
			if t.path != "" && sameDocPath(t.path, path) {
				a.activateDoc(t.id)
				return
			}
		}
	}
	// Keep the current untitled text if the person typed something into it.
	a.syncDocToActive()
	var reuse *docTab
	if cur := a.activeDoc(); cur != nil && cur.path == "" && cur.text == "" {
		reuse = cur
	}
	if reuse != nil {
		reuse.path = path
		reuse.saved = text
		reuse.text = text
		a.docSel.Set(reuse.id)
		a.applyDocTab(reuse)
		a.refreshDocTabs()
		return
	}
	a.docSeq++
	t := &docTab{id: a.docSeq, path: path, saved: text, text: text}
	a.docTabs.Update(func(ts []*docTab) []*docTab { return append(ts, t) })
	a.docSel.Set(t.id)
	a.applyDocTab(t)
}

// applyDocTab puts a tab into the editor: its saved text first (so Modified
// compares against it), then its current text when that differs, which makes
// an unsaved change read as modified again after a switch.
func (a *app) applyDocTab(t *docTab) {
	a.docPath.Set(t.path)
	a.docEd.Buffer.SetLanguage(editor.LanguageFor(filepath.Base(t.path)))
	a.docEd.Buffer.Reset(t.saved)
	if t.text != t.saved {
		a.docEd.Buffer.Set(t.text)
	}
	a.docText.Set(t.text)
	a.docDirty.Set(t.dirty())
}

// activateDoc switches the editor to another tab, keeping the current one's
// text first.
func (a *app) activateDoc(id int) {
	if a.docSel.Peek() == id {
		return
	}
	a.syncDocToActive()
	for _, t := range a.docTabs.Peek() {
		if t.id == id {
			a.docSel.Set(id)
			a.applyDocTab(t)
			a.refreshDocTabs()
			return
		}
	}
}

// requestCloseDoc closes a clean tab at once; a dirty one asks first.
func (a *app) requestCloseDoc(t *docTab) {
	if t == nil {
		return
	}
	a.syncDocToActive()
	if t.dirty() {
		a.docCloseFor = t
		a.docCloseName.Set(t.name())
		a.docCloseOpen.Set(true)
		return
	}
	a.closeDocTab(t)
}

// closeDocTab removes a tab and shows a neighbour, or an empty editor.
func (a *app) closeDocTab(t *docTab) {
	ts := a.docTabs.Peek()
	idx := -1
	for i, x := range ts {
		if x == t {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	rest := make([]*docTab, 0, len(ts)-1)
	rest = append(rest, ts[:idx]...)
	rest = append(rest, ts[idx+1:]...)
	a.docTabs.Set(rest)
	if a.docSel.Peek() != t.id {
		return
	}
	if len(rest) == 0 {
		a.docSel.Set(0)
		a.docPath.Set("")
		a.docText.Set("")
		a.docDirty.Set(false)
		a.docEd.Buffer.SetLanguage(editor.LanguageFor(""))
		a.docEd.Buffer.Reset("")
		return
	}
	if idx >= len(rest) {
		idx = len(rest) - 1
	}
	next := rest[idx]
	a.docSel.Set(next.id)
	a.applyDocTab(next)
}

// docCloseDialog confirms closing a tab with unsaved changes.
func (a *app) docCloseDialog() {
	ui.Dialog(a.docCloseOpen, func(panel ui.Element) {
		panel.Style(s.Width(400), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Close without saving?", "不保存就关闭？")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string {
			return tr("Changes to ", "文件 ") + a.docCloseName.Get() + tr(" have not been saved. Closing the tab discards them.", " 的修改尚未保存，关闭标签会丢弃这些修改。")
		}).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(3))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() { a.docCloseOpen.Set(false) })
			ui.PrimaryButton(tr("Discard and close", "丢弃并关闭")).OnClick(func() {
				t := a.docCloseFor
				a.docCloseFor = nil
				a.docCloseOpen.Set(false)
				if t != nil {
					a.closeDocTab(t)
				}
			})
		})
	})
}

// docPreview is the document as Markdown makes it.
func (a *app) docPreview() {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 12, 10, 12)).Children(func() {
		ui.Show(func() bool { return strings.TrimSpace(a.docText.Get()) == "" }, func() {
			ui.Text(tr("Nothing to preview yet", "暂无可预览的内容")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		}, func() {
			markdown.View(a.docText, a.md)
		})
	})
}

// docName is the document's file name, or what one would save as.
func (a *app) docName() string {
	path := a.docPath.Peek()
	if path == "" {
		return tr("Untitled.md", "未命名.md")
	}
	return filepath.Base(path)
}

func sameDocPath(a, b string) bool {
	if a == b {
		return true
	}
	aa, aerr := filepath.Abs(a)
	bb, berr := filepath.Abs(b)
	return aerr == nil && berr == nil && aa == bb
}

// openDoc asks for a file to edit.
func (a *app) openDoc() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:  tr("Open a file", "打开文件"),
			Parent: win,
			Filters: []mygo.FileFilter{{
				Name:       tr("Text", "文本"),
				Extensions: []string{"md", "markdown", "txt", "json", "go", "py", "js", "ts", "yaml", "yml", "toml", "csv"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		data, err := os.ReadFile(path)
		if err != nil {
			msg := err.Error()
			a.post(func() { a.c.Toast(tr("Could not read the file: ", "无法读取文件：") + msg) })
			return
		}
		a.post(func() {
			a.loadDoc(path, string(data))
			a.panelTab.Set(tabDoc)
		})
	}()
}

// saveDoc writes the document where it came from, asking where when it is new.
func (a *app) saveDoc() {
	a.syncDocToActive()
	path, text := a.docPath.Peek(), a.docText.Peek()
	win := a.win
	go func() {
		if path == "" {
			saved, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Title:       tr("Save the document", "保存文档"),
				Parent:      win,
				DefaultPath: filepath.Join(homeDir(), "untitled.md"),
				Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
			})
			if err != nil || saved == "" {
				return
			}
			path = saved
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			msg := err.Error()
			a.post(func() { a.c.Toast(tr("Could not save: ", "保存失败：") + msg) })
			return
		}
		a.post(func() {
			a.docPath.Set(path)
			a.docEd.Buffer.MarkSaved()
			a.docDirty.Set(false)
			a.markDocSaved(path, text)
			a.c.Toast(tr("Saved ", "已保存 ") + filepath.Base(path))
		})
	}()
}

// markDocSaved records a save in the active tab: the path (a Save As puts it
// there) and the text that was just written become the tab's saved copy.
func (a *app) markDocSaved(path, text string) {
	t := a.activeDoc()
	if t == nil {
		a.docSeq++
		t = &docTab{id: a.docSeq, path: path, saved: text, text: text}
		a.docTabs.Update(func(ts []*docTab) []*docTab { return append(ts, t) })
		a.docSel.Set(t.id)
		a.refreshDocTabs()
		return
	}
	t.path = path
	t.saved = text
	t.text = text
	a.refreshDocTabs()
}
