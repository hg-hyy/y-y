// Loading the changes the Diff tab shows for the chat: the copies the file
// history kept and the changes the turn snapshots saw. The git sources load
// through gitdiff.go instead.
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

	"github.com/egoist/mygo/ui/editor"

	"yy/internal/snapshot"
	"yy/internal/tools"
)

// diffMaxText is the largest text the diff panel compares: the same limit
// the turn snapshots keep a file up to (snapshot.MaxFileBytes), so a file a
// snapshot kept is never too large to compare here.
const diffMaxText = snapshot.MaxFileBytes

// errDiffTooBig says a file is too large to compare in the panel.
var errDiffTooBig = errors.New("the file is too large to compare")

// errDiffBinary says a file is binary and has no lines to compare.
var errDiffBinary = errors.New("the file is binary")

// refreshDiffIfShown reads the chat's changes when the Diff tab is on show;
// when it is not, the read waits until the tab opens.
func (a *app) refreshDiffIfShown() {
	if a.panel.Peek() && a.panelTab.Peek() == tabDiff {
		a.refreshDiff()
		return
	}
	a.diffStale = true
}

// refreshDiffIfStale reads the changes a chat switch left for later, when
// the Diff tab is about to show.
func (a *app) refreshDiffIfStale() {
	if a.diffStale {
		a.refreshDiff()
	}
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
	if root != "" {
		if dir := snapshot.DefaultDir(); dir != "" {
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
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Turn > out[j].Turn })
	fillDiffStats(out)
	return out
}

// fillDiffStats counts the added and deleted lines of each chat change, so
// the list shows +N -M without opening the diff. A change that cannot be
// shown (binary, too large) is not counted.
func fillDiffStats(list []diffChange) {
	for i := range list {
		c := &list[i]
		if c.Err != "" {
			continue
		}
		c.Add, c.Del = diffTextStats(c.Old, c.New)
	}
}

// diffTextStats counts the lines a change adds and deletes with the same
// comparison the diff viewer uses. Texts larger than what the viewer
// compares on the main thread are left uncounted in the list; the viewer
// counts them once its own comparison is done.
func diffTextStats(old, new string) (added, deleted int) {
	if old == new {
		return 0, 0
	}
	if len(old)+len(new) > 1<<20 || strings.Count(old, "\n")+strings.Count(new, "\n") > 10000 {
		return 0, 0
	}
	d := &editor.DiffState{Old: editor.NewBuffer(old), New: editor.NewBuffer(new)}
	return d.Stats()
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
			Action: diffAction(e), Created: !e.Existed, Undone: e.Undone, At: e.At,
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
