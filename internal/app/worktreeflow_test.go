package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/workspacelock"
)

// currentBranch is the branch checked out in dir.
func currentBranch(t *testing.T, dir string) string {
	t.Helper()
	b := runTestGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if b == "" || b == "HEAD" {
		t.Fatalf("no branch checked out in %s", dir)
	}
	return b
}

// commitFile writes a file in dir and commits it there.
func commitFile(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, name), content)
	runTestGit(t, dir, "add", name)
	runTestGit(t, dir, "commit", "-q", "-m", msg)
}

// TestWorktreeBadgeShowsBranchAndCopies: a chat in a worktree shows its
// branch in the header, the badge names the worktree path and base in its
// tooltip, and a click copies the branch name and says so.
func TestWorktreeBadgeShowsBranchAndCopies(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-badge "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" || c.worktreeBranch != "feat-badge" {
		t.Fatalf("worktree=%q branch=%q, want feat-badge: %q", c.worktree, c.worktreeBranch, tt.Texts())
	}
	b := a.branchBadge()
	if b.Text != "feat-badge" || b.Copy != "feat-badge" {
		t.Fatalf("badge = %+v, want the worktree branch", b)
	}
	if !strings.Contains(b.Tip, c.worktree) || !strings.Contains(b.Tip, base) {
		t.Fatalf("badge tooltip %q lacks the worktree path %q or the base %q", b.Tip, c.worktree, base)
	}
	if !tt.HasText("feat-badge") {
		t.Fatalf("the header does not show the branch badge: %q", tt.Texts())
	}
	if err := tt.Click("feat-badge"); err != nil {
		t.Fatalf("click the badge: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "feat-badge" {
		t.Fatalf("clipboard = %q, want the branch name", got)
	}
	if !tt.HasText(tr("Copied the branch name: ", "已复制分支名：") + "feat-badge") {
		t.Fatalf("no copy toast: %q", tt.Texts())
	}
}

// waitBadge pumps frames until cond holds, so a badge read started in the
// background lands through post instead of the render waiting for git.
func waitBadge(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if !time.Now().Before(deadline) {
			t.Fatalf("timed out waiting for %s; texts: %q", what, tt.Texts())
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}

// TestWorktreeBadgeFallbacks: a plain git project shows its current branch
// and asks git at most once per turn; a git failure shows "unknown"; a
// folder outside git shows no badge at all.
func TestWorktreeBadgeFallbacks(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur

	orig := gitBranchQuery
	defer func() { gitBranchQuery = orig }()
	var calls atomic.Int32
	gitBranchQuery = func(root string) (string, error) {
		calls.Add(1)
		return orig(root)
	}
	// The badge of the first frame is read once in the background, and
	// further frames reuse it.
	a.dropBranchBadges()
	waitBadge(t, tt, "the project branch badge", func() bool { return a.branchBadge().Text == base })
	tt.Frame()
	tt.Frame()
	b := a.branchBadge()
	if b.Text != base || b.Copy != base {
		t.Fatalf("badge = %+v, want the project branch %q", b, base)
	}
	if !tt.HasText(base) {
		t.Fatalf("the header does not show %q: %q", base, tt.Texts())
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("git asked %d times in one turn, want 1", got)
	}
	// A finished turn reads the branch again, off the window's thread.
	a.dropBranchBadge(c)
	waitBadge(t, tt, "the branch after a turn ended", func() bool {
		return calls.Load() >= 2 && a.branchBadge().Text == base
	})
	if got := calls.Load(); got != 2 {
		t.Fatalf("git asked %d times after a turn ended, want 2", got)
	}

	// git failing shows "unknown" instead of an error.
	gitBranchQuery = func(root string) (string, error) { return "", fmt.Errorf("boom") }
	a.dropBranchBadges()
	waitBadge(t, tt, "the unknown badge", func() bool { return a.branchBadge().Text == tr("unknown", "未知") })
	if !tt.HasText(tr("unknown", "未知")) {
		t.Fatalf("the header does not show unknown: %q", tt.Texts())
	}

	// Outside a git repository there is no badge and no error.
	gitBranchQuery = orig
	plain := t.TempDir()
	a2, tt2 := newWorktreeApp(t, plain)
	for i := 0; i < 3; i++ {
		tt2.Frame()
	}
	if b := a2.branchBadge(); b.Text != "" {
		t.Fatalf("badge outside git = %+v, want none", b)
	}
	if tt2.HasText(tr("unknown", "未知")) {
		t.Fatalf("a folder outside git shows unknown: %q", tt2.Texts())
	}
}

// TestTurnEndBadgeDoesNotBlockFrame: when a turn ends the header reads the
// project branch again; a slow git must not stall the frame that follows.
func TestTurnEndBadgeDoesNotBlockFrame(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur

	orig := gitBranchQuery
	defer func() { gitBranchQuery = orig }()
	waitBadge(t, tt, "the first badge", func() bool { return a.branchBadge().Text == base })

	const gitDelay = 300 * time.Millisecond
	gitBranchQuery = func(root string) (string, error) {
		time.Sleep(gitDelay)
		return base, nil
	}
	// The turn's end drops the badge and the frame right after draws the
	// header again: neither may wait for git.
	start := time.Now()
	a.dropBranchBadge(c)
	tt.Frame()
	if d := time.Since(start); d > frame120 {
		t.Fatalf("dropping the badge and drawing the next frame took %v while git was pending, want under %v", d, frame120)
	}
	waitBadge(t, tt, "the refreshed badge", func() bool { return a.branchBadge().Text == base })
	if !tt.HasText(base) {
		t.Fatalf("the refreshed header does not show %q: %q", base, tt.Texts())
	}
}

// TestWorktreeMergeBackToBase: a chat in a worktree that committed a file
// merges its branch into the base from the Diff panel's worktree source:
// the file lands in the project folder, git records a merge commit, and
// the audit trail gains one worktree merge line.
func TestWorktreeMergeBackToBase(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-merge "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	commitFile(t, c.worktree, "merged.txt", "from worktree\n", "wt commit")
	before := len(audit.Recent(1000))

	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcWorktreeBase})
	label := mergeTargetLabel(c)
	if want := tr("Merge into ", "合并到 ") + base; label != want {
		t.Fatalf("merge label = %q, want %q", label, want)
	}
	if !tt.HasText(label) {
		t.Fatalf("the diff panel lacks %q: %q", label, tt.Texts())
	}
	if !tt.HasText(tr("Discard worktree…", "丢弃工作树…")) {
		t.Fatalf("the diff panel lacks the discard action: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	tt.Frame()
	if !tt.HasText(tr("Merge the worktree branch?", "合并工作树分支？")) {
		t.Fatalf("no merge confirmation: %q", tt.Texts())
	}
	if err := tt.Click(tr("Merge", "合并")); err != nil {
		t.Fatalf("click Merge: %v", err)
	}
	tt.Frame()
	raw, err := os.ReadFile(filepath.Join(project, "merged.txt"))
	if err != nil || string(raw) != "from worktree\n" {
		t.Fatalf("merged.txt in the project folder = %q (%v)", raw, err)
	}
	if merges := runTestGit(t, project, "log", "--merges", "--oneline"); !strings.Contains(merges, "feat-merge") {
		t.Fatalf("no merge commit: %q", merges)
	}
	entries := audit.Recent(1000)
	if len(entries) != before+1 {
		t.Fatalf("audit grew by %d entries, want 1: %+v", len(entries)-before, entries)
	}
	last := entries[len(entries)-1]
	if last.Type != audit.TypeFile || last.Tool != "worktree" || last.Action != "merge" ||
		last.Detail != "feat-merge -> "+base {
		t.Fatalf("audit entry = %+v, want a worktree merge of feat-merge into %s", last, base)
	}
	if !tt.HasText(fmt.Sprintf(tr("Merged %s into %s.", "已将 %s 合并到 %s。"), "feat-merge", base)) {
		t.Fatalf("no merged toast: %q", tt.Texts())
	}
	if c.worktree == "" || c.worktreeBranch != "feat-merge" {
		t.Fatalf("the merge changed the chat's worktree: %q %q", c.worktree, c.worktreeBranch)
	}
}

// TestWorktreeMergeRefusedWhenDirty: uncommitted changes in the worktree or
// in the project folder refuse the merge before anything changes, and the
// confirmation is not even asked.
func TestWorktreeMergeRefusedWhenDirty(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-dirty "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	commitFile(t, c.worktree, "dirty.txt", "committed\n", "wt commit")

	// An uncommitted file in the worktree refuses the merge.
	writeTestFile(t, filepath.Join(c.worktree, "scratch.txt"), "wip\n")
	beforeProject := runTestGit(t, project, "status", "--porcelain")
	beforeWorktree := runTestGit(t, c.worktree, "status", "--porcelain")
	err := a.mergeWorktree(c)
	if err == nil || !strings.Contains(err.Error(), tr("uncommitted change(s)", "未提交的改动")) {
		t.Fatalf("merge with a dirty worktree = %v, want a refusal naming the uncommitted changes", err)
	}
	if got := runTestGit(t, project, "status", "--porcelain"); got != beforeProject {
		t.Fatalf("the project folder changed: %q -> %q", beforeProject, got)
	}
	if got := runTestGit(t, c.worktree, "status", "--porcelain"); got != beforeWorktree {
		t.Fatalf("the worktree changed: %q -> %q", beforeWorktree, got)
	}
	a.askMergeWorktree(c)
	tt.Frame()
	if a.worktreeUI().flowOpen.Peek() {
		t.Fatal("the merge confirmation opened for a dirty worktree")
	}
	if !tt.HasText(fmt.Sprintf(tr("The worktree has %d uncommitted change(s): commit or discard them before merging.",
		"工作树里有 %d 项未提交的改动：请先提交或丢弃再合并。"), 1)) {
		t.Fatalf("no dirty-worktree toast: %q", tt.Texts())
	}

	// An uncommitted file in the project folder refuses it too.
	if err := os.Remove(filepath.Join(c.worktree, "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(project, "local.txt"), "mine\n")
	beforeProject = runTestGit(t, project, "status", "--porcelain")
	err = a.mergeWorktree(c)
	if err == nil || !strings.Contains(err.Error(), tr("project folder", "主工作区")) {
		t.Fatalf("merge with a dirty project folder = %v, want a refusal naming the project folder", err)
	}
	if got := runTestGit(t, project, "status", "--porcelain"); got != beforeProject {
		t.Fatalf("the project folder changed: %q -> %q", beforeProject, got)
	}
	if _, statErr := os.Stat(filepath.Join(project, "dirty.txt")); statErr == nil {
		t.Fatal("the branch was merged despite the dirty project folder")
	}
}

// TestWorktreeMergeConflictAborts: a merge that conflicts stops, aborts so
// the project folder is back as it was (clean, no MERGE_HEAD, its own file
// content), and says so.
func TestWorktreeMergeConflictAborts(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	writeTestFile(t, filepath.Join(project, "conflict.txt"), "base\n")
	runTestGit(t, project, "add", "-A")
	runTestGit(t, project, "commit", "-q", "-m", "base file")
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-conflict "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	commitFile(t, c.worktree, "conflict.txt", "worktree side\n", "wt side")
	commitFile(t, project, "conflict.txt", "project side\n", "project side")
	before := runTestGit(t, project, "status", "--porcelain")
	if before != "" {
		t.Fatalf("the project folder starts dirty: %q", before)
	}

	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcWorktreeBase})
	if err := tt.Click(mergeTargetLabel(c)); err != nil {
		t.Fatalf("click the merge button: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("Merge", "合并")); err != nil {
		t.Fatalf("click Merge: %v", err)
	}
	tt.Frame()
	if got := runTestGit(t, project, "status", "--porcelain"); got != before {
		t.Fatalf("the project folder is left dirty after the conflict: %q", got)
	}
	if _, err := runGit(project, "rev-parse", "--verify", "--quiet", "MERGE_HEAD"); err == nil {
		t.Fatal("MERGE_HEAD remains: the conflicting merge was not aborted")
	}
	raw, err := os.ReadFile(filepath.Join(project, "conflict.txt"))
	if err != nil || string(raw) != "project side\n" {
		t.Fatalf("conflict.txt in the project folder = %q (%v), want the project's own text", raw, err)
	}
	if joined := strings.Join(tt.Texts(), "\n"); !strings.Contains(joined, tr("put back", "恢复原样")) {
		t.Fatalf("no conflict toast: %q", tt.Texts())
	}
}

// TestWorktreeMergeNeedsLock: while another chat holds the project folder's
// workspace lock the merge is refused and says why, and nothing is merged.
func TestWorktreeMergeNeedsLock(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-lock "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	commitFile(t, c.worktree, "locked.txt", "from worktree\n", "wt commit")
	root := a.gitRootOf(c)
	lock, err := workspacelock.Acquire(root)
	if err != nil {
		t.Fatalf("hold the project folder's lock: %v", err)
	}
	defer func() { _ = lock.Release() }()

	if err := a.mergeWorktree(c); err == nil || !strings.Contains(err.Error(), tr("Another chat is running", "另一个聊天正在运行")) {
		t.Fatalf("merge with the lock held = %v, want a refusal", err)
	}
	if _, err := os.Stat(filepath.Join(project, "locked.txt")); err == nil {
		t.Fatal("the branch was merged while the project folder was locked")
	}
	a.askMergeWorktree(c)
	tt.Frame()
	if err := tt.Click(tr("Merge", "合并")); err != nil {
		t.Fatalf("click Merge: %v", err)
	}
	tt.Frame()
	want := fmt.Sprintf(tr("Another chat is running in the project folder (%s): wait for it to finish, then merge again.",
		"另一个聊天正在项目目录里运行（%s）：请等它结束再合并。"), root)
	if !tt.HasText(want) {
		t.Fatalf("no lock refusal toast: %q", tt.Texts())
	}
}

// TestWorktreeDiscardConfirm: discarding a worktree asks for confirmation
// from the Diff panel and from the worktree dialog, says it cannot be
// undone, keeps everything when cancelled, and removes the worktree and
// branch once confirmed (leaving a discard line in the audit trail).
func TestWorktreeDiscardConfirm(t *testing.T) {
	isolateProfile(t)
	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-drop "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	commitFile(t, c.worktree, "drop.txt", "keep?\n", "wt commit")
	dir, branch := c.worktree, c.worktreeBranch

	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcWorktreeBase})
	if err := tt.Click(tr("Discard worktree…", "丢弃工作树…")); err != nil {
		t.Fatalf("click the discard action: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("Discard the worktree?", "丢弃工作树？")) {
		t.Fatalf("no discard confirmation: %q", tt.Texts())
	}
	if !tt.HasText(tr("cannot be undone", "无法恢复")) {
		t.Fatalf("the confirmation does not say it cannot be undone: %q", tt.Texts())
	}
	// Cancelling keeps the worktree and the branch.
	if err := tt.Click(tr("Cancel", "取消")); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("cancelling removed the worktree folder: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", branch); !strings.Contains(out, branch) {
		t.Fatalf("cancelling deleted the branch: %q", out)
	}
	if a.worktreeUI().flowOpen.Peek() {
		t.Fatal("the confirmation stayed open after Cancel")
	}

	// The worktree dialog's force button asks the same confirmation.
	a.openWorktreeDialog()
	tt.Frame()
	if err := tt.Click(tr("Force remove (discard)", "强制移除（丢弃）")); err != nil {
		t.Fatalf("click Force remove: %v", err)
	}
	tt.Frame()
	if !a.worktreeUI().flowOpen.Peek() {
		t.Fatalf("the worktree dialog did not ask for confirmation: %q", tt.Texts())
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the confirmation removed the worktree before it was confirmed: %v", err)
	}
	if err := tt.Click(tr("Discard worktree", "丢弃工作树")); err != nil {
		t.Fatalf("click Discard worktree: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the worktree folder remains after discarding: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", branch); strings.Contains(out, branch) {
		t.Fatalf("the branch remains after discarding: %q", out)
	}
	if c.worktree != "" || c.worktreeBranch != "" {
		t.Fatalf("the chat still records worktree %q branch %q", c.worktree, c.worktreeBranch)
	}
	found := false
	for _, e := range audit.Recent(100) {
		if e.Type == audit.TypeFile && e.Tool == "worktree" && e.Action == "discard" && e.Detail == branch {
			found = true
		}
	}
	if !found {
		t.Fatalf("no discard audit record: %+v", audit.Recent(100))
	}
	if !tt.HasText(fmt.Sprintf(tr("Discarded the worktree (branch %s).", "已丢弃工作树（分支 %s）。"), branch)) {
		t.Fatalf("no discarded toast: %q", tt.Texts())
	}
}
