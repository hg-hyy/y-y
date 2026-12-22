// Diff: undoing one hunk of the chat's own change from the diff viewer.
// The revert is applied to the file on disk after the guards (the chat is
// at rest, the source is the chat's own changes, the viewer is not still
// comparing), a saved copy of the file is kept first so the revert can
// itself be undone, the write goes through the sandbox's checked open, and
// the undo is audited. A revert that fails leaves the file and the viewer
// as they were. It is never a model tool and never goes through approval:
// the person presses it.
package app

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"yy/internal/applog"
	"yy/internal/audit"
	"yy/internal/sandbox"
	"yy/internal/tools"
)

// renderDiffHunkActions puts on the hunk under the pointer the button that
// undoes that hunk in the file on disk. It replaces the viewer's own
// Revert and Keep buttons, which only change the buffer in memory.
func (a *app) renderDiffHunkActions(bar ui.Element, h *editor.DiffHunkActions) {
	idx := h.Index
	ui.Button(tr("Undo hunk", "撤销此段")).
		Style(s.Padding(0, 8), s.Height(20), s.MinHeight(20), s.FontSize(11)).
		OnClick(func() { a.revertDiffHunk(idx) })
}

// revertDiffHunk takes hunk idx of the change on show out of the file on
// disk, leaving the rest of the file as it is. The order is fixed: the
// guards first (the chat's own changes only, the chat at rest, the viewer
// not comparing, the file inside the workspace root, the hunk in range),
// then a saved copy of the file as it is now, then the revert in the
// viewer's buffer and the write of the buffer to the file, then the audit
// entry and a fresh reading of the changes. Any failure puts the viewer's
// buffer back and says why; the file is not changed.
func (a *app) revertDiffHunk(idx int) {
	c := a.cur
	if c == nil {
		return
	}
	if a.diffGitSig().Peek().src != srcChat {
		a.toast(tr("Undo hunk works only on this chat's own changes.", "只能撤销本次聊天自己的改动。"))
		return
	}
	if c.busy {
		a.toast(tr("Stop the run first: undoing a hunk changes files between turns.", "请先停止正在运行的任务：撤销此段只能在两轮之间改动文件。"))
		return
	}
	d := a.diffState
	if d == nil {
		return
	}
	if d.Comparing() {
		a.toast(tr("The diff is still being compared; try again in a moment.", "差异还在比较中，请稍后再试。"))
		return
	}
	ch, ok := a.selectedDiffChange()
	if !ok || ch.Undone || ch.Err != "" {
		return
	}
	if idx < 0 || idx >= len(d.Hunks()) {
		return
	}
	root := a.chatRoot(c)
	g := sandbox.Guard{Mode: sandbox.WorkspaceWrite, Root: root}
	abs, err := g.CheckWrite(ch.Path)
	if err != nil {
		a.toast(tr("Undo hunk refused: ", "无法撤销此段：") + err.Error())
		return
	}
	turn := 1
	if c.store != nil {
		if t := c.store.MetaCopy().Turn; t > 0 {
			turn = t
		}
	}
	h := tools.NewHistory(tools.DefaultHistoryDir())
	if h.Dir == "" {
		a.toast(tr("Undo hunk failed: there is no file history folder.", "无法撤销此段：没有文件历史目录。"))
		return
	}
	e, err := h.CaptureTurn(abs, c.sid, turn, "diff undo")
	if err != nil {
		a.toast(tr("Undo hunk failed: could not keep a copy of the file: ", "无法撤销此段：无法保留文件副本：") + err.Error())
		return
	}
	orig := d.New.String()
	d.Revert(idx)
	text := d.New.String()
	// The viewer compares LF text; the file is written back with the line
	// endings it has now, and its permissions are kept.
	newline := "\n"
	if existing, rerr := os.ReadFile(abs); rerr == nil && bytes.Contains(existing, []byte("\r\n")) {
		newline = "\r\n"
	}
	out := text
	if newline != "\n" {
		out = strings.ReplaceAll(out, "\n", newline)
	}
	perm := os.FileMode(0o644)
	if info, serr := os.Stat(abs); serr == nil {
		perm = info.Mode().Perm() | 0o600
	} else if errors.Is(serr, fs.ErrNotExist) {
		// The file was deleted: make its folder again before writing it.
		if dir := filepath.Dir(abs); dir != "" && dir != "." {
			if _, derr := g.CheckWrite(dir); derr == nil {
				_ = os.MkdirAll(dir, 0o755)
			}
		}
	}
	f, err := g.OpenWrite(abs, perm, true)
	if err == nil {
		err = writeDiffFile(f, []byte(out))
	}
	if err != nil {
		// Put the viewer back as it was: the file on disk did not change,
		// and the copy taken for this revert is not one /undo should use.
		d.New.Set(orig)
		if derr := h.Discard(e.ID); derr != nil {
			applog.Printf("file history not discarded for a failed hunk revert: %v", derr)
		}
		a.toast(tr("Undo hunk failed: the file could not be written: ", "无法撤销此段：无法写入文件：") + err.Error())
		return
	}
	a.auditCurrent(audit.TypeFile, "diff", "undo", ch.Path)
	a.refreshDiff()
	a.toast(tr("Undid one hunk of ", "已撤销 ") + filepath.Base(ch.Path) + tr("; the rest of the file is kept.", " 的这一段，其余内容保留。"))
}

// writeDiffFile truncates the open file, writes data at its start and
// closes it, so the write lands in the very file the guard checked.
func writeDiffFile(f *os.File, data []byte) error {
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.WriteAt(data, 0); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
