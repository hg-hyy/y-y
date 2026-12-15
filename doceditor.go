package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// docPanel is the Markdown editor: the text, or what it makes, and the file it
// saves to.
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
			a.iconButton("Open a file", folderIcon, a.openDoc)
			a.iconButton("Save", saveIcon, a.saveDoc)
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Row().Style(s.Width(s.Fill), s.Padding(7, 8, 5, 8)).Children(func() {
			ui.Segmented(a.docView, "Edit", "Preview")
		})
		ui.Show(func() bool { return a.docView.Get() == 0 }, a.docEditor, a.docPreview)
	})
}

// docEditor is the text of the document, set in a monospace face.
func (a *app) docEditor() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8, 8, 8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(2),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder)).
			Children(func() {
				field := ui.TextArea(a.docText).Lines(1, 4000).Placeholder("Write Markdown here")
				field.OnChange(func() { a.docDirty.Set(true) })
				field.Style(s.Grow(1), s.Width(s.Fill), s.Font("monospace"), s.FontSize(12.5),
					s.TextColor(fgText), s.Background(s.Transparent), s.BorderWidth(0),
					s.Padding(8, 6), s.CaretColor(fgAccent))
			})
	})
}

// docPreview is the document as Markdown makes it.
func (a *app) docPreview() {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 12, 10, 12)).Children(func() {
		ui.Show(func() bool { return strings.TrimSpace(a.docText.Get()) == "" }, func() {
			ui.Text("Nothing to preview yet").Style(s.FontSize(11.5), s.TextColor(fgFaint))
		}, func() {
			markdown.View(a.docText, a.md)
		})
	})
}

// docName is the document's file name, or what one would save as.
func (a *app) docName() string {
	path := a.docPath.Peek()
	if path == "" {
		return "Untitled.md"
	}
	return filepath.Base(path)
}

// openDoc asks for a file to edit.
func (a *app) openDoc() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:  "Open a file",
			Parent: win,
			Filters: []mygo.FileFilter{{
				Name:       "Text",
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
			a.post(func() { a.c.Toast("Could not read the file: " + msg) })
			return
		}
		a.post(func() {
			a.docPath.Set(path)
			a.docText.Set(string(data))
			a.docDirty.Set(false)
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
				Title:       "Save the document",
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
			a.post(func() { a.c.Toast("Could not save: " + msg) })
			return
		}
		a.post(func() {
			a.docPath.Set(path)
			a.docDirty.Set(false)
			a.c.Toast("Saved " + filepath.Base(path))
		})
	}()
}
