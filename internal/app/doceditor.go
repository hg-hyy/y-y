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

	"yy/internal/xlsx"
)

// docTab is one file open in the editor: its path (empty for an untitled
// document), the text it was loaded or last saved with, and the text being
// edited now. The tab is shown as dirty while those differ.
type docTab struct {
	id    int
	path  string
	saved string
	text  string
	// img is the bitmap of an image tab, nil for a text document, with the
	// image's own size in pixels. title names a pasted image that has no
	// file on disk.
	img        *ui.Bitmap
	imgW, imgH int
	title      string
}

// normalizeNewlines turns every line break into a plain \n, the form the
// editor buffer keeps: its String() reads a CRLF file back with \n only.
// Tabs hold their text in this form too, so an untouched CRLF file reads
// clean and discarding its edits really drops them.
func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func (t *docTab) dirty() bool {
	return t != nil && normalizeNewlines(t.text) != normalizeNewlines(t.saved)
}
func (t *docTab) name() string {
	if t == nil {
		return tr("Untitled.md", "未命名.md")
	}
	if t.title != "" {
		return t.title
	}
	if t.path == "" {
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

// docPanel is the editor with its file tabs: one bar with the tabs and the
// file's actions, then the text, or what Markdown makes of it, and the file
// it saves to.
func (a *app) docPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		a.docTopRow()
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.docImg.Get() != nil }, a.docImageView, func() {
			ui.Show(func() bool { return a.docView.Get() == 0 }, a.docEditor, a.docPreview)
		})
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
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, 8, 8, 8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Overflow(s.Clip)).Children(func() {
			// The minimap switch trades the editor's scroll bar for a
			// minimap beside the text: only one of the two shows at a
			// time, and the editor keeps its wheel and keys either way.
			ui.DynamicOn(func() bool { return a.minimapOn() }, func(on bool) {
				a.docEd.NoScrollbars = on
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
					editor.View(a.docEd).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0))
					if on {
						editor.Minimap(a.docEd).Style(s.Width(editorMinimapWidth), s.Height(s.Fill))
					}
				})
			})
		})
	})
}

