// The chat header's branch badge: a read-only pill showing the branch of
// the chat's worktree, or the current branch of its git project. Its
// tooltip names the worktree path and base; a click copies the branch name.
// The badge is cached per chat and read again after a turn ends or the
// chat's worktree changes, so a plain git project asks git at most once per
// turn.
package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// branchBadge is what the chat header shows about the branch the chat's
// files live on. An empty Text means no badge (no project, or not a git
// repository).
type branchBadge struct {
	Text string
	Tip  string
	Copy string
}

// gitBranchQuery reads the branch checked out in a git work tree. A test
// replaces it to count calls or to simulate a git failure.
var gitBranchQuery = func(root string) (string, error) {
	out, err := runGit(root, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%s", out)
	}
	name := strings.TrimSpace(out)
	if name == "" {
		return "", fmt.Errorf("git printed no branch name")
	}
	return name, nil
}

// branchBadgeSig is the revision of the badge cache: reading it makes the
// header redraw when a badge is dropped.
func (a *app) branchBadgeSig() *ui.Signal[int] {
	return a.worktreeUI().badgeRev
}

// dropBranchBadges forgets every cached badge and redraws the header.
func (a *app) dropBranchBadges() {
	d := a.worktreeUI()
	if len(d.badges) == 0 {
		return
	}
	d.badges = map[int]branchBadge{}
	d.badgeRev.Set(d.badgeRev.Peek() + 1)
}

// dropBranchBadge forgets the badge of one chat, when its turn ends.
func (a *app) dropBranchBadge(c *conversation) {
	if c == nil {
		return
	}
	d := a.worktreeUI()
	if _, ok := d.badges[c.id]; !ok {
		return
	}
	delete(d.badges, c.id)
	d.badgeRev.Set(d.badgeRev.Peek() + 1)
}

// branchBadge is the badge of the chat on show, following the active chat,
// the worktree changes and the badge revision.
func (a *app) branchBadge() branchBadge {
	_ = a.active.Get()
	_ = a.wtGenSig().Get()
	_ = a.branchBadgeSig().Get()
	return a.branchBadgeOf(a.cur)
}

// branchBadgeOf returns the cached badge of c, reading it once when it is
// not cached yet.
func (a *app) branchBadgeOf(c *conversation) branchBadge {
	if c == nil {
		return branchBadge{}
	}
	d := a.worktreeUI()
	if b, ok := d.badges[c.id]; ok {
		return b
	}
	b := a.readBranchBadge(c)
	d.badges[c.id] = b
	return b
}

// readBranchBadge reads the badge of c: the branch of its worktree, or the
// current branch of its git project ("unknown" when git fails; no badge
// outside a git repository).
func (a *app) readBranchBadge(c *conversation) branchBadge {
	if c.worktree != "" && (c.side || validWorktreeDir(c.sid, c.worktree)) {
		branch := c.worktreeBranch
		if branch == "" {
			branch = tr("worktree", "工作树")
		}
		return branchBadge{
			Text: branch,
			Tip: fmt.Sprintf(tr("Worktree %s · base %s · click to copy the branch name",
				"工作树 %s · 基线 %s · 点击复制分支名"), c.worktree, baseOrHEAD(c.worktreeBase)),
			Copy: c.worktreeBranch,
		}
	}
	root := a.gitRootOf(c)
	if root == "" {
		return branchBadge{}
	}
	name, err := gitBranchQuery(root)
	if err != nil || strings.TrimSpace(name) == "" {
		return branchBadge{
			Text: tr("unknown", "未知"),
			Tip:  tr("Could not read the current branch (git failed).", "无法读取当前分支（git 出错）。"),
		}
	}
	name = strings.TrimSpace(name)
	if name == "HEAD" {
		return branchBadge{
			Text: tr("detached HEAD", "游离 HEAD"),
			Tip:  tr("The project folder is on a detached HEAD.", "项目目录当前处于游离 HEAD。"),
			Copy: "HEAD",
		}
	}
	return branchBadge{
		Text: name,
		Tip:  tr("Project branch · click to copy", "项目分支 · 点击复制"),
		Copy: name,
	}
}

// branchBadgeView is the badge in the chat header: nothing outside a git
// project, a quiet pill otherwise; clicking it copies the branch name.
func (a *app) branchBadgeView() {
	ui.Show(func() bool { return a.branchBadge().Text != "" }, func() {
		ui.ButtonBase().
			Label(func() string { return a.branchBadge().Text }).
			Tooltip(func() string { return a.branchBadge().Tip }).
			OnClick(func() { a.copyBranchBadge() }).
			Style(s.Padding(2, 7), s.Gap(4), s.Radius(999), s.Background(bgField),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(kit.ForkIcon).Style(s.FontSize(11), s.TextColor(fgMuted))
				ui.Text(func() string { return a.branchBadge().Text }).
					Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1), s.MaxWidth(180))
			})
	}, nil)
}

// copyBranchBadge copies the branch the badge names and says so.
func (a *app) copyBranchBadge() {
	b := a.branchBadge()
	if b.Copy == "" {
		return
	}
	if a.c != nil {
		a.c.WriteClipboard(b.Copy)
	}
	a.toast(tr("Copied the branch name: ", "已复制分支名：") + b.Copy)
}
