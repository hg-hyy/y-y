package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"yy/internal/ui/kit"
	"yy/internal/xlsx"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fsEntry is one row of the explorer: a folder, or a file.
type fsEntry struct {
	path string
	name string
	dir  bool
	size int64
}

// filesPanel is the explorer: the folder on show, and what it holds.
func (a *app) filesPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(1),
			s.Padding(0, 5)).Children(func() {
			a.iconButton(tr("Up one level", "上一级"), kit.ChevronUpIcon, a.dirUp)
			ui.Text(func() string { return a.shortDir() }).
				Style(s.Grow(1), s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1), s.Padding(0, 4))
			a.iconButton(tr("Worktree", "工作树"), kit.ForkIcon, a.openWorktreeDialog)
			a.iconButton(tr("Choose a folder", "选择文件夹"), kit.FolderIcon, a.pickDir)
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.dirNote.Get() != "" }, func() {
			ui.Text(func() string { return a.dirNote.Get() }).
				Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(3), s.Padding(8, 10))
		}, nil)
		ui.Show(func() bool { return len(a.entries.Get()) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(20)).Children(func() {
				ui.Text(tr("This folder is empty", "此文件夹为空")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			})
		}, func() {
			ui.List(a.entries, func(e fsEntry) string { return e.path }, func(e fsEntry, _ ui.ListRow) {
				a.fileRow(e)
			}).Style(s.Grow(1), s.MinHeight(0), s.Padding(4))
		})
	})
}

// fileRow is a folder or a file: a press opens the one, or enters the other.
func (a *app) fileRow(e fsEntry) {
	ic := kit.FileIcon
	if e.dir {
		ic = kit.FolderIcon
	}
	ui.ButtonBase().Label(e.name).Tooltip(e.path).OnClick(func() {
		if e.dir {
			a.requestDir(e.path)
			return
		}
		a.openFile(e.path)
	}).ContextMenu(a.fileMenu(e)).Style(s.Width(s.Fill), s.Height(27), s.Align(s.Center), s.Gap(8), s.Padding(0, 7),
		s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Icon(ic).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if e.dir {
					return fgAccent
				}
				return fgMuted
			}))
			ui.Text(e.name).Style(s.Grow(1), s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
			if !e.dir {
				ui.Text(humanSize(e.size)).Style(s.FontSize(10.5), s.TextColor(fgFaint))
			}
		})
}

// fileMenu is an explorer row's context menu: open it, show it in the
// system's file manager, or copy its path.
func (a *app) fileMenu(e fsEntry) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.Item(tr("Open", "打开")).OnClick(func() {
			if e.dir {
				a.requestDir(e.path)
				return
			}
			a.openFile(e.path)
		})
		m.Item(tr("Open in Explorer", "在资源管理器中打开")).OnClick(func() { a.revealInExplorer(e.path) })
		m.Item(tr("Copy path", "复制路径")).OnClick(func() {
			if a.c == nil {
				return
			}
			a.c.WriteClipboard(e.path)
			a.c.Toast(tr("Copied the path: ", "已复制路径：") + e.path)
		})
	}
}

// revealInExplorer opens the system's file manager at path, with the file
// selected there. The reveal comes from mygo, which Main wires up; a test
// replaces it.
func (a *app) revealInExplorer(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not open ", "无法打开 ") + path + tr(": ", "：") + err.Error())
		}
		return
	}
	reveal := a.revealItem
	if reveal == nil {
		reveal = mygo.Shell.RevealItem
	}
	if err := reveal(path); err != nil && a.c != nil {
		a.c.Toast(tr("Could not open the file manager: ", "无法打开资源管理器：") + err.Error())
	}
}

// readDir is os.ReadDir for the explorer's scans; a test replaces it to
// hold a scan open or make it fail.
var readDir = os.ReadDir

// scanDir reads a folder into sorted explorer entries: folders first, then
// both by name. It touches only the folder and its entries, so requestDir
// runs it off the window's thread.
func scanDir(path string) ([]fsEntry, error) {
	path = filepath.Clean(path)
	ents, err := readDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]fsEntry, 0, len(ents))
	for _, ent := range ents {
		e := fsEntry{path: filepath.Join(path, ent.Name()), name: ent.Name(), dir: ent.IsDir()}
		if !e.dir {
			if info, err := ent.Info(); err == nil {
				e.size = info.Size()
			}
		}
		out = append(out, e)
	}
	// The folders first, then both by name, as a file manager lists them.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir
		}
		return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
	})
	return out, nil
}

// applyDir shows a folder's scan unless a newer request replaced it. A
// failed scan keeps the previous folder and its entries and only notes the
// error, as a plain read did.
func (a *app) applyDir(path, prev string, seq int, out []fsEntry, err error) {
	if seq != a.dirSeq {
		return
	}
	if err != nil {
		a.dirPath.Set(prev)
		a.dirNote.Set(err.Error())
		return
	}
	a.dirPath.Set(path)
	a.dirNote.Set("")
	a.entries.Set(out)
}

