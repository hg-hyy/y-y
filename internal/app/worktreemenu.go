// The worktree picker at the composer: a new chat can start in the project
// folder (Local) or in a new git worktree on a branch from a chosen base.
// Picking a base fills in an auto-named branch that can still be edited
// above the field; the worktree is created when the first message is sent,
// so a chat that is never sent leaves nothing behind. A chat that already
// works in a worktree shows its branch and the way to remove it.
package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// pendingWorktree is a worktree a chat will create when its first message
// is sent: the base branch to start from and the branch name to create
// (auto-named from the base, editable before sending). It lives in memory
// only.
type pendingWorktree struct {
	base   string
	branch *ui.Signal[string]
}

// wtPendSig mirrors the pending worktree of the chat on show, so the bar
// above the composer and the picker's label follow it.
func (a *app) wtPendSig() *ui.Signal[*pendingWorktree] {
	if a.wtPend == nil {
		a.wtPend = ui.NewSignal[*pendingWorktree](nil)
	}
	return a.wtPend
}

// wtGenSig counts worktree changes so the picker's label redraws.
func (a *app) wtGenSig() *ui.Signal[int] {
	if a.wtGen == nil {
		a.wtGen = ui.NewSignal(0)
	}
	return a.wtGen
}

// bumpWorktreeUI tells the composer the chat's worktree changed, and drops
// the header's branch badges so they are read again. The handover card follows
// as well: its file lives in the chat's working folder, which the worktree
// change may have moved.
func (a *app) bumpWorktreeUI() {
	g := a.wtGenSig()
	g.Set(g.Peek() + 1)
	a.dropBranchBadges()
	// The handover card is read off the window's thread: opening a chat
	// must not wait for handover.md in its folder.
	a.requestHandoverCard()
}

// syncWorktreePending publishes the current chat's pending worktree.
func (a *app) syncWorktreePending() {
	var pw *pendingWorktree
	if c := a.cur; c != nil && c.worktree == "" {
		pw = c.pendingWorktree
	}
	a.wtPendSig().Set(pw)
	a.bumpWorktreeUI()
	// Warm the git facts the composer's worktree picker menu reads, off the
	// window's thread: opening a chat must not make the first click on the
	// picker wait for git.
	a.prefetchDiffGitFacts()
}

// pickWorktreeBase chooses base as the base of a new worktree for c: the
// branch name is filled in from the base and can still be edited in the
// bar above the composer before the first message is sent.
func (a *app) pickWorktreeBase(c *conversation, base string) {
	if c == nil || c.worktree != "" || c.busy {
		return
	}
	// The repository folder and its branches come from the cached git facts
	// the composer's picker warmed; picking a base must not start git on the
	// window's thread.
	root := ""
	var bases []string
	if folder, _ := a.diffGitFolderOf(c); folder != "" {
		if facts, ok := a.cachedDiffGitFacts(folder); ok {
			root, bases = facts.root, facts.bases
		}
	}
	name := autoWorktreeBranchKnown(root, baseOrHEAD(base), bases)
	c.pendingWorktree = &pendingWorktree{base: base, branch: ui.NewSignal(name)}
	a.syncWorktreePending()
}

// useLocalWorkspace drops a pending worktree: the chat works in its
// project folder (or the default workspace) as before.
func (a *app) useLocalWorkspace(c *conversation) {
	if c != nil {
		c.pendingWorktree = nil
	}
	a.syncWorktreePending()
}

// createPendingWorktree starts making the worktree a chat picked at the
// composer, off the window's thread, when its first message is sent. done
// runs on the window's thread with the failure sentence ("" on success); on
// failure the pending choice stays so the person can change the base or the
// branch name and send again.
func (a *app) createPendingWorktree(c *conversation, done func(errText string)) {
	pw := c.pendingWorktree
	if pw == nil || c.worktree != "" {
		if done != nil {
			done("")
		}
		return
	}
	if c.wtBusy {
		if done != nil {
			done(worktreeBusyText())
		}
		return
	}
	branch := ""
	if pw.branch != nil {
		branch = strings.TrimSpace(pw.branch.Peek())
	}
	if err := worktreeCreateRefusal(a, c); err != nil {
		if done != nil {
			done(err.Error())
		}
		return
	}
	base := pw.base
	a.startWorktreeCreate(c, branch, base, func(res worktreeCreateResult) {
		if res.errText != "" {
			if done != nil {
				done(res.errText)
			}
			return
		}
		c.pendingWorktree = nil
		a.syncWorktreePending()
		if done != nil {
			done("")
		}
	})
}

// worktreeMenu is the composer's picker of where the chat works: the
// project folder (Local) or a new git worktree on a branch from a chosen
// base. A chat that already has a worktree shows its branch and the way
// to remove it.
func (a *app) worktreeMenu() {
	ui.ButtonBase().Label(tr("Worktree", "工作树")).PopoverMenuButton(func(m *ui.Menu) {
		a.worktreeMenuItems(m)
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.Start}}).Style(s.Padding(4, 7), s.Gap(5), s.Radius(8), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(kit.ForkIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if a.worktreeActive() {
					return fgAccent
				}
				return fgMuted
			}))
			ui.Show(func() bool { return !a.composerCompact() }, func() {
				ui.Text(func() string { return a.worktreeMenuLabel() }).
					Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxWidth(160), s.MaxLines(1))
			}, nil)
			ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
		})
}

