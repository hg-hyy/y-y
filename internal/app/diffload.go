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

	"yy/internal/linediff"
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
		a.requestDiff()
		return
	}
	a.diffStale = true
}

// refreshDiffIfStale reads the changes a chat switch left for later, when
// the Diff tab is about to show.
func (a *app) refreshDiffIfStale() {
	if a.diffStale {
		a.requestDiff()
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
// comparison the diff viewer uses (linediff: the viewer's histogram + Myers
// diff, without the viewer's UI signals, so it is safe on a background
// thread). Texts larger than what the viewer compares on the main thread are
// left uncounted in the list; the viewer counts them once its own comparison
// is done.
func diffTextStats(old, new string) (added, deleted int) {
	if old == new {
		return 0, 0
	}
	if len(old)+len(new) > 1<<20 || strings.Count(old, "\n")+strings.Count(new, "\n") > 10000 {
		return 0, 0
	}
	return linediff.Stats(diffLines(old), diffLines(new))
}

// diffLines splits a text into the lines the diff compares, as the viewer
// does for a read-only diff: each with its line feed, the last without one
// when the text ends without, and none for an empty text.
func diffLines(text string) []string {
	if text == "" {
		return nil
	}
	ls := strings.SplitAfter(text, "\n")
	if ls[len(ls)-1] == "" {
		ls = ls[:len(ls)-1]
	}
	return ls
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

// diffSnap is what a Diff refresh needs from the window's thread: the chat
// and source picked, taken before the read runs in a goroutine.
type diffSnap struct {
	sid, root    string
	sel          gitDiffSelection
	worktree     string
	side         bool
	worktreeBase string
	projectPath  string
}

// snapshotDiff takes what a Diff refresh needs from the window's thread and
// clears the stale mark.
func (a *app) snapshotDiff() diffSnap {
	a.diffStale = false
	s := diffSnap{}
	if a.cur != nil {
		s.sid = a.cur.sid
		s.root = a.chatRoot(a.cur)
		s.worktree = a.cur.worktree
		s.side = a.cur.side
		s.worktreeBase = a.cur.worktreeBase
		if p := a.projectByID(a.cur.proj); p != nil {
			s.projectPath = p.path
		}
	}
	s.sel = a.diffGitSig().Peek()
	if s.sel.src == srcWorktreeBase && (a.cur == nil || a.cur.worktree == "") {
		// The chat left its worktree: the worktree source is gone.
		s.sel = gitDiffSelection{}
		a.diffGitSig().Set(s.sel)
	}
	return s
}

// diffDirBaseFor is gitDiffDirBase over a snapshot: the folder and base a
// git source reads, resolved without touching the window's thread, since
// finding the project's git root starts git.
func diffDirBaseFor(s diffSnap, sel gitDiffSelection) (dir, base string) {
	if s.worktree != "" && (s.side || validWorktreeDir(s.sid, s.worktree)) {
		if sel.src == srcWorktreeBase {
			return s.worktree, baseOrHEAD(s.worktreeBase)
		}
		return s.worktree, ""
	}
	if sel.src == srcWorktreeBase {
		return "", ""
	}
	if strings.TrimSpace(s.projectPath) == "" {
		return "", ""
	}
	return tools.GitRoot(s.projectPath), ""
}

// loadDiffFor reads the changes a snapshot asks for: kept file copies for
// the chat's own source, or a git diff for a git source.
func loadDiffFor(s diffSnap) ([]diffChange, error) {
	if s.sel.src == srcChat {
		return diffChangesLoader(s.sid, s.root), nil
	}
	dir, base := diffDirBaseFor(s, s.sel)
	return loadGitDiffChanges(dir, s.sel, base)
}

// landDiff applies a refresh's result unless a newer refresh replaced it.
// It reports whether the result was applied.
func (a *app) landDiff(seq int, s diffSnap, list []diffChange, err error) bool {
	if seq != a.diffSeq {
		return false
	}
	note := ""
	if err != nil {
		note = gitDiffErrText(err)
	}
	if s.sel.src == srcChat {
		var turns []*turn
		if a.turns != nil {
			turns = a.turns.Peek()
		}
		annotateDiffChanges(list, turns)
	}
	a.diffNoteSig().Set(note)
	a.diffChanges.Set(list)
	want := a.diffSel.Peek()
	found := false
	for _, c := range list {
		if c.ID == want {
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
	a.syncDiffView(list)
	a.diffRev.Update(func(n int) int { return n + 1 })
	return true
}

// refreshDiff reads the changes of the Diff tab's source again and has the
// diff viewer made anew with them: the chat's kept file changes, or the
// read-only git diff of the source picked. The change on show stays
// selected while it is still there; otherwise the first is. Explicit
// actions (undo, rewind, a new turn, /worktree) use it too: the read runs
// off the window's thread exactly as requestDiff does, so the click or the
// command never waits on history, snapshots or git.
func (a *app) refreshDiff() {
	a.requestDiff()
}

// refreshDiffThen is refreshDiff with then run on the window's thread once
// the result has landed (after the newest request when another replaced it).
func (a *app) refreshDiffThen(then func()) {
	a.requestDiffThen(then)
}

// requestDiff reads the Diff tab's changes off the window's thread, as a
// chat switch or opening the tab does: the list on show keeps its changes
// until the read lands, and a newer request drops an older one.
func (a *app) requestDiff() {
	a.requestDiffThen(nil)
}

// requestDiffThen reads the changes off the window's thread and runs then
// on the window's thread after landDiff applied them. It is the one
// background form refreshDiff, /diff and the step-file jump build on.
func (a *app) requestDiffThen(then func()) {
	if then != nil {
		a.diffAfter = append(a.diffAfter, then)
	}
	a.diffSeq++
	seq := a.diffSeq
	s := a.snapshotDiff()
	folder, inWorktree := s.gitFolder()
	a.diffPending++
	go func() {
		// Warm the source menu's git facts in the same read.
		a.ensureDiffGitFacts(folder, inWorktree)
		list, err := loadDiffFor(s)
		a.post(func() {
			applied := a.landDiff(seq, s, list, err)
			a.diffPending--
			if applied && len(a.diffAfter) > 0 {
				after := a.diffAfter
				a.diffAfter = nil
				for _, fn := range after {
					fn()
				}
			}
		})
	}()
}

// diffCommandText is /diff's reply: the chat's kept changes, its workspace
// snapshots and the snapshot turns /undo skipped.
func diffCommandText(mine []tools.Entry, snaps []snapshot.Meta, skips []snapshot.Skip) string {
	var b strings.Builder
	if len(mine) > 0 {
		b.WriteString(tr("File changes in this chat:", "当前聊天的文件修改："))
		for _, e := range mine {
			fmt.Fprintf(&b, "\n- %s (turn %d", e.Path, e.Turn)
			if !e.Existed {
				b.WriteString(tr(", created", "，新建"))
			}
			if e.Undone {
				b.WriteString(tr(", undone", "，已撤销"))
			}
			b.WriteString(")")
		}
	}
	if len(snaps) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(tr("Workspace snapshots:", "工作区快照："))
		for _, m := range snaps {
			fmt.Fprintf(&b, tr("\n- turn %d (%d file(s)", "\n- 第 %d 轮（%d 个文件"), m.Turn, len(m.Files))
			if m.Undone {
				b.WriteString(tr(", undone", "，已撤销"))
			}
			b.WriteString(")")
		}
	}
	if len(skips) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(tr("Skipped snapshots (/undo cannot cross these turns):", "已跳过的快照（/undo 无法越过这些轮）："))
		for _, k := range skips {
			fmt.Fprintf(&b, tr("\n- turn %d: snapshot skipped: %s", "\n- 第 %d 轮：快照已跳过：%s"), k.Turn, k.Reason)
		}
	}
	return b.String()
}
