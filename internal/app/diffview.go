// Diff: the file changes the agent made in the chat on show, shown with
// mygo's diff viewer one file at a time, unified or split, with an undo of
// the last turn's changes in the panel itself.
package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"yy/internal/snapshot"
	"yy/internal/tools"
)

// The layouts the diff viewer shows in.
const (
	diffUnifiedLayout = iota
	diffSplitLayout
)

// diffMaxText is the largest text the diff panel compares; a file larger
// than this is reported rather than compared.
const diffMaxText = 1 << 20

// errDiffTooBig says a file is too large to compare in the panel.
var errDiffTooBig = errors.New("the file is too large to compare")

// errDiffBinary says a file is binary and has no lines to compare.
var errDiffBinary = errors.New("the file is binary")

// diffChange is one change kept in the file history for the chat on show:
// the file before and after the change, and whether an undo took it back.
type diffChange struct {
	ID      string // the history entry's id
	Path    string
	Name    string
	Turn    int
	Action  string // "Created", "Updated" or "Edited"
	Created bool
	Undone  bool
	Old     string // the file before the change
	New     string // the file after it: the next change's old text, or the file as it stands now
	Err     string // why the change cannot be shown
}

// diffViewKey names what the diff viewer on show is made for: the change
// selected, the layout, and the reading of the changes it came from.
type diffViewKey struct {
	ID     string
	Layout int
	Rev    int
}

// refreshDiff reads the chat's kept file changes again and has the diff
// viewer made anew with them. The change on show stays selected while it
// is still there; otherwise the newest is.
func (a *app) refreshDiff() {
	sid := ""
	root := ""
	if a.cur != nil {
		sid = a.cur.sid
		root = a.chatRoot(a.cur)
	}
	list := loadDiffChanges(sid, root)
	a.diffChanges.Set(list)
	sel := a.diffSel.Peek()
	found := false
	for _, c := range list {
		if c.ID == sel {
			found = true
			break
		}
	}
	if !found {
		if len(list) > 0 {
			a.diffSel.Set(list[0].ID)
		} else {
			a.diffSel.Set("")
		}
	}
	a.diffRev.Update(func(n int) int { return n + 1 })
}

// showDiff opens the panel on the file changes of the chat on show.
func (a *app) showDiff() {
	a.panel.Set(true)
	a.refreshDiff()
	a.panelTab.Set(tabDiff)
}

// loadDiffChanges reads the changes kept for a chat, newest first: the file
// history's copies and, for files the file tools never saved (a shell
// command, an SSH transfer or an MCP tool), what the turn snapshots show.
// A file change the history already records is not listed twice.
func loadDiffChanges(sid, root string) []diffChange {
	if sid == "" {
		return nil
	}
	out := loadHistoryDiffChanges(sid)
	seen := make(map[string]bool, len(out))
	for _, c := range out {
		seen[diffKey(c.Turn, c.Path)] = true
	}
	if root == "" {
		return out
	}
	dir := snapshot.DefaultDir()
	if dir == "" {
		return out
	}
	for _, d := range snapshot.New(dir).Changes(sid, root) {
		abs := filepath.Join(root, filepath.FromSlash(d.Path))
		if seen[diffKey(d.Turn, abs)] {
			continue
		}
		c := diffChange{
			ID: fmt.Sprintf("snapshot:%d:%s", d.Turn, d.Path), Path: abs, Name: filepath.Base(abs),
			Turn: d.Turn, Action: d.Action, Created: d.Action == "Created", Undone: d.Undone,
		}
		oldText, err := readDiffPath(d.OldPath)
		if err == nil {
			var newText string
			if newText, err = readDiffPath(d.NewPath); err == nil {
				c.Old, c.New = oldText, newText
			}
		}
		if err != nil {
			c.Err = diffErrText(err)
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Turn > out[j].Turn })
	return out
}

// diffKey names one change for telling a file-history change and a
// snapshot change of the same turn and file apart.
func diffKey(turn int, path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return fmt.Sprintf("%d:%s", turn, diffPathKey(path))
}

// readDiffPath reads the text of a snapshot change's side; an empty path is
// a file the turn created or deleted, which compares against nothing.
func readDiffPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return readDiffText(path)
}