// worktreeMenuItems fills the composer's worktree menu. It runs on the
// window's thread when the menu opens, so it reads the cached git facts and
// never starts git: with no facts cached yet it offers the local workspace,
// lists a disabled checking note and asks for the facts in the background
// for the next open.
func (a *app) worktreeMenuItems(m *ui.Menu) {
	c := a.cur
	if c == nil {
		return
	}
	local := m.Item(tr("Local workspace", "本地工作区")).
		Radio(c.worktree == "" && c.pendingWorktree == nil)
	if c.worktree != "" {
		local.Disabled(true).Subtitle(tr("Remove the worktree first", "请先移除工作树"))
	} else {
		local.OnClick(func() { a.useLocalWorkspace(c) })
	}
	if c.worktree != "" {
		m.Separator()
		m.Item(tr("Worktree · ", "工作树 · ") + c.worktreeBranch).Disabled(true).
			Subtitle(tr("base ", "基线 ") + baseOrHEAD(c.worktreeBase))
		m.Item(tr("Remove worktree…", "移除工作树…")).OnClick(func() { a.openWorktreeDialog() })
		return
	}
	m.Separator()
	folder, _ := a.diffGitFolderOf(c)
	facts, ok := a.cachedDiffGitFacts(folder)
	if !ok {
		a.prefetchDiffGitFacts()
		m.Item(tr("New worktree…", "新建工作树…")).Disabled(true).
			Subtitle(tr("Checking git…", "正在检查 git…"))
		return
	}
	if time.Since(facts.at) >= diffGitFactsCacheTTL {
		// Show what is known at once; the branches refresh for the next open.
		a.prefetchDiffGitFacts()
	}
	if !facts.repo || facts.root == "" {
		m.Item(tr("New worktree…", "新建工作树…")).Disabled(true).
			Subtitle(tr("Needs a git project", "需要 git 项目"))
		return
	}
	if len(facts.bases) == 0 {
		m.Item(tr("New worktree…", "新建工作树…")).OnClick(func() { a.pickWorktreeBase(c, "HEAD") })
		return
	}
	m.Submenu(tr("New worktree…", "新建工作树…"), func(sm *ui.Menu) {
		for _, b := range facts.bases {
			base := b
			sm.Item(base).Checked(c.pendingWorktree != nil && c.pendingWorktree.base == base).
				OnClick(func() { a.pickWorktreeBase(c, base) })
		}
	})
}

// worktreeMenuLabel is what the picker shows: Local, or Worktree · branch
// once a worktree is picked or created.
func (a *app) worktreeMenuLabel() string {
	a.wtPendSig().Get()
	a.wtGenSig().Get()
	c := a.cur
	if c == nil {
		return tr("Local", "本地")
	}
	if c.worktree != "" {
		return tr("Worktree", "工作树") + " · " + c.worktreeBranch
	}
	if c.pendingWorktree != nil && c.pendingWorktree.branch != nil {
		if name := strings.TrimSpace(c.pendingWorktree.branch.Peek()); name != "" {
			return tr("Worktree", "工作树") + " · " + name
		}
		return tr("Worktree", "工作树")
	}
	return tr("Local", "本地")
}

// worktreeActive reports whether the chat on show is in a worktree or has
// one pending, for the picker's accent color.
func (a *app) worktreeActive() bool {
	a.wtPendSig().Get()
	a.wtGenSig().Get()
	c := a.cur
	return c != nil && (c.worktree != "" || c.pendingWorktree != nil)
}

// worktreePendingBar sits inside the composer field above the text while a
// new worktree is picked: the base, the editable branch name and the way
// back to Local.
func (a *app) worktreePendingBar() {
	ui.Show(func() bool {
		p := a.wtPendSig().Get()
		c := a.cur
		return p != nil && c != nil && c.worktree == "" && c.pendingWorktree == p
	}, func() {
		c := a.cur
		if c == nil || c.pendingWorktree == nil {
			return
		}
		pw := c.pendingWorktree
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 4)).Children(func() {
			ui.Icon(kit.ForkIcon).Style(s.FontSize(13), s.TextColor(fgAccent))
			ui.Text(tr("New worktree · base ", "新建工作树 · 基线 ")+baseOrHEAD(pw.base)).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.NoShrink(true), s.MaxLines(1))
			input := ui.TextInput(pw.branch).Placeholder("yy/branch-xxxxxxxx")
			input.Style(s.Height(28), s.Padding(2, 8), s.Radius(8), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12), s.TextColor(fgText),
				s.Grow(1), s.MinWidth(0))
			a.ghostButton(tr("Cancel", "取消"), kit.CloseIcon, func() { a.useLocalWorkspace(c) }, nil, false)
		})
	}, nil)
}
