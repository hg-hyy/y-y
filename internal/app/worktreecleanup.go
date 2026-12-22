// Worktree cleanup: batch-removing old, clean chat worktrees from the
// worktree dialog, and the hint shown once a machine holds many worktrees.
// A worktree is only removed when git says its branch has nothing unmerged
// and its folder has nothing uncommitted, and when its creation time is
// known; everything else is listed with the reason it was skipped.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/session"
	"yy/internal/transcript"
	"yy/internal/workspacelock"
	"yy/internal/yyhome"
)

const (
	// worktreeCleanupDays is the age a worktree must pass to be cleaned up
	// by the default "older than 7 days" scope.
	worktreeCleanupDays = 7
	// worktreeCleanupHintAt is how many worktrees on this machine make the
	// creation success and /worktree list mention cleaning up; it is a
	// hint, never a refusal.
	worktreeCleanupHintAt = 25
)

// wtCandidate is one chat worktree the cleanup dialog lists: the chat it
// belongs to, its folder and branch, how old it is, and why cleanup would
// skip it (empty when it can be removed).
type wtCandidate struct {
	chat       *conversation
	dir        string
	branch     string
	age        time.Duration
	skipReason string
}

// worktreeCreatedAt is when the chat's worktree was made, from the chat's
// meta (CreatedAt). A chat without a signed meta on disk has no known
// creation time and reports the zero time.
func (a *app) worktreeCreatedAt(c *conversation) time.Time {
	if c == nil {
		return time.Time{}
	}
	if c.store != nil {
		if m := c.store.MetaCopy(); !m.CreatedAt.IsZero() {
			return m.CreatedAt
		}
	}
	if c.sid == "" {
		return time.Time{}
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		return time.Time{}
	}
	m, err := session.Read(dir)
	if err != nil {
		return time.Time{}
	}
	return m.CreatedAt
}

// worktreeCandidates lists every chat worktree on this machine with the
// reason cleanup would skip it. A worktree is skipped when its creation
// time is unknown, its chat is running, its stored folder is not the
// chat's own worktree folder, or git reports unmerged commits or
// uncommitted changes (a check git could not answer, -1, counts as risk
// and skips too). With all false, worktrees younger than days days are
// skipped as well; with all true the age is ignored but the risk checks
// still apply.
func (a *app) worktreeCandidates(days int, all bool) []wtCandidate {
	if days <= 0 {
		days = worktreeCleanupDays
	}
	var out []wtCandidate
	for _, c := range a.convs.Peek() {
		if c == nil || c.side || c.worktree == "" {
			continue
		}
		cand := wtCandidate{chat: c, dir: c.worktree, branch: c.worktreeBranch}
		created := a.worktreeCreatedAt(c)
		if created.IsZero() {
			cand.skipReason = tr("creation time unknown", "创建时间未知")
			out = append(out, cand)
			continue
		}
		cand.age = time.Since(created)
		switch {
		case c.busy:
			cand.skipReason = tr("the chat is running", "聊天正在运行")
		case !validWorktreeDir(c.sid, c.worktree):
			cand.skipReason = tr("not this chat's worktree folder", "不是当前聊天的工作树目录")
		default:
			unmerged, dirty := a.worktreeRisk(c)
			if unmerged != 0 || dirty != 0 {
				cand.skipReason = worktreeSkipReason(c.worktree, unmerged, dirty)
			} else if !all && cand.age < time.Duration(days)*24*time.Hour {
				cand.skipReason = fmt.Sprintf(tr("younger than %d day(s)", "创建不足 %d 天"), days)
			}
		}
		out = append(out, cand)
	}
	return out
}