// loadDir reads a folder into the explorer on the calling thread. It is the
// synchronous form for startup and tests; every click that changes the
// folder uses requestDir, which scans in a goroutine.
func (a *app) loadDir(path string) {
	path = filepath.Clean(path)
	prev := a.dirPath.Peek()
	a.dirSeq++
	seq := a.dirSeq
	out, err := scanDir(path)
	a.applyDir(path, prev, seq, out, err)
}

// requestDir shows a folder in the explorer without reading it on the
// window's thread: the folder is shown at once, its scan runs in a
// goroutine and lands through post while no newer request replaced it.
func (a *app) requestDir(path string) {
	path = filepath.Clean(path)
	prev := a.dirPath.Peek()
	a.dirSeq++
	seq := a.dirSeq
	a.dirPath.Set(path)
	a.dirNote.Set("")
	go func() {
		out, err := scanDir(path)
		a.post(func() { a.applyDir(path, prev, seq, out, err) })
	}()
}

// shortDir is the folder on show, with the home folder as "~".
func (a *app) shortDir() string {
	path := a.dirPath.Peek()
	if path == "" {
		return tr("No folder", "未选择文件夹")
	}
	if home := homeDir(); home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// dirUp shows the folder the one on show is in.
func (a *app) dirUp() {
	path := a.dirPath.Peek()
	if path == "" {
		return
	}
	parent := filepath.Dir(path)
	if parent == path {
		return
	}
	a.requestDir(parent)
}

// pickDir asks for a folder to show.
func (a *app) pickDir() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     tr("Choose a folder", "选择文件夹"),
			Parent:    win,
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		a.post(func() { a.requestDir(path) })
	}()
}

// readFile is os.ReadFile for files opened from the explorer; a test
// replaces it to hold a read open.
var readFile = os.ReadFile

// statFile is os.Stat for files opened from the explorer; a test replaces
// it to hold the size check open.
var statFile = os.Stat

// asyncOpenBytes is the size past which opening a file reads it in the
// background: small files open at once, while a large file (or a slow
// network share that reports one) never blocks the frame that opened it.
const asyncOpenBytes = 128 << 10

// openFile opens a file in the editor panel: an image as a preview, text in
// the editor, CSV/TSV as an editable table and xlsx as a read-only one.
func (a *app) openFile(path string) {
	if xlsx.IsSheetFile(path) && a.tables != nil {
		// A workbook is read and parsed off the window's thread like a
		// large text file; opening it never holds the frame.
		a.tables.requestXlsxPath(path)
		return
	}
	a.openFileIn(path, false)
}

// openTextFile opens a file explicitly in the text editor tab, bypassing the
// table routing used by CSV/TSV (used by the table panel's Text editor button).
func (a *app) openTextFile(path string) {
	a.openFileIn(path, true)
}

// openFileIn reads a file for openFile or openTextFile: small files on the
// window's thread, large ones in the background, where a later open drops
// an earlier one still reading.
func (a *app) openFileIn(path string, textOnly bool) {
	a.openSeq++
	seq := a.openSeq
	if info, err := statFile(path); err == nil && info.Size() > asyncOpenBytes {
		go func() {
			data, err := readFile(path)
			a.post(func() { a.landOpenFile(seq, path, data, err, textOnly) })
		}()
		return
	}
	data, err := readFile(path)
	a.landOpenFile(seq, path, data, err, textOnly)
}

// landOpenFile shows a file whose bytes were read, unless a newer open
// replaced it: an image as a preview, text in the editor, CSV/TSV in the
// table panel, or a toast saying why it could not be read.
func (a *app) landOpenFile(seq int, path string, data []byte, err error, textOnly bool) {
	if seq != a.openSeq {
		return
	}
	name := filepath.Base(path)
	if err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not read ", "无法读取 ") + name + tr(": ", "：") + err.Error())
		}
		return
	}
	if textOnly {
		if len(data) > 1<<20 || strings.IndexByte(string(data), 0) >= 0 {
			if a.c != nil {
				a.c.Toast(name + tr(" cannot be opened as text here", " 无法在此作为文本打开"))
			}
			return
		}
		a.loadDoc(path, string(data))
		a.panel.Set(true)
		a.panelTab.Set(tabDoc)
		return
	}
	if isTableFilePath(path) && a.tables != nil && a.tables.openTableBytes(path, data, nil) {
		return
	}
	a.showFile(path, data)
	a.panelTab.Set(tabDoc)
}

// showFile shows a file whose bytes were read: an image it decodes opens as a
// preview, anything else as text in the editor.
func (a *app) showFile(path string, data []byte) {
	name := filepath.Base(path)
	if bmp, ok := decodeImageFile(data); ok {
		w, h := bmp.Size()
		a.loadImageTab(path, "", bmp, w, h)
		return
	}
	if len(data) > 1<<20 {
		a.c.Toast(name + tr(" is too large to edit here", " 太大，无法在此编辑"))
		return
	}
	if strings.IndexByte(string(data), 0) >= 0 {
		a.c.Toast(name + tr(" does not look like text", " 看起来不是文本文件"))
		return
	}
	a.loadDoc(path, string(data))
}

// humanSize is a file's size, as short as it reads.
func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024))
}
