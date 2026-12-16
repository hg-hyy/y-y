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

// docPanel is the editor: the text, or what Markdown makes of it, and the
// file it saves to.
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
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.docView.Get() == 0 }, a.docEditor, a.docPreview)
	})
}

// docEditor is the document in mygo's code editor: syntax highlighting, line
// numbers, find and replace, and the usual editing keys.
func (a *app) docEditor() {
	// The editor edits its buffer; mirror each version into the document
	// signals so Save and Preview see what was typed, and the dirty dot
	// follows the buffer's saved text.
	ui.Effect(func() {
		_ = a.docEd.Version()
		text := a.docEd.Buffer.String()
		dirty := a.docEd.Buffer.Modified()
		ui.Untrack(func() struct{} {
			if a.docText.Peek() != text {
				a.docText.Set(text)
			}
			if a.docDirty.Peek() != dirty {
				a.docDirty.Set(dirty)
			}
			return struct{}{}
		})
	})
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8, 8, 8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Overflow(s.Clip)).Children(func() {
			editor.View(a.docEd).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
		})
	})
}

// loadDoc puts a file's text into the editor, marking it unchanged.
func (a *app) loadDoc(path, text string) {
	a.docPath.Set(path)
	a.docText.Set(text)
	a.docDirty.Set(false)
	a.docEd.Buffer.SetLanguage(editor.LanguageFor(filepath.Base(path)))
	a.docEd.Buffer.Reset(text)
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
			a.c.Toast(tr("Saved ", "已保存 ") + filepath.Base(path))
		})
	}()
}