// worktreeSkipReason names what keeps cleanup from removing a worktree:
// unmerged commits, uncommitted changes or a check git could not answer.
func worktreeSkipReason(dir string, unmerged, dirty int) string {
	var parts []string
	if _, err := os.Stat(dir); err != nil {
		parts = append(parts, tr("folder missing", "目录不存在"))
	}
	switch {
	case unmerged < 0:
		parts = append(parts, tr("could not check unmerged commits (git failed)", "无法检查未合并提交（git 出错）"))
	case unmerged > 0:
		parts = append(parts, fmt.Sprintf(tr("%d commit(s) not merged into HEAD", "%d 个提交未合并到 HEAD"), unmerged))
	}
	switch {
	case dirty < 0:
		parts = append(parts, tr("could not check uncommitted changes (git failed)", "无法检查未提交改动（git 出错）"))
	case dirty > 0:
		parts = append(parts, fmt.Sprintf(tr("%d uncommitted change(s)", "%d 项未提交改动"), dirty))
	}
	return strings.Join(parts, tr(", ", "，"))
}

// worktreeAgeText says how long ago a worktree was created.
func worktreeAgeText(age time.Duration) string {
	if age < time.Hour {
		return fmt.Sprintf(tr("%d minutes ago", "%d 分钟前"), int(age/time.Minute))
	}
	days := int(age / (24 * time.Hour))
	if days <= 0 {
		return fmt.Sprintf(tr("%d hours ago", "%d 小时前"), int(age/time.Hour))
	}
	return fmt.Sprintf(tr("%d day(s) ago", "%d 天前"), days)
}

// worktreeCount counts the worktrees on this machine: chat worktrees plus
// folders under ~/.yy/worktrees that no chat owns, the same list the
// worktree dialog shows.
func (a *app) worktreeCount() int {
	seen := map[string]bool{}
	n := 0
	for _, c := range a.convs.Peek() {
		if c == nil || c.side || c.worktree == "" {
			continue
		}
		n++
		seen[filepath.Clean(c.worktree)] = true
	}
	if base, err := yyhome.ResolveDir("worktrees"); err == nil {
		if ents, err := os.ReadDir(base); err == nil {
			for _, e := range ents {
				if !e.IsDir() {
					continue
				}
				if !seen[filepath.Clean(filepath.Join(base, e.Name()))] {
					n++
				}
			}
		}
	}
	return n
}

// worktreeCountHint is the sentence shown once this machine holds
// worktreeCleanupHintAt worktrees or more; empty below that.
func (a *app) worktreeCountHint() string {
	n := a.worktreeCount()
	if n < worktreeCleanupHintAt {
		return ""
	}
	return fmt.Sprintf(tr("There are %d worktrees on this machine; clean up old ones from the worktree dialog.",
		"本机已有 %d 个工作树，可在工作树对话框里清理旧工作树。"), n)
}

// askCleanupWorktrees opens the cleanup dialog with the default "older
// than 7 days" scope, listing what would be removed and what would be
// skipped and why.
func (a *app) askCleanupWorktrees() {
	d := a.worktreeUI()
	d.cleanAll.Set(false)
	a.refreshCleanupDialog()
	d.cleanOpen.Set(true)
}

// refreshCleanupDialog rebuilds the cleanup dialog's rows and the count of
// worktrees the confirm button would remove.
func (a *app) refreshCleanupDialog() {
	d := a.worktreeUI()
	all := d.cleanAll.Peek()
	cands := a.worktreeCandidates(worktreeCleanupDays, all)
	rows := make([]wtRow, 0, len(cands)+1)
	removable := 0
	for i, cand := range cands {
		var text string
		if cand.skipReason != "" {
			text = fmt.Sprintf(tr("Skip %s (branch %s): %s", "跳过 %s（分支 %s）：%s"), cand.dir, cand.branch, cand.skipReason)
		} else {
			removable++
			text = fmt.Sprintf(tr("Remove %s (branch %s), created %s", "将清理 %s（分支 %s），已创建 %s"),
				cand.dir, cand.branch, worktreeAgeText(cand.age))
		}
		rows = append(rows, wtRow{key: fmt.Sprintf("%d", i), text: text})
	}
	if len(rows) == 0 {
		rows = append(rows, wtRow{key: "none", text: tr("No chat worktrees on this machine.", "本机没有聊天的工作树。")})
	}
	d.cleanRows.Set(rows)
	d.cleanRemove.Set(removable)
}

