package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

type diskStamp struct {
	size    int64
	modTime int64
	sha256  string
}

func makeStamp(data []byte, info os.FileInfo) diskStamp {
	sum := sha256.Sum256(data)
	s := diskStamp{size: int64(len(data)), sha256: hex.EncodeToString(sum[:])}
	if info != nil {
		s.modTime = info.ModTime().UnixNano()
	}
	return s
}

func sameDiskContent(a, b diskStamp) bool { return a.sha256 == b.sha256 }

// writeTableAtomic writes a table via a same-directory temp file, fsync and
// rename, keeping the target file's permission bits. Failure removes temp.
func writeTableAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".yytable-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	keep = true
	return nil
}

func (h *tableHub) stopSaveTimer(t *tableTab) {
	t.saveGen++
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
}

// saveNow saves a dirty table only when disk content still matches what was
// last loaded or saved. External edits and deletions raise a conflict.
func (h *tableHub) saveNow(t *tableTab) bool { return h.saveTable(t, false) }

func (h *tableHub) saveTable(t *tableTab, force bool) bool {
	if t.readOnly {
		return false
	}
	if !t.dirty && !force {
		return t.conflict == ""
	}
	if t.timer != nil {
		h.stopSaveTimer(t)
	}
	if !force {
		disk, err := os.ReadFile(t.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				t.setConflict("deleted")
				t.notice = tr("File was deleted on disk; use Save As to write a copy.", "磁盘上的文件已被删除；请用「另存为」写出副本。")
			} else {
				t.notice = tr("Could not check disk before saving: ", "保存前无法检查磁盘文件：") + err.Error()
			}
			return false
		}
		if st := makeStamp(disk, nil); !sameDiskContent(st, t.stamp) {
			t.setConflict("modified")
			t.notice = tr("File changed on disk; choose Reload, Overwrite or Save As.", "文件在磁盘上已被外部修改；请选择重新加载、覆盖保存或另存为。")
			return false
		}
	}
	data := formatTable(t)
	t.saving = true
	if err := writeTableAtomic(t.path, data); err != nil {
		t.saving = false
		t.notice = tr("Save failed (file may be open in Excel); kept unsaved changes: ", "保存失败（文件可能被 Excel 占用），未保存改动已保留：") + err.Error()
		h.toast(t.notice)
		return false
	}
	info, _ := os.Stat(t.path)
	t.stamp = makeStamp(data, info)
	t.setDirty(false)
	t.saving = false
	t.setConflict("")
	t.notice = ""
	return true
}

// scheduleSave starts the 600 ms debounced auto-save on the app UI thread.
func (h *tableHub) scheduleSave(t *tableTab) {
	if t.readOnly || t.dirty == false || t.conflict != "" {
		return
	}
	h.stopSaveTimer(t)
	if h.app.c == nil {
		return
	}
	gen := t.saveGen
	t.timer = time.AfterFunc(600*time.Millisecond, func() {
		h.app.post(func() {
			if t.saveGen == gen && t.dirty && t.conflict == "" {
				h.saveNow(t)
			}
		})
	})
}

func (h *tableHub) saveAsDialog(t *tableTab) {
	if t.readOnly {
		return
	}
	win := h.app.win
	cur := t.path
	go func() {
		saved, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       tr("Save table as", "表格另存为"),
			Parent:      win,
			DefaultPath: cur,
			Filters:     []mygo.FileFilter{{Name: "CSV", Extensions: []string{"csv"}}, {Name: "TSV", Extensions: []string{"tsv"}}},
		})
		if err != nil || saved == "" {
			return
		}
		h.app.post(func() { h.saveAsPath(t, saved) })
	}()
}

func (h *tableHub) saveAsPath(t *tableTab, newPath string) bool {
	if t.readOnly || newPath == "" {
		return false
	}
	data := formatTable(t)
	if err := writeTableAtomic(newPath, data); err != nil {
		t.notice = tr("Save As failed: ", "另存为失败：") + err.Error()
		h.toast(t.notice)
		return false
	}
	h.stopSaveTimer(t)
	if idx := h.samePathIndex(newPath); idx >= 0 && h.tabs.Peek()[idx] != t {
		h.toast(tr("Another open table tab already uses that file; not switching paths.", "另一个已打开的表格页签已使用该文件，未切换路径。"))
		return false
	}
	t.path = filepath.Clean(newPath)
	info, _ := os.Stat(t.path)
	t.stamp = makeStamp(data, info)
	t.setDirty(false)
	t.setConflict("")
	t.notice = ""
	return true
}

// reloadFromDisk replaces unsaved model contents with disk state after the
// person explicitly chose Reload on a conflict.
func (h *tableHub) reloadFromDisk(t *tableTab) bool {
	data, err := os.ReadFile(t.path)
	if err != nil {
		t.notice = tr("Could not reload file: ", "无法重新加载文件：") + err.Error()
		return false
	}
	doc, err := parseTableBytes(data, t.path)
	if err != nil {
		t.notice = tr("Could not parse reloaded file: ", "重新加载的文件解析失败：") + err.Error()
		return false
	}
	h.stopSaveTimer(t)
	t.doc = doc
	t.hist = newTableHistory()
	t.cellSlots = map[cellKey]*cellSlot{}
	t.selRows.Clear()
	t.stamp = makeStamp(data, nil)
	t.setDirty(false)
	t.setConflict("")
	t.notice = ""
	h.promptKind.Set("")
	t.rev.Set(t.rev.Peek() + 1)
	refreshTableRows(t)
	return true
}

// flushAll saves all non-conflicted dirty tables (used before quit).
func (h *tableHub) flushAll() {
	for _, t := range h.tabs.Peek() {
		if !t.readOnly && t.dirty && t.conflict == "" {
			h.saveNow(t)
		}
	}
}

func (h *tableHub) hasUnsaved() bool {
	for _, t := range h.tabs.Peek() {
		if !t.readOnly && t.dirty {
			return true
		}
	}
	return false
}
