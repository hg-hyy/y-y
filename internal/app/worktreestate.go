// Worktree state: what /worktree list and the worktree dialog show about
// the worktrees on this machine, and what removing one would lose (commits
// not merged into the project's HEAD, uncommitted changes in the folder).
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"yy/internal/tools"
	"yy/internal/yyhome"
)

// gitRootOf returns the git root of the chat's project, or "" when the chat
// has no project or the folder is not a git repository.
func (a *app) gitRootOf(c *conversation) string {
	if c == nil {
		return ""
	}
	if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
		return tools.GitRoot(p.path)
	}
	return ""
}

// worktreeRisk reports what removing the chat's worktree would lose: the
// commits on its branch not reachable from the project's current HEAD (the
// ones git branch -D drops), and the uncommitted changes in the folder. A
// value below zero means git could not tell: it counts as risk, so a broken
// repository or a missing git never lets a removal through unchecked.
func (a *app) worktreeRisk(c *conversation) (unmerged, dirty int) {
	if c == nil || c.worktree == "" {
		return 0, 0
	}
	root := a.gitRootOf(c)
	if root == "" {
		if c.worktreeBranch != "" {
			unmerged = -1
		}
	} else {
		unmerged = worktreeUnmerged(root, c.worktreeBranch)
	}
	return unmerged, worktreeDirty(c.worktree)
}

// worktreeUnmerged counts the commits on branch not reachable from the
// project's current HEAD; -1 when git cannot tell.
func worktreeUnmerged(root, branch string) int {
	if branch == "" {
		return 0
	}
	if root == "" {
		return -1
	}
	out, err := runGit(root, "rev-list", "--count", branch, "--not", "HEAD")
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// worktreeDirty counts the uncommitted changes (staged, modified, untracked)
// in a worktree folder; -1 when git cannot tell. A folder that is already
// gone has nothing left to lose and counts as clean.
func worktreeDirty(dir string) int {
	if dir == "" {
		return 0
	}
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		return -1
	}
	out, err := runGit(dir, "status", "--porcelain")
	if err != nil {
		return -1
	}
	if strings.TrimSpace(out) == "" {
		return 0
	}
	return len(strings.Split(out, "\n"))
}

// worktreeBranchState reports whether the local branch still exists in root:
// 1 when it does, 0 when it is gone, -1 when git cannot tell.
func worktreeBranchState(root, branch string) int {
	if root == "" || branch == "" {
		return 0
	}
	if _, err := runGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return 1
	}
	if _, err := runGit(root, "rev-parse", "--git-dir"); err != nil {
		return -1
	}
	return 0
}

// worktreeBranchExists reports whether the local branch still exists in root.
func worktreeBranchExists(root, branch string) bool {
	return worktreeBranchState(root, branch) == 1
}

// worktreeOffBlock reports whether removing the chat's worktree would lose
// unmerged commits or uncommitted changes, or whether git could not check,
// and the refusal sentence naming what and how to go on.
func (a *app) worktreeOffBlock(c *conversation) (string, bool) {
	unmerged, dirty := a.worktreeRisk(c)
	if unmerged == 0 && dirty == 0 {
		return "", false
	}
	return worktreeOffRefusal(c.worktree, c.worktreeBranch, unmerged, dirty), true
}

// worktreeOffRefusal names what removing the worktree would lose and the two
// ways on: merge or commit first, or run /worktree off --force to discard.
func worktreeOffRefusal(dir, branch string, unmerged, dirty int) string {
	var parts []string
	switch {
	case unmerged < 0:
		parts = append(parts, fmt.Sprintf(tr("could not check branch %s for commits not merged into the project's current HEAD (git failed)", "无法检查分支 %s 是否有未合并到项目当前 HEAD 的提交（git 出错）"), branch))
	case unmerged > 0:
		parts = append(parts, fmt.Sprintf(tr("branch %s still has %d commit(s) not merged into the project's current HEAD", "分支 %s 还有 %d 个未合并到项目当前 HEAD 的提交"), branch, unmerged))
	}
	switch {
	case dirty < 0:
		parts = append(parts, tr("could not check the worktree for uncommitted changes (git failed)", "无法检查工作树是否有未提交的改动（git 出错）"))
	case dirty > 0:
		parts = append(parts, fmt.Sprintf(tr("the worktree has %d uncommitted change(s)", "工作树里有 %d 项未提交的改动"), dirty))
	}
	return fmt.Sprintf(tr("Not removing the worktree: %s. Merge or commit them first (git -C \"%s\" ...), or run /worktree off --force to discard them.",
		"未移除工作树：%s。请先合并或提交（git -C \"%s\" ...），或执行 /worktree off --force 丢弃它们。"), strings.Join(parts, tr("; and ", "；并且 ")), dir)
}

