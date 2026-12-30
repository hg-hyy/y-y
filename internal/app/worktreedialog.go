// The worktree dialog: the visible entry (the explorer's toolbar button) to
// the same git worktree actions as /worktree: create one on a new branch
// from HEAD or a named base, see what the chat's worktree holds and remove it
// (refused while unmerged commits or uncommitted changes would be lost,
// unless forced), and see every worktree on this machine.
package app

import (
	"fmt"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wtRow is one line of the machine-wide worktree list in the dialog.
type wtRow struct {
	key  string
	text string
}

// wtDialog is the worktree dialog's state, the confirmation of a merge or
// discard, and the chat header's branch badge cache. Its zero value works;
// the signals are made on first use.
type wtDialog struct {
	once   sync.Once
	open   *ui.Signal[bool]
	branch *ui.Signal[string]
	base   *ui.Signal[string]
	note   *ui.Signal[string]
	state  *ui.Signal[string]
	risky  *ui.Signal[bool]
	rows   *ui.Signal[[]wtRow]
	// flowOpen shows the merge/discard confirmation; flow says which.
	flowOpen *ui.Signal[bool]
	flow     *ui.Signal[wtFlow]
	// cleanOpen shows the cleanup confirmation; cleanAll picks the scope
	// (all worktrees instead of older than 7 days); cleanRows lists what
	// would be removed or skipped; cleanRemove counts what confirm removes.
	cleanOpen   *ui.Signal[bool]
	cleanAll    *ui.Signal[bool]
	cleanRows   *ui.Signal[[]wtRow]
	cleanRemove *ui.Signal[int]
	// badges caches the chat header's branch badge per chat id; badgeRev
	// redraws the header when a badge changes. A badge whose git read
	// started in badgeBusy lands only while badgeEpoch and the chat's
	// badgeGen are unchanged: dropping one chat's badge bumps its gen,
	// dropping all of them bumps the epoch.
	badges     map[int]branchBadge
	badgeRev   *ui.Signal[int]
	badgeGen   map[int]int
	badgeBusy  map[int]badgeLoad
	badgeEpoch int
	// diff is the Diff tab's view state beyond the fields on app: the
	// versions compared, the open timelines and the node picked.
	diff *diffViewState
}

// worktreeUI returns the dialog's signals, making them on first use.
func (a *app) worktreeUI() *wtDialog {
	a.wt.once.Do(func() {
		a.wt.open = ui.NewSignal(false)
		a.wt.branch = ui.NewSignal("")
		a.wt.base = ui.NewSignal("")
		a.wt.note = ui.NewSignal("")
		a.wt.state = ui.NewSignal("")
		a.wt.risky = ui.NewSignal(false)
		a.wt.rows = ui.NewSignalFunc[[]wtRow](nil, nil)
		a.wt.flowOpen = ui.NewSignal(false)
		a.wt.flow = ui.NewSignal(wtFlow{})
		a.wt.cleanOpen = ui.NewSignal(false)
		a.wt.cleanAll = ui.NewSignal(false)
		a.wt.cleanRows = ui.NewSignalFunc[[]wtRow](nil, nil)
		a.wt.cleanRemove = ui.NewSignal(0)
		a.wt.badges = map[int]branchBadge{}
		a.wt.badgeRev = ui.NewSignal(0)
		a.wt.badgeGen = map[int]int{}
		a.wt.badgeBusy = map[int]badgeLoad{}
	})
	return &a.wt
}

// openWorktreeDialog opens the worktree dialog for the chat on show and
// loads its state.
func (a *app) openWorktreeDialog() {
	d := a.worktreeUI()
	d.note.Set("")
	a.refreshWorktreeDialog()
	d.open.Set(true)
}

// refreshWorktreeDialog reloads the dialog's state: the chat's worktree and
// what removing it would lose, and every worktree on this machine.
func (a *app) refreshWorktreeDialog() {
	d := a.worktreeUI()
	state, risky := "", false
	if c := a.cur; c != nil && c.worktree != "" {
		unmerged, dirty := a.worktreeRisk(c)
		risky = unmerged > 0 || dirty > 0
		state = fmt.Sprintf(tr("This chat works in %s (branch %s, base %s). %s.",
			"当前聊天的工作树：%s（分支 %s，基线 %s）。%s。"),
			c.worktree, c.worktreeBranch, baseOrHEAD(c.worktreeBase),
			worktreeStateText(c.worktree, c.worktreeBranch, a.gitRootOf(c), unmerged, dirty))
	}
	d.state.Set(state)
	d.risky.Set(risky)
	lines := strings.Split(a.worktreeListText(), "\n")
	rows := make([]wtRow, 0, len(lines))
	for i, line := range lines {
		rows = append(rows, wtRow{key: fmt.Sprintf("%d", i), text: strings.TrimPrefix(line, "- ")})
	}
	d.rows.Set(rows)
}

// wtCreate makes the chat's worktree from the dialog's branch and base
// fields, then refreshes the dialog; a failure stays in the dialog's note.
func (a *app) wtCreate() {
	d := a.worktreeUI()
	branch := strings.TrimSpace(d.branch.Peek())
	base := strings.TrimSpace(d.base.Peek())
	if branch == "" {
		d.note.Set(tr("Enter a branch name first.", "请先填写分支名。"))
		return
	}
	if _, err := a.createWorktree(a.cur, branch, base); err != nil {
		d.note.Set(err.Error())
		return
	}
	d.note.Set("")
	d.branch.Set("")
	d.base.Set("")
	a.refreshWorktreeDialog()
}

// wtRemove removes the chat's worktree from the dialog. Without force an
// unmerged branch or uncommitted changes are refused and the reason is shown.
func (a *app) wtRemove(force bool) {
	d := a.worktreeUI()
	c := a.cur
	if c == nil || c.worktree == "" {
		return
	}
	if c.busy {
		d.note.Set(tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
		return
	}
	// A stored path that is not this chat's worktree folder is refused and
	// forgotten before any risk check runs git in it.
	if !validWorktreeDir(c.sid, c.worktree) {
		if err := a.removeWorktree(c); err != nil {
			a.persistMeta(c)
			d.note.Set(tr("Could not remove the worktree: ", "无法移除工作树：") + err.Error())
		}
		a.refreshWorktreeDialog()
		return
	}
	if !force {
		if msg, blocked := a.worktreeOffBlock(c); blocked {
			d.note.Set(msg)
			d.risky.Set(true)
			return
		}
	}
	if err := a.removeWorktree(c); err != nil {
		a.persistMeta(c)
		d.note.Set(tr("Could not remove the worktree: ", "无法移除工作树：") + err.Error())
		a.refreshWorktreeDialog()
		return
	}
	a.persistMeta(c)
	a.followProject()
	d.note.Set("")
	a.refreshWorktreeDialog()
}

// worktreeDialog shows the worktree dialog: the chat's worktree with remove
// actions, or the create fields when it has none, plus the machine-wide list.
func (a *app) worktreeDialog() {
	d := a.worktreeUI()
	ui.Dialog(d.open, func(panel ui.Element) {
		panel.Style(s.Width(520), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Git worktree", "独立工作树")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(tr("A worktree gives this chat its own folder and branch, so parallel chats do not overwrite each other's files. Merge the branch into its base from the Diff panel's worktree source, or with git yourself.",
			"独立工作树给当前聊天单独的目录与分支，避免并行聊天互相覆盖文件。可在右侧改动面板的「工作树 vs 基线」里合并回基线，或自行用 git 合并分支。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(3))
		ui.Show(func() bool { return d.state.Get() != "" }, func() {
			ui.Text(func() string { return d.state.Get() }).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(4))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button(tr("Remove worktree", "移除工作树")).OnClick(func() { a.wtRemove(false) })
				ui.Show(func() bool { return d.risky.Get() }, func() {
					ui.Button(tr("Force remove (discard)", "强制移除（丢弃）")).OnClick(func() { a.askDiscardWorktree(a.cur) })
				}, nil)
			})
		}, nil)
		ui.Show(func() bool { return d.state.Get() == "" }, func() {
			a.textField(tr("New branch", "新分支名"), d.branch, "feat-x", false)
			a.textField(tr("Base (optional: branch, tag or commit)", "基线（可选：分支、标签或提交）"), d.base, "HEAD", false)
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.PrimaryButton(tr("Create worktree", "创建工作树")).OnClick(a.wtCreate)
			})
		}, nil)
		ui.Text(func() string { return d.note.Get() }).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(4))
		ui.Text(tr("Worktrees on this machine", "本机的工作树")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.For(d.rows, func(r wtRow) string { return r.key }, func(r wtRow) {
				ui.Text(r.text).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(tr("Clean up…", "清理…")).OnClick(a.askCleanupWorktrees)
			ui.Button(tr("Close", "关闭")).OnClick(func() { d.open.Set(false) })
		})
	})
	a.worktreeFlowDialog()
	a.worktreeCleanupDialog()
}