// runCleanupWorktrees removes the candidates the cleanup dialog lists for
// its current scope, one by one through removeWorktree; candidates whose
// state changed since the list was built are skipped again. A failure on
// one candidate is reported and does not stop the others.
func (a *app) runCleanupWorktrees() {
	d := a.worktreeUI()
	all := d.cleanAll.Peek()
	cands := a.worktreeCandidates(worktreeCleanupDays, all)
	removed := 0
	var failed []string
	for _, cand := range cands {
		if cand.skipReason != "" || cand.chat == nil {
			continue
		}
		if err := a.removeCleanupCandidate(cand.chat); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", cand.branch, err))
			continue
		}
		removed++
	}
	d.cleanOpen.Set(false)
	a.followProject()
	if d.open.Peek() {
		d.note.Set("")
		a.refreshWorktreeDialog()
	}
	if len(failed) > 0 {
		a.toast(fmt.Sprintf(tr("Removed %d worktree(s); %d could not be removed: %s",
			"已清理 %d 个工作树；%d 个无法移除：%s"), removed, len(failed), strings.Join(failed, "; ")))
		return
	}
	a.toast(fmt.Sprintf(tr("Removed %d old worktree(s).", "已清理 %d 个旧工作树。"), removed))
}

// removeCleanupCandidate removes one worktree under the project folder's
// workspace lock, as discarding a worktree does, and writes the chat's
// meta so the cleared worktree fields stick.
func (a *app) removeCleanupCandidate(c *conversation) error {
	mainRoot := a.gitRootOf(c)
	if mainRoot != "" {
		lock, err := workspacelock.Acquire(mainRoot)
		if err != nil {
			return fmt.Errorf("%s", fmt.Sprintf(tr("another chat is running in the project folder (%s)",
				"另一个聊天正在项目目录里运行（%s）"), mainRoot))
		}
		defer func() { _ = lock.Release() }()
	}
	if err := a.removeWorktree(c); err != nil {
		a.persistMeta(c)
		return err
	}
	a.persistMeta(c)
	return nil
}

// worktreeCleanupDialog is the cleanup confirmation: the scope (older than
// 7 days or all worktrees), the list of removals and skips with reasons,
// Cancel and the confirm button.
func (a *app) worktreeCleanupDialog() {
	d := a.worktreeUI()
	ui.Dialog(d.cleanOpen, func(panel ui.Element) {
		panel.Style(s.Width(540), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Clean up worktrees", "清理工作树")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(tr("Only worktrees with nothing unmerged and no uncommitted changes are removed. Risky ones, ones with a running chat and ones whose creation time is unknown are skipped and listed with the reason.",
			"只清理没有未合并提交、没有未提交改动的工作树；有风险、聊天正在运行或创建时间未知的会跳过并列出原因。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(3))
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(tr("Older than 7 days", "7 天前")).OnClick(func() { d.cleanAll.Set(false); a.refreshCleanupDialog() })
			ui.Button(tr("All worktrees", "全部工作树")).OnClick(func() { d.cleanAll.Set(true); a.refreshCleanupDialog() })
		})
		ui.Text(func() string {
			if d.cleanAll.Get() {
				return tr("Scope: all worktrees", "范围：全部工作树")
			}
			return tr("Scope: worktrees older than 7 days", "范围：7 天前创建的工作树")
		}).Style(s.FontSize(11.5), s.TextColor(fgMuted))
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.For(d.cleanRows, func(r wtRow) string { return r.key }, func(r wtRow) {
				ui.Text(r.text).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() { d.cleanOpen.Set(false) })
			ui.Show(func() bool { return d.cleanRemove.Get() > 0 }, func() {
				ui.PrimaryButton(func() string {
					return fmt.Sprintf(tr("Remove %d worktree(s)", "清理 %d 个工作树"), d.cleanRemove.Get())
				}).OnClick(a.runCleanupWorktrees)
			}, nil)
		})
	})
}
