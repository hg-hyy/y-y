// Trash for shell deletes: a plain delete command (rm, del, rd, Remove-Item)
// whose targets are all plain paths inside the workspace moves them under
// .yy/trash instead of erasing them, and /trash lists, restores or empties
// what was kept. Anything else (globs, variables, pipes, chains, find
// -delete, missing targets) runs as the shell command it was.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"yy/internal/applog"
)

// trashItem is one moved path: where it came from and where it sits inside
// its trash entry.
type trashItem struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// trashEntry is one delete command's worth of trashed paths.
type trashEntry struct {
	ID    string      `json:"id"`
	Time  time.Time   `json:"time"`
	Items []trashItem `json:"items"`
}

// trashManifest is the file each trash entry keeps beside its paths.
const trashManifest = "manifest.json"

// trashRoot is the trash folder of a workspace.
func trashRoot(root string) string {
	return filepath.Join(root, ".yy", "trash")
}

// trashFlags are the delete options that do not change which paths go, so a
// command carrying only these still moves its targets to the trash.
var trashFlags = map[string]bool{
	"-r": true, "-f": true, "-i": true, "-v": true, "-q": true, "-d": true,
	"-rf": true, "-fr": true, "-ri": true, "-ir": true, "-rv": true, "-vr": true,
	"-fv": true, "-vf": true, "-rfv": true, "-vfr": true,
	"--recursive": true, "--force": true, "--verbose": true, "--quiet": true,
	"-recurse": true, "-force": true, "-verbose": true, "-confirm": true,
}

