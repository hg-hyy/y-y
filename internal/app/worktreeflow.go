// Worktree flow: merging a chat's worktree branch back into its base in the
// project folder, and discarding the worktree. Both run only from the
// interface (never as model tools), take the project folder's workspace
// lock, ask for confirmation first, and leave a line in the audit trail.
// A conflicting merge is aborted so the project folder is left as it was.
package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/workspacelock"
)

// The two confirmations the worktree flow dialog asks.
const (
	wtFlowNone = iota
	wtFlowMerge
	wtFlowDiscard
)

// wtFlow is what the worktree confirm dialog is about: merging branch into
// target, or discarding the worktree at dir on branch.
type wtFlow struct {
	kind   int
	branch string
	target string
	dir    string
}

// mergeTargetLabel names the merge action of the diff panel: the base
// branch the worktree started from, or the project's current branch when it
// started from HEAD or a revision.
func mergeTargetLabel(c *conversation) string {
	if c == nil {
		return tr("Merge into the project branch", "合并到项目当前分支")
	}
	base := baseOrHEAD(c.worktreeBase)
	if base == "HEAD" {
		return tr("Merge into the project branch", "合并到项目当前分支")
	}
	return tr("Merge into ", "合并到 ") + base
}

// mergePrecheck validates c and the project folder before asking to merge:
// the chat has its own valid worktree, the project is a git repository on a
// branch, and neither the worktree nor the project folder has uncommitted
// changes. It returns the project root and the branch merged into.
func (a *app) mergePrecheck(c *conversation) (mainRoot, target string, err error) {
	if c == nil || c.worktree == "" || c.worktreeBranch == "" {
		return "", "", fmt.Errorf("%s", tr("This chat has no worktree to merge.", "当前聊天没有可合并的工作树。"))
	}
	if c.side {
		return "", "", fmt.Errorf("%s", tr("A side chat is read-only and cannot merge a worktree.", "侧栏对话是只读的，不能合并工作树。"))
	}
	if c.busy {
		return "", "", fmt.Errorf("%s", tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
	}
	if !validWorktreeDir(c.sid, c.worktree) {
		return "", "", fmt.Errorf("%s", tr("The chat's worktree folder is not valid; it was ignored.", "当前聊天的工作树目录无效，已忽略。"))
	}
	mainRoot = a.gitRootOf(c)
	if mainRoot == "" {
		return "", "", fmt.Errorf("%s", tr("The project folder is not a git repository.", "项目目录不是 git 仓库。"))
	}
	target, err = a.mergeTarget(c, mainRoot)
	if err != nil {
		return "", "", err
	}
	if err := mergeDirtyCheck(c, mainRoot); err != nil {
		return "", "", err
	}
	return mainRoot, target, nil
}

// mergeTarget picks the branch the merge goes into: the base branch the
// worktree started from when that is a local branch (and the project folder
// is on it), otherwise the branch the project folder is on now.
func (a *app) mergeTarget(c *conversation, mainRoot string) (string, error) {
	out, err := runGit(mainRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%s", tr("Could not read the project folder's branch: ", "无法读取主工作区的分支：")+out)
	}
	cur := strings.TrimSpace(out)
	if cur == "" || cur == "HEAD" {
		return "", fmt.Errorf("%s", tr("The project folder is on a detached HEAD: check out the branch to merge into first.", "主工作区当前处于游离 HEAD：请先切到要合并到的分支。"))
	}
	base := strings.TrimSpace(c.worktreeBase)
	if base != "" && base != "HEAD" && validWorktreeBranch(base) && worktreeBranchExists(mainRoot, base) {
		if base != cur {
			return "", fmt.Errorf("%s", fmt.Sprintf(tr("The project folder is on branch %s, not %s: check out %s first, then merge.",
				"主工作区当前在分支 %s 上，而不是 %s：请先切到 %s 再合并。"), cur, base, base))
		}
		return base, nil
	}
	return cur, nil
}

// mergeDirtyCheck refuses while the worktree or the project folder has
// uncommitted changes, or when git cannot tell.
func mergeDirtyCheck(c *conversation, mainRoot string) error {
	if d := worktreeDirty(c.worktree); d != 0 {
		if d < 0 {
			return fmt.Errorf("%s", tr("Could not check the worktree for uncommitted changes (git failed).", "无法检查工作树是否有未提交的改动（git 出错）。"))
		}
		return fmt.Errorf("%s", fmt.Sprintf(tr("The worktree has %d uncommitted change(s): commit or discard them before merging.",
			"工作树里有 %d 项未提交的改动：请先提交或丢弃再合并。"), d))
	}
	if d := worktreeDirty(mainRoot); d != 0 {
		if d < 0 {
			return fmt.Errorf("%s", tr("Could not check the project folder for uncommitted changes (git failed).", "无法检查主工作区是否有未提交的改动（git 出错）。"))
		}
		return fmt.Errorf("%s", fmt.Sprintf(tr("The project folder has %d uncommitted change(s): commit or stash them before merging.",
			"主工作区里有 %d 项未提交的改动：请先提交或暂存再合并。"), d))
	}
	return nil
}

// mergeWorktree merges the chat's worktree branch into its target branch in
// the project folder. It holds the project folder's workspace lock, refuses
// while either folder has uncommitted changes, stops and aborts the merge
// when git leaves a conflict, and records the merge in the audit log with
// the branch and the target only.
func (a *app) mergeWorktree(c *conversation) error {
	mainRoot, target, err := a.mergePrecheck(c)
	if err != nil {
		return err
	}
	lock, err := workspacelock.Acquire(mainRoot)
	if err != nil {
		return fmt.Errorf("%s", fmt.Sprintf(tr("Another chat is running in the project folder (%s): wait for it to finish, then merge again.",
			"另一个聊天正在项目目录里运行（%s）：请等它结束再合并。"), mainRoot))
	}
	defer func() { _ = lock.Release() }()
	// Check again under the lock: a run may have changed files before the
	// lock was ours.
	if err := mergeDirtyCheck(c, mainRoot); err != nil {
		return err
	}
	if !worktreeBranchExists(mainRoot, c.worktreeBranch) {
		return fmt.Errorf("%s", fmt.Sprintf(tr("The worktree branch %s no longer exists.", "工作树分支 %s 已不存在。"), c.worktreeBranch))
	}
	if out, err := runGit(mainRoot, "merge", "--no-ff", "--no-edit", c.worktreeBranch); err != nil {
		if _, merr := runGit(mainRoot, "rev-parse", "--verify", "--quiet", "MERGE_HEAD"); merr == nil {
			if _, aerr := runGit(mainRoot, "merge", "--abort"); aerr != nil {
				return fmt.Errorf("%s", fmt.Sprintf(tr("Merging %s into %s failed: %s; putting the project folder back also failed: %s",
					"把 %s 合并到 %s 失败：%s；恢复主工作区也失败：%s"), c.worktreeBranch, target, out, aerr.Error()))
			}
			return fmt.Errorf("%s", fmt.Sprintf(tr("Merging %s into %s failed, so the project folder was put back as it was: %s",
				"把 %s 合并到 %s 失败，已把主工作区恢复原样：%s"), c.worktreeBranch, target, out))
		}
		return fmt.Errorf("%s", fmt.Sprintf(tr("Merging %s into %s failed: %s",
			"把 %s 合并到 %s 失败：%s"), c.worktreeBranch, target, out))
	}
	a.auditCurrent(audit.TypeFile, "worktree", "merge", c.worktreeBranch+" -> "+target)
	a.dropBranchBadges()
	a.refreshDiff()
	return nil
}

// askMergeWorktree checks the merge can go ahead and asks for confirmation
// before mergeWorktree runs.
func (a *app) askMergeWorktree(c *conversation) {
	_, target, err := a.mergePrecheck(c)
	if err != nil {
		a.toast(err.Error())
		return
	}
	d := a.worktreeUI()
	d.flow.Set(wtFlow{kind: wtFlowMerge, branch: c.worktreeBranch, target: target})
	d.flowOpen.Set(true)
}

// discardWorktree force-removes the chat's worktree and the branch yy made
// for it while holding the project folder's workspace lock. The
// confirmation dialog names that this cannot be undone; a stored path that
// is not the chat's own worktree folder is refused by removeWorktree.
func (a *app) discardWorktree(c *conversation) error {
	if c == nil || c.worktree == "" {
		return fmt.Errorf("%s", tr("This chat has no worktree to discard.", "当前聊天没有可丢弃的工作树。"))
	}
	if c.busy {
		return fmt.Errorf("%s", tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
	}
	if !validWorktreeDir(c.sid, c.worktree) {
		if err := a.removeWorktree(c); err != nil {
			a.persistMeta(c)
			return err
		}
		a.persistMeta(c)
		return nil
	}
	mainRoot := a.gitRootOf(c)
	if mainRoot != "" {
		lock, err := workspacelock.Acquire(mainRoot)
		if err != nil {
			return fmt.Errorf("%s", fmt.Sprintf(tr("Another chat is running in the project folder (%s): wait for it to finish, then discard again.",
				"另一个聊天正在项目目录里运行（%s）：请等它结束再丢弃。"), mainRoot))
		}
		defer func() { _ = lock.Release() }()
	}
	branch := c.worktreeBranch
	if err := a.removeWorktree(c); err != nil {
		a.persistMeta(c)
		return err
	}
	a.persistMeta(c)
	a.followProject()
	a.auditCurrent(audit.TypeFile, "worktree", "discard", branch)
	a.refreshDiff()
	return nil
}

// askDiscardWorktree asks for confirmation before the chat's worktree and
// branch are discarded.
func (a *app) askDiscardWorktree(c *conversation) {
	if c == nil || c.worktree == "" {
		a.toast(tr("This chat has no worktree to discard.", "当前聊天没有可丢弃的工作树。"))
		return
	}
	if c.busy {
		a.toast(tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
		return
	}
	d := a.worktreeUI()
	d.flow.Set(wtFlow{kind: wtFlowDiscard, branch: c.worktreeBranch, dir: c.worktree})
	d.flowOpen.Set(true)
}

// worktreeFlowDialog is the confirmation of a worktree merge or discard; it
// is mounted beside the worktree dialog.
func (a *app) worktreeFlowDialog() {
	d := a.worktreeUI()
	ui.Dialog(d.flowOpen, func(panel ui.Element) {
		panel.Style(s.Width(440), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(func() string {
			if d.flow.Get().kind == wtFlowDiscard {
				return tr("Discard the worktree?", "丢弃工作树？")
			}
			return tr("Merge the worktree branch?", "合并工作树分支？")
		}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string {
			f := d.flow.Get()
			if f.kind == wtFlowDiscard {
				return fmt.Sprintf(tr("Remove the worktree %s and delete branch %s. Committed and uncommitted changes in it are lost and cannot be undone.",
					"将移除工作树 %s 并删除分支 %s。其中已提交与未提交的改动都会丢失，无法恢复。"), f.dir, f.branch)
			}
			return fmt.Sprintf(tr("Merge %s into %s in the project folder. Files in the project folder will change; a conflict stops the merge and puts the project folder back as it was.",
				"将把 %s 合并到 %s（在主项目目录进行）。主工作区文件会被改动；若发生冲突会中止合并并把主工作区恢复原样。"), f.branch, f.target)
		}).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(4))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() { d.flowOpen.Set(false) })
			ui.PrimaryButton(func() string {
				if d.flow.Get().kind == wtFlowDiscard {
					return tr("Discard worktree", "丢弃工作树")
				}
				return tr("Merge", "合并")
			}).OnClick(func() {
				f := d.flow.Peek()
				d.flowOpen.Set(false)
				a.runWorktreeFlow(f)
			})
		})
	})
}

// runWorktreeFlow runs the confirmed merge or discard and says how it went.
func (a *app) runWorktreeFlow(f wtFlow) {
	c := a.cur
	if c == nil {
		return
	}
	switch f.kind {
	case wtFlowMerge:
		if err := a.mergeWorktree(c); err != nil {
			a.toast(err.Error())
			return
		}
		a.toast(fmt.Sprintf(tr("Merged %s into %s.", "已将 %s 合并到 %s。"), f.branch, f.target))
	case wtFlowDiscard:
		if err := a.discardWorktree(c); err != nil {
			a.toast(err.Error())
			return
		}
		d := a.worktreeUI()
		if d.open.Peek() {
			d.note.Set("")
			a.refreshWorktreeDialog()
		}
		a.toast(fmt.Sprintf(tr("Discarded the worktree (branch %s).", "已丢弃工作树（分支 %s）。"), f.branch))
	}
}