// syncDocToActive keeps the active tab's text current with the editor buffer,
// so switching tabs or closing one never loses what was typed.
func (a *app) syncDocToActive() {
	t := a.activeDoc()
	if t == nil || t.img != nil {
		return
	}
	text := a.docEd.Buffer.String()
	if normalizeNewlines(t.text) == text {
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
	text = normalizeNewlines(text)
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
	if cur := a.activeDoc(); cur != nil && cur.path == "" && cur.text == "" && cur.img == nil && cur.title == "" {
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
	if t.img != nil {
		a.docImg.Set(t.img)
		a.docZoom.Set(0)
		a.docText.Set("")
		a.docDirty.Set(false)
		return
	}
	// The text goes into the editor before the panel shows it: mounting the
	// editor runs its Watch once with whatever the buffer holds, so the
	// buffer must already be this tab's text or that run would read an
	// empty buffer and clear the tab.
	saved := normalizeNewlines(t.saved)
	cur := normalizeNewlines(t.text)
	a.docEd.Buffer.SetLanguage(editor.LanguageFor(filepath.Base(t.path)))
	a.docEd.Buffer.Reset(saved)
	if cur != saved {
		a.docEd.Buffer.Set(cur)
	}
	a.docText.Set(cur)
	a.docDirty.Set(t.dirty())
	a.docImg.Set(nil)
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
		a.docCloseThen = nil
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
		a.docImg.Set(nil)
		a.docZoom.Set(0)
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
	if t := a.activeDoc(); t != nil && t.title != "" {
		return t.title
	}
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

// openDoc asks for one or more files to edit, each opened in its own tab.
func (a *app) openDoc() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    tr("Open a file", "打开文件"),
			Parent:   win,
			Multiple: true,
			Filters: []mygo.FileFilter{{
				Name:       tr("Text", "文本"),
				Extensions: []string{"md", "markdown", "txt", "json", "go", "py", "js", "ts", "yaml", "yml", "toml", "csv", "tsv"},
			}, {
				Name:       tr("Images", "图片"),
				Extensions: []string{"png", "jpg", "jpeg", "gif"},
			}, {
				Name:       tr("Excel workbook", "Excel 工作簿"),
				Extensions: []string{"xlsx"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.openDocPaths(paths) })
	}()
}

// docOpenResult is one file chosen in the open dialog after its bytes were
// read (and a workbook parsed) off the window's thread.
type docOpenResult struct {
	path   string
	data   []byte
	err    error
	isXlsx bool
	xlsx   xlsxParseResult
}

// openDocPaths reads the chosen files off the window's thread and opens each
// in its own tab when the reads land; a file that cannot be read is reported
// and the others still open. A newer batch drops an older one still reading.
func (a *app) openDocPaths(paths []string) {
	a.openDocsSeq++
	seq := a.openDocsSeq
	a.openDocsPending++
	tables := a.tables
	go func() {
		results := make([]docOpenResult, 0, len(paths))
		for _, path := range paths {
			r := docOpenResult{path: path}
			if xlsx.IsSheetFile(path) && tables != nil {
				r.isXlsx = true
				r.xlsx = parseXlsxPath(path)
			} else {
				r.data, r.err = readFile(path)
			}
			results = append(results, r)
		}
		a.post(func() { a.landOpenDocPaths(seq, results) })
	}()
}

// landOpenDocPaths opens the files whose reads landed: each in its own tab
// on the window's thread, reported when unreadable, and the panel ends on
// the last file's tab.
func (a *app) landOpenDocPaths(seq int, results []docOpenResult) {
	a.openDocsPending--
	if seq != a.openDocsSeq {
		return
	}
	opened := 0
	lastTab := tabDoc
	for _, r := range results {
		if r.isXlsx {
			if a.tables != nil && a.tables.landXlsx(r.xlsx) {
				lastTab = tabTable
				opened++
			}
			continue
		}
		if r.err != nil {
			if a.c != nil {
				a.c.Toast(tr("Could not read the file: ", "无法读取文件：") + r.err.Error())
			}
			continue
		}
		if isTableFilePath(r.path) && a.tables != nil && a.tables.openTableBytes(r.path, r.data, nil) {
			lastTab = tabTable
		} else {
			a.showFile(r.path, r.data)
			lastTab = tabDoc
		}
		opened++
	}
	if opened > 0 {
		if lastTab == tabTable {
			a.panel.Set(true)
		}
		a.panelTab.Set(lastTab)
	}
}

// saveDoc writes the document where it came from, asking where when it is new.
func (a *app) saveDoc() {
	a.syncDocToActive()
	t := a.activeDoc()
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
			a.applyDocSave(t, path, text)
			a.c.Toast(tr("Saved ", "已保存 ") + filepath.Base(path))
		})
	}()
}

// applyDocSave records a finished write of text to path for tab t. Edits
// made while the write was in flight stay unsaved: the tab's saved copy is
// what reached the disk, not what the editor holds now, and the buffer is
// only marked saved when it still holds exactly that text.
func (a *app) applyDocSave(t *docTab, path, text string) {
	if t == nil {
		a.docPath.Set(path)
		a.docDirty.Set(false)
		a.markDocSaved(nil, path, text)
		return
	}
	if a.activeDoc() == t {
		a.docPath.Set(path)
		if a.docEd.Buffer.String() == text {
			a.docEd.Buffer.MarkSaved()
			a.docDirty.Set(false)
		} else {
			a.docDirty.Set(true)
		}
	}
	a.markDocSaved(t, path, text)
}

// markDocSaved records a save in tab t: the path (a Save As puts it there)
// and the text that was just written become the tab's saved copy. The tab's
// current text is left as the editor holds it, so edits made during the
// write stay dirty.
func (a *app) markDocSaved(t *docTab, path, text string) {
	if t == nil {
		a.docSeq++
		t = &docTab{id: a.docSeq, path: path, saved: text, text: text}
		a.docTabs.Update(func(ts []*docTab) []*docTab { return append(ts, t) })
		a.docSel.Set(t.id)
		a.refreshDocTabs()
		return
	}
	text = normalizeNewlines(text)
	t.path = path
	t.saved = text
	if a.activeDoc() == t {
		if cur := a.docEd.Buffer.String(); normalizeNewlines(t.text) != cur {
			t.text = cur
		}
	}
	a.refreshDocTabs()
}