// trashTargets reads a delete-only command into its target paths. It reports
// false for any command it does not fully understand: shell syntax, globs,
// variables, unknown options or another program.
func trashTargets(command string) ([]string, bool) {
	c := strings.TrimSpace(command)
	if c == "" {
		return nil, false
	}
	// Shell syntax and expansions are left to the shell: the trash only
	// takes plain paths written out in full.
	if strings.ContainsAny(c, "|&;<>`$\n\r*?[](){}%~!^") {
		return nil, false
	}
	fields, ok := trashFields(c)
	if !ok || len(fields) < 2 {
		return nil, false
	}
	prog := strings.ToLower(filepath.Base(strings.ReplaceAll(fields[0], `\`, "/")))
	prog = strings.TrimSuffix(prog, ".exe")
	switch prog {
	case "rm", "del", "erase", "rd", "rmdir", "remove-item", "ri":
	default:
		return nil, false
	}
	var targets []string
	endFlags := false
	for i := 1; i < len(fields); i++ {
		t := fields[i]
		if t == "" {
			continue
		}
		if !endFlags {
			if t == "--" {
				endFlags = true
				continue
			}
			if strings.HasPrefix(t, "-") {
				name, value, hasValue := strings.Cut(strings.ToLower(t), ":")
				if name == "-path" || name == "-literalpath" {
					if hasValue && value != "" {
						targets = append(targets, value)
					} else if i+1 < len(fields) {
						i++
						targets = append(targets, fields[i])
					} else {
						return nil, false
					}
					continue
				}
				if !trashFlags[name] {
					return nil, false
				}
				continue
			}
			// cmd.exe switches: /s /q /f /a etc.
			if len(t) == 2 && t[0] == '/' && strings.ContainsRune("sqfardh?", rune(strings.ToLower(t)[1])) {
				continue
			}
		}
		targets = append(targets, t)
	}
	if len(targets) == 0 {
		return nil, false
	}
	return targets, true
}

// trashFields splits a command on whitespace, keeping quoted text together.
// An unbalanced quote makes the command one the trash leaves alone.
func trashFields(s string) ([]string, bool) {
	var out []string
	var b strings.Builder
	var quote byte
	inToken := false
	flush := func() {
		if inToken {
			out = append(out, b.String())
			b.Reset()
			inToken = false
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
			inToken = true
		case ' ', '\t':
			flush()
		default:
			b.WriteByte(c)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	flush()
	return out, true
}

// trashEligible resolves one target inside the workspace and reports whether
// it may go to the trash. yy's own .yy folder, the workspace root itself,
// paths outside it and paths that do not exist are never taken.
func trashEligible(root, dir, target string) (string, bool) {
	t := strings.TrimSpace(target)
	if t == "" || strings.HasPrefix(t, "-") || strings.ContainsAny(t, "*?[]$%`~") {
		return "", false
	}
	p := t
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	p = filepath.Clean(p)
	if !pathWithinRoot(root, p) {
		return "", false
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || rel == "" {
		return "", false
	}
	if rel == ".yy" || strings.HasPrefix(rel, ".yy"+string(filepath.Separator)) {
		return "", false
	}
	if _, err := os.Lstat(p); err != nil {
		return "", false
	}
	return p, true
}

// pruneNested drops targets that sit inside another target of the same
// command: moving the outer folder takes the inner path along.
func pruneNested(paths []string) []string {
	sort.SliceStable(paths, func(i, j int) bool {
		if len(paths[i]) != len(paths[j]) {
			return len(paths[i]) < len(paths[j])
		}
		return paths[i] < paths[j]
	})
	var out []string
	for _, p := range paths {
		nested := false
		for _, kept := range out {
			if p != kept && pathWithinRoot(kept, p) {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, p)
		}
	}
	return out
}

// trashMoveCommand turns a delete-only command over workspace paths into a
// move under .yy/trash. It reports false when the command is not one it can
// safely take over, so the caller runs it as a normal shell command. When it
// does take over it always reports true: a move that failed is described in
// the message, and nothing is erased.
func trashMoveCommand(root, dir, command string) (string, bool) {
	targets, ok := trashTargets(command)
	if !ok {
		return "", false
	}
	seen := map[string]bool{}
	var abs []string
	for _, t := range targets {
		p, ok := trashEligible(root, dir, t)
		if !ok {
			return "", false
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		abs = append(abs, p)
	}
	if len(abs) == 0 {
		return "", false
	}
	abs = pruneNested(abs)

	trash := trashRoot(root)
	base := time.Now().Format("20060102-150405")
	id := base
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(trash, id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
	entryDir := filepath.Join(trash, id)
	if err := os.MkdirAll(entryDir, 0o755); err != nil {
		return fmt.Sprintf(tr("Could not move the paths to the trash (%v): nothing was deleted.", "无法移入回收站（%v）：未删除任何内容。"), err), true
	}
	entry := trashEntry{ID: id, Time: time.Now()}
	var moved []trashItem
	rollback := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			_ = os.Rename(filepath.Join(entryDir, moved[i].To), moved[i].From)
		}
		_ = os.RemoveAll(entryDir)
	}
	for _, p := range abs {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			rollback()
			return fmt.Sprintf(tr("Could not move %s to the trash (%v): nothing was deleted.", "无法将 %s 移入回收站（%v）：未删除任何内容。"), p, err), true
		}
		dest := filepath.Join(entryDir, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			rollback()
			return fmt.Sprintf(tr("Could not move %s to the trash (%v): nothing was deleted.", "无法将 %s 移入回收站（%v）：未删除任何内容。"), p, err), true
		}
		if err := os.Rename(p, dest); err != nil {
			rollback()
			return fmt.Sprintf(tr("Could not move %s to the trash (%v): nothing was deleted.", "无法将 %s 移入回收站（%v）：未删除任何内容。"), p, err), true
		}
		moved = append(moved, trashItem{From: p, To: rel})
	}
	entry.Items = moved
	data, err := json.MarshalIndent(entry, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(entryDir, trashManifest), data, 0o644)
	}
	if err != nil {
		// The paths are already safe in the entry folder: keep them there
		// and say so rather than moving them back into a real delete.
		applog.Printf("trash manifest for %s not written: %v", id, err)
	}
	names := make([]string, 0, len(moved))
	for _, it := range moved {
		names = append(names, filepath.ToSlash(it.To))
	}
	return fmt.Sprintf(tr("Moved %d item(s) to the trash (.yy/trash/%s): %s. Restore with /trash restore %s, or list it with /trash list.",
		"已将 %d 项移入回收站（.yy/trash/%s）：%s。可用 /trash restore %s 恢复，或 /trash list 查看。"),
		len(moved), id, strings.Join(names, ", "), id), true
}

// readTrashEntries reads the workspace's trash, oldest first. A folder
// without a readable manifest is skipped.
func readTrashEntries(root string) []trashEntry {
	dir := trashRoot(root)
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []trashEntry
	for _, d := range list {
		if !d.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, d.Name(), trashManifest))
		if err != nil {
			continue
		}
		var e trashEntry
		if err := json.Unmarshal(data, &e); err != nil {
			continue
		}
		if e.ID == "" {
			e.ID = d.Name()
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// trashCommand answers /trash: list what the trash keeps, restore one entry
// or the newest, or empty it for good.
func (a *app) trashCommand(cmd, arg string) {
	c := a.cur
	if c == nil {
		return
	}
	root := strings.TrimSpace(a.folderFor(c).cwd)
	if root == "" {
		a.notice(cmd, tr("No workspace folder for this chat.", "当前聊天没有工作区目录。"))
		return
	}
	args := strings.Fields(strings.ToLower(arg))
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "list":
		entries := readTrashEntries(root)
		if len(entries) == 0 {
			a.notice(cmd, tr("Trash is empty.", "回收站为空。"))
			return
		}
		var b strings.Builder
		b.WriteString(tr("Trash in .yy/trash:", "回收站（.yy/trash）："))
		for _, e := range entries {
			b.WriteString(fmt.Sprintf("\n- %s · %s · %s", e.ID, e.Time.Format("2006-01-02 15:04"),
				fmt.Sprintf(tr("%d item(s)", "%d 项"), len(e.Items))))
			for i, it := range e.Items {
				if i == 8 && len(e.Items) > 9 {
					b.WriteString(fmt.Sprintf("\n  … %d", len(e.Items)-8))
					break
				}
				b.WriteString("\n  " + filepath.ToSlash(it.To))
			}
		}
		b.WriteString("\n" + tr("Restore: /trash restore <id|latest>. Delete for good: /trash empty.",
			"恢复：/trash restore <编号|latest>；彻底删除：/trash empty。"))
		a.notice(cmd, b.String())
	case "restore":
		if c.busy || a.busy.Peek() {
			a.notice(cmd, tr("Stop the run first: /trash restores files between turns.",
				"请先停止正在运行的任务：/trash 只能在两轮之间恢复文件。"))
			return
		}
		entries := readTrashEntries(root)
		if len(entries) == 0 {
			a.notice(cmd, tr("Trash is empty: nothing to restore.", "回收站为空：没有可恢复的内容。"))
			return
		}
		want := "latest"
		if len(args) > 1 {
			want = args[1]
		}
		var entry *trashEntry
		if want == "latest" {
			entry = &entries[len(entries)-1]
		} else {
			for i := range entries {
				if entries[i].ID == want {
					entry = &entries[i]
					break
				}
			}
		}
		if entry == nil {
			a.notice(cmd, fmt.Sprintf(tr("No trash entry %q: /trash list shows the ids.", "没有编号为 %q 的回收站条目：可用 /trash list 查看。"), want))
			return
		}
		entryDir := filepath.Join(trashRoot(root), entry.ID)
		var conflicts []string
		for _, it := range entry.Items {
			if !pathWithinRoot(root, it.From) || !pathWithinRoot(entryDir, filepath.Join(entryDir, it.To)) {
				a.notice(cmd, fmt.Sprintf(tr("Trash entry %s names a path outside the workspace: nothing was restored.", "回收站条目 %s 指向工作区之外的路径：未恢复任何内容。"), entry.ID))
				return
			}
			if _, err := os.Lstat(it.From); err == nil {
				conflicts = append(conflicts, it.From)
			}
		}
		if len(conflicts) > 0 {
			a.notice(cmd, fmt.Sprintf(tr("Nothing was restored: %s already exist(s) again. Move or rename them first.",
				"未恢复任何内容：%s 已重新存在。请先移动或重命名。"), strings.Join(conflicts, ", ")))
			return
		}
		var restored []string
		for _, it := range entry.Items {
			src := filepath.Join(entryDir, it.To)
			if err := os.MkdirAll(filepath.Dir(it.From), 0o755); err != nil {
				a.notice(cmd, tr("Could not restore the files: ", "无法恢复文件：")+err.Error())
				return
			}
			if err := os.Rename(src, it.From); err != nil {
				a.notice(cmd, fmt.Sprintf(tr("Restored %d item(s), then could not restore %s: %v. The rest stays in .yy/trash/%s.",
					"已恢复 %d 项，但无法恢复 %s：%v。其余内容仍保留在 .yy/trash/%s。"),
					len(restored), it.From, err, entry.ID))
				return
			}
			restored = append(restored, filepath.ToSlash(it.To))
		}
		_ = os.RemoveAll(entryDir)
		a.notice(cmd, fmt.Sprintf(tr("Restored %d item(s) from .yy/trash/%s: %s", "已恢复 %d 项（来自 .yy/trash/%s）：%s"),
			len(restored), entry.ID, strings.Join(restored, ", ")))
	case "empty":
		if c.busy || a.busy.Peek() {
			a.notice(cmd, tr("Stop the run first: /trash empties the trash between turns.",
				"请先停止正在运行的任务：/trash 只能在两轮之间清空回收站。"))
			return
		}
		entries := readTrashEntries(root)
		if len(entries) == 0 {
			a.notice(cmd, tr("Trash is empty.", "回收站为空。"))
			return
		}
		n := 0
		for _, e := range entries {
			n += len(e.Items)
		}
		if err := os.RemoveAll(trashRoot(root)); err != nil {
			a.notice(cmd, tr("Could not empty the trash: ", "无法清空回收站：")+err.Error())
			return
		}
		a.notice(cmd, fmt.Sprintf(tr("Emptied the trash: %d item(s) removed for good.", "已清空回收站：%d 项被永久删除。"), n))
	default:
		a.notice(cmd, tr("Usage: /trash [list|restore <id|latest>|empty]", "用法：/trash [list|restore <编号|latest>|empty]"))
	}
}