// loadHistoryDiffChanges reads the changes the file history kept for a chat,
// newest first. Each change's old text is its saved copy; its new text is
// the next newer change's saved copy of the same file, or the file as it
// stands now for the newest change. Entries an undo used are kept, marked
// undone.
func loadHistoryDiffChanges(sid string) []diffChange {
	dir := tools.DefaultHistoryDir()
	if dir == "" {
		return nil
	}
	h := tools.NewHistory(dir)
	var entries []tools.Entry
	for _, e := range h.List("") {
		if e.Session != sid || e.Turn <= 0 {
			continue
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil
	}
	newer := map[string]tools.Entry{}
	out := make([]diffChange, 0, len(entries))
	for _, e := range entries {
		key := diffPathKey(e.Path)
		c := diffChange{
			ID: e.ID, Path: e.Path, Name: filepath.Base(e.Path), Turn: e.Turn,
			Action: diffAction(e), Created: !e.Existed, Undone: e.Undone,
		}
		old, err := historyDiffText(dir, e)
		if err != nil {
			c.Err = diffErrText(err)
		} else {
			c.Old = old
		}
		if c.Err == "" {
			var nw string
			if prev, ok := newer[key]; ok {
				nw, err = historyDiffText(dir, prev)
				if err != nil {
					// The newer change's copy is gone: fall back to the
					// file as it stands now.
					nw, err = currentDiffText(e.Path)
				}
			} else {
				nw, err = currentDiffText(e.Path)
			}
			if err != nil {
				c.Err = diffErrText(err)
			} else {
				c.New = nw
			}
		}
		newer[key] = e
		out = append(out, c)
	}
	return out
}

// diffAction names what a kept change did to its file, as artifact cards
// name it.
func diffAction(e tools.Entry) string {
	switch e.Note {
	case "edit_file":
		return "Edited"
	case "write_file":
		if e.Existed {
			return "Updated"
		}
		return "Created"
	}
	if e.Existed {
		return "Updated"
	}
	return "Created"
}

// diffPathKey groups the changes of one file, ignoring case on Windows.
func diffPathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// historyDiffText reads the saved copy of a file, empty for a file the
// change made.
func historyDiffText(dir string, e tools.Entry) (string, error) {
	if !e.Existed {
		return "", nil
	}
	return readDiffText(filepath.Join(dir, e.ID, "content.bak"))
}

// currentDiffText reads the file as it stands now; a file that is gone
// reads as empty, as after an undone creation.
func currentDiffText(path string) (string, error) {
	text, err := readDiffText(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return text, err
}

// readDiffText reads a text file to compare, refusing one larger than the
// panel compares.
func readDiffText(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, diffMaxText+1))
	if err != nil {
		return "", err
	}
	if len(data) > diffMaxText {
		return "", errDiffTooBig
	}
	// A NUL byte is how a binary file announces itself: there are no lines
	// to compare in an image, an archive or an executable.
	if bytes.IndexByte(data, 0) >= 0 {
		return "", errDiffBinary
	}
	// A diff compares lines, not line endings: CRLF reads as LF.
	return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

// diffErrText says in the interface's language why a change cannot be
// shown.
func diffErrText(err error) string {
	if errors.Is(err, errDiffTooBig) {
		return tr("This file is too large to compare here.", "该文件太大，无法在此对比。")
	}
	if errors.Is(err, errDiffBinary) {
		return tr("This is a binary file and cannot be compared here.", "这是二进制文件，无法在此对比。")
	}
	return tr("Could not read this change: ", "无法读取该改动：") + err.Error()
}

// selectedDiffChange is the change the Diff tab shows: the one selected
// while it is still there, otherwise the newest.
func (a *app) selectedDiffChange() (diffChange, bool) {
	list := a.diffChanges.Peek()
	sel := a.diffSel.Peek()
	for _, c := range list {
		if c.ID == sel {
			return c, true
		}
	}
	if len(list) > 0 {
		return list[0], true
	}
	return diffChange{}, false
}

// diffPanel is the Diff tab: its header with the view switch and the undo
// button, the changed files, and the change on show.
func (a *app) diffPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Gap(4),
			s.Padding(0, 5)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Padding(0, 4)).Children(func() {
				ui.Icon(kit.DiffIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
				ui.Text(tr("Changes", "改动")).Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
			})
			a.iconToggleButton(func() string {
				if a.diffLayout.Get() == diffUnifiedLayout {
					return tr("Split view", "分栏视图")
				}
				return tr("Unified view", "统一视图")
			}, func() *ui.SVG {
				if a.diffLayout.Get() == diffUnifiedLayout {
					return kit.SplitIcon
				}
				return kit.UnifiedIcon
			}, func() {
				if a.diffLayout.Peek() == diffUnifiedLayout {
					a.diffLayout.Set(diffSplitLayout)
				} else {
					a.diffLayout.Set(diffUnifiedLayout)
				}
			})
			a.iconButton(tr("Undo last turn", "撤销上一轮改动"), kit.UndoIcon, a.undoFiles)
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return len(a.diffChanges.Get()) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(20)).Children(func() {
				ui.Text(tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")).
					Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(3))
			})
		}, a.diffBody)
	})
}

