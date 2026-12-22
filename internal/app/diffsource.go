// The Diff tab's source: the chat's own changes (the default) or a
// read-only git diff of the chat's working folder (unstaged, staged,
// against HEAD, against a branch, or a worktree against its base), picked
// from the button in the panel's header. The choice lives in memory only
// and goes back to the chat's changes when another chat opens.
package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// diffGitSig is the source picked for the Diff tab; nil until first used,
// so a test app built without newApp still works.
func (a *app) diffGitSig() *ui.Signal[gitDiffSelection] {
	if a.diffGit == nil {
		a.diffGit = ui.NewSignal(gitDiffSelection{})
	}
	return a.diffGit
}

// diffNoteSig says why a git source has nothing to show (empty when it
// has something or for the chat's own changes).
func (a *app) diffNoteSig() *ui.Signal[string] {
	if a.diffNote == nil {
		a.diffNote = ui.NewSignal("")
	}
	return a.diffNote
}

// resetDiffSource puts the Diff tab back on the chat's own changes and
// drops the view state kept for the chat that was on show.
func (a *app) resetDiffSource() {
	a.diffGitSig().Set(gitDiffSelection{})
	a.diffNoteSig().Set("")
	a.resetDiffView()
}

// setDiffSource picks the Diff tab's source and reads its changes again.
func (a *app) setDiffSource(sel gitDiffSelection) {
	a.diffGitSig().Set(sel)
	a.refreshDiff()
}

// diffWorkDir is the folder a git source reads in: the chat's worktree
// when it works in one, otherwise its project's git root (empty when the
// chat has no project or the project is not a git repository).
func (a *app) diffWorkDir() string {
	c := a.cur
	if c == nil {
		return ""
	}
	if c.worktree != "" && (c.side || validWorktreeDir(c.sid, c.worktree)) {
		return c.worktree
	}
	return a.gitRootOf(c)
}

// gitDiffDirBase is the folder and the worktree base loadGitDiffChanges
// reads for sel. The worktree source runs inside the chat's worktree
// against the base it started from; every other git source runs in the
// chat's working folder and takes no base.
func (a *app) gitDiffDirBase(sel gitDiffSelection) (dir, base string) {
	c := a.cur
	if c == nil {
		return "", ""
	}
	if sel.src == srcWorktreeBase {
		if c.worktree == "" || !(c.side || validWorktreeDir(c.sid, c.worktree)) {
			return "", ""
		}
		return c.worktree, baseOrHEAD(c.worktreeBase)
	}
	if c.worktree != "" && (c.side || validWorktreeDir(c.sid, c.worktree)) {
		return c.worktree, ""
	}
	return a.gitRootOf(c), ""
}

// diffSourceName is what the source button and the menu call sel.
func (a *app) diffSourceName(sel gitDiffSelection) string {
	switch sel.src {
	case srcUnstaged:
		return tr("Unstaged", "未暂存")
	case srcStaged:
		return tr("Staged", "已暂存")
	case srcHead:
		return tr("Against HEAD", "对 HEAD")
	case srcRef:
		return tr("Against ", "对 ") + sel.ref
	case srcWorktreeBase:
		base := "HEAD"
		if c := a.cur; c != nil {
			base = baseOrHEAD(c.worktreeBase)
		}
		return tr("Worktree vs ", "工作树 vs ") + base
	}
	return tr("This chat", "本次聊天")
}

// diffSourceLabel is the source button's label; it reads the source signal
// so the button redraws when the source changes.
func (a *app) diffSourceLabel() string {
	return a.diffSourceName(a.diffGitSig().Get())
}

// diffSourceButton sits beside the Diff tab's title and opens the menu of
// sources: the chat's own changes always, then the git sources the chat's
// working folder offers. A folder that is not a git repository lists only
// the chat's changes.
func (a *app) diffSourceButton() {
	ui.ButtonBase().Label(tr("Diff source", "改动来源")).
		PopoverMenuButton(func(m *ui.Menu) { a.diffSourceMenu(m) },
			ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.Start}}).
		Style(s.Padding(2, 6), s.Gap(4), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(func() string { return a.diffSourceLabel() }).
				Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
		})
}

// diffSourceMenu fills the source menu for the chat on show.
func (a *app) diffSourceMenu(m *ui.Menu) {
	sel := a.diffGitSig().Peek()
	m.Item(tr("This chat", "本次聊天")).Radio(sel.src == srcChat).
		OnClick(func() { a.setDiffSource(gitDiffSelection{}) })
	root := a.diffWorkDir()
	if root == "" || !isGitWorkTree(root) {
		return
	}
	m.Separator()
	m.Item(tr("Unstaged", "未暂存")).Radio(sel.src == srcUnstaged).
		OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcUnstaged}) })
	m.Item(tr("Staged", "已暂存")).Radio(sel.src == srcStaged).
		OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcStaged}) })
	m.Item(tr("Against HEAD", "对 HEAD")).Radio(sel.src == srcHead).
		OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcHead}) })
	bases := worktreeBases(root)
	if len(bases) == 0 {
		m.Item(tr("Against branch…", "对分支…")).Disabled(true).
			Subtitle(tr("No branches yet", "还没有分支"))
	} else {
		m.Submenu(tr("Against branch…", "对分支…"), func(sm *ui.Menu) {
			for _, b := range bases {
				base := b
				sm.Item(base).Checked(sel.src == srcRef && sel.ref == base).
					OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcRef, ref: base}) })
			}
		})
	}
	c := a.cur
	if c != nil && c.worktree != "" && (c.side || validWorktreeDir(c.sid, c.worktree)) {
		m.Item(tr("Worktree vs ", "工作树 vs ") + baseOrHEAD(c.worktreeBase)).
			Radio(sel.src == srcWorktreeBase).
			OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcWorktreeBase}) })
	}
}

// diffEmptyText is the Diff tab's empty state: why the chosen git source
// has nothing to show, or that the source has no changes.
func (a *app) diffEmptyText() string {
	if note := a.diffNoteSig().Get(); note != "" {
		return note
	}
	if a.diffGitSig().Get().src == srcChat {
		return tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")
	}
	return tr("No changes to show for this source.", "该来源没有改动。")
}

// diffSourceScope is the range the detail header names before the file
// path: empty for the chat's own changes, the source or the two ends of
// the comparison for a git source.
func (a *app) diffSourceScope() string {
	sel := a.diffGitSig().Peek()
	switch sel.src {
	case srcUnstaged:
		return tr("Unstaged", "未暂存")
	case srcStaged:
		return tr("Staged", "已暂存")
	case srcHead:
		return "HEAD"
	case srcRef:
		return sel.ref + "...HEAD"
	case srcWorktreeBase:
		base := "HEAD"
		if c := a.cur; c != nil {
			base = baseOrHEAD(c.worktreeBase)
		}
		return base + "...HEAD"
	}
	return ""
}

// diffSummaryText is the line above the changed files: how many files the
// source changed and the lines added and deleted over all of them; binary
// and unreadable entries are counted as files but add no lines.
func diffSummaryText(list []diffChange) string {
	add, del := 0, 0
	for _, c := range list {
		if c.Err != "" {
			continue
		}
		add += c.Add
		del += c.Del
	}
	return fmt.Sprintf(tr("%d files, +%d -%d", "%d 个文件，+%d -%d"), len(list), add, del)
}