// worktreeBases lists the base branches a new worktree can start from:
// local branches first, then remote branches, each as git names it (main,
// feature, origin/main); remote HEAD symrefs are left out and the list
// stops at 50. It reads local refs only and never fetches; a folder that
// is not a repository gives an empty list.
// worktreeBases lists the branches of the repository at root, local then
// remote (at most 50). It starts git; a test replaces it to hold the call
// open.
var worktreeBases = func(root string) []string {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	out, err := runGit(root, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil
	}
	var local, remote []string
	for _, line := range strings.Split(out, "\n") {
		ref := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			if name := strings.TrimPrefix(ref, "refs/heads/"); name != "" {
				local = append(local, name)
			}
		case strings.HasPrefix(ref, "refs/remotes/"):
			name := strings.TrimPrefix(ref, "refs/remotes/")
			if name == "" || strings.HasSuffix(name, "/HEAD") {
				continue
			}
			remote = append(remote, name)
		}
	}
	bases := append(local, remote...)
	if len(bases) > 50 {
		bases = bases[:50]
	}
	return bases
}

// worktreeListText lists every chat worktree on this machine: the chat, its
// branch, the base it came from, whether the folder and branch still exist,
// unmerged commits and uncommitted changes; folders under ~/.yy/worktrees
// that no chat owns are named too, so a branch or folder is never silently
// taken.
func (a *app) worktreeListText() string {
	var lines []string
	seen := map[string]bool{}
	for _, c := range a.convs.Peek() {
		if c == nil || c.side || c.worktree == "" {
			continue
		}
		title := convTitle("New chat")
		if c.title != nil {
			title = convTitle(c.title.Peek())
		}
		unmerged, dirty := a.worktreeRisk(c)
		lines = append(lines, fmt.Sprintf(tr("- %s · branch %s (base %s) · %s → %s", "- %s · 分支 %s（基线 %s）· %s → %s"),
			title, c.worktreeBranch, baseOrHEAD(c.worktreeBase), worktreeStateText(c.worktree, c.worktreeBranch, a.gitRootOf(c), unmerged, dirty), c.worktree))
		seen[filepath.Clean(c.worktree)] = true
	}
	if base, err := yyhome.ResolveDir("worktrees"); err == nil {
		if ents, err := os.ReadDir(base); err == nil {
			for _, e := range ents {
				if !e.IsDir() {
					continue
				}
				dir := filepath.Join(base, e.Name())
				if seen[filepath.Clean(dir)] {
					continue
				}
				lines = append(lines, fmt.Sprintf(tr("- not linked to a chat · %s", "- 未关联到任何聊天 · %s"), dir))
			}
		}
	}
	if len(lines) == 0 {
		return tr("No chat on this machine works in a git worktree.", "本机没有聊天在使用独立工作树。")
	}
	return tr("Git worktrees on this machine:", "本机的独立工作树：") + "\n" + strings.Join(lines, "\n")
}

// worktreeStateText describes one worktree for the list and the dialog.
func worktreeStateText(dir, branch, root string, unmerged, dirty int) string {
	if _, err := os.Stat(dir); err != nil {
		return tr("folder missing", "目录不存在")
	}
	var parts []string
	switch {
	case root != "" && worktreeBranchState(root, branch) == 0:
		parts = append(parts, tr("branch gone (maybe merged and deleted)", "分支已不存在（可能已合并删除）"))
	case unmerged < 0:
		parts = append(parts, tr("could not check unmerged commits (git failed)", "无法检查未合并提交（git 出错）"))
	case unmerged > 0:
		parts = append(parts, fmt.Sprintf(tr("%d commit(s) not merged into HEAD", "%d 个提交未合并到 HEAD"), unmerged))
	default:
		parts = append(parts, tr("nothing unmerged", "没有未合并提交"))
	}
	switch {
	case dirty < 0:
		parts = append(parts, tr("could not check uncommitted changes (git failed)", "无法检查未提交改动（git 出错）"))
	case dirty > 0:
		parts = append(parts, fmt.Sprintf(tr("%d uncommitted change(s)", "%d 项未提交改动"), dirty))
	}
	return strings.Join(parts, tr(", ", "，"))
}