// diffBody is the changes tab with something to show: the changed files
// newest first, then the change on show.
func (a *app) diffBody() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		// A few rows of files at most: the list scrolls when a turn
		// changed many, leaving the diff below its room.
		ui.DynamicOn(func() int { return len(a.diffChanges.Get()) }, func(n int) {
			h := float32(n*30 + 8)
			if h > 150 {
				h = 150
			}
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(h), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(4), s.Gap(1)).Children(func() {
					ui.For(a.diffChanges, func(c diffChange) string { return c.ID }, func(c diffChange) {
						a.diffRow(c)
					})
				})
			})
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		a.diffDetail()
	})
}

// diffRow is one changed file in the changes list: a press shows its diff.
// Its label names the turn too, so two changes of one file are told apart.
func (a *app) diffRow(c diffChange) {
	selected := func() bool { return a.diffSel.Get() == c.ID }
	turn := fmt.Sprintf(tr("turn %d", "第 %d 轮"), c.Turn)
	ui.ButtonBase().Label(c.Name+" ("+turn+")").Tooltip(c.Path).OnClick(func() { a.diffSel.Set(c.ID) }).
		Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Gap(8), s.Padding(0, 8),
			s.Radius(7), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if selected() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if c.Undone {
					return fgFaint
				}
				return fgAccent
			}))
			ui.Text(c.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(artifactActionName(c.Action)).Style(s.FontSize(10), s.TextColor(fgMuted),
				s.Padding(2, 6), s.Radius(999), s.Background(bgField))
			if c.Undone {
				ui.Text(tr("Undone", "已撤销")).Style(s.FontSize(10), s.TextColor(fgMuted),
					s.Padding(2, 6), s.Radius(999), s.Background(bgField))
			}
			ui.Text(turn).Style(s.FontSize(10), s.TextColor(fgFaint))
		})
}

// diffDetail is the change on show: its file and status, then the diff
// viewer, or why there is none.
func (a *app) diffDetail() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() diffViewKey {
			return diffViewKey{ID: a.diffSel.Get(), Layout: a.diffLayout.Get(), Rev: a.diffRev.Get()}
		}, func(k diffViewKey) {
			a.diffState = nil
			c, ok := a.selectedDiffChange()
			if !ok {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10)).Children(func() {
				ui.Text(shortPath(c.Path)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11),
					s.TextColor(fgMuted), s.MaxLines(1))
				ui.Text(artifactActionName(c.Action)).Style(s.FontSize(10), s.TextColor(fgMuted),
					s.Padding(2, 6), s.Radius(999), s.Background(bgField))
				if c.Undone {
					ui.Text(tr("Undone", "已撤销")).Style(s.FontSize(10), s.TextColor(fgMuted),
						s.Padding(2, 6), s.Radius(999), s.Background(bgField))
				}
			})
			if c.Undone {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
					s.Justify(s.Center), s.Padding(20)).Children(func() {
					ui.Text(fmt.Sprintf(tr("This change was undone: the file is back to how it was before turn %d.",
						"该改动已撤销：文件已恢复到第 %d 轮之前的状态。"), c.Turn)).
						Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(4))
				})
				return
			}
			if c.Err != "" {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
					s.Justify(s.Center), s.Padding(20)).Children(func() {
					ui.Text(c.Err).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(4))
				})
				return
			}
			layout := editor.DiffUnified
			if k.Layout == diffSplitLayout {
				layout = editor.DiffSplit
			}
			d := &editor.DiffState{
				Old:      editor.NewBuffer(c.Old),
				New:      editor.NewBuffer(c.New),
				Layout:   layout,
				Editable: false,
			}
			if lang := editor.LanguageFor(filepath.Base(c.Path)); lang != nil {
				d.Old.SetLanguage(lang)
				d.New.SetLanguage(lang)
			}
			a.diffState = d
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(0, 8, 8, 8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
					s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder),
					s.Overflow(s.Clip)).Children(func() {
					editor.DiffView(d).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
				})
			})
		})
	})
}
