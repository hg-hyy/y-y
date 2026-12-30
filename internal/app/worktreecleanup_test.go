package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/session"
	"yy/internal/transcript"
)

// setWorktreeCreatedAt writes the chat's meta.json with the given creation
// time, as a chat whose worktree was made that long ago would have.
func setWorktreeCreatedAt(t *testing.T, c *conversation, at time.Time) {
	t.Helper()
	dir := sessionDirOf(t, c.sid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := session.Read(dir)
	if err != nil {
		m = transcript.Meta{Title: "chat", Provider: "openai", Model: "m"}
	}
	m.CreatedAt = at
	m.UpdatedAt = at
	if err := transcript.WriteMeta(dir, m); err != nil {
		t.Fatal(err)
	}
}

// TestWorktreeCleanupSkipsRiskyAndUnknownAge: cleanup older than 7 days
// removes only the clean, old worktree; a dirty one and one whose creation
// time is unknown are skipped with reasons, the "all" scope still skips
// risky and unknown ones, and when git cannot tell (-1) every candidate is
// skipped.
func TestWorktreeCleanupSkipsRiskyAndUnknownAge(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)

	// feat-clean: clean, created 8 days ago.
	cClean := a.cur
	a.worktreeCommand("/worktree", "feat-clean")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if cClean.worktree == "" {
		t.Fatalf("feat-clean was not created: %q", tt.Texts())
	}
	setWorktreeCreatedAt(t, cClean, time.Now().Add(-8*24*time.Hour))

	// feat-dirty: an uncommitted change, created 8 days ago.
	a.newChat()
	cDirty := a.cur
	a.worktreeCommand("/worktree", "feat-dirty")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if cDirty.worktree == "" {
		t.Fatalf("feat-dirty was not created: %q", tt.Texts())
	}
	writeTestFile(t, filepath.Join(cDirty.worktree, "wip.txt"), "wip\n")
	setWorktreeCreatedAt(t, cDirty, time.Now().Add(-8*24*time.Hour))

	// feat-unknown: no meta, so no creation time.
	a.newChat()
	cUnknown := a.cur
	a.worktreeCommand("/worktree", "feat-unknown")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if cUnknown.worktree == "" {
		t.Fatalf("feat-unknown was not created: %q", tt.Texts())
	}

	byBranch := func(cands []wtCandidate) map[string]wtCandidate {
		out := map[string]wtCandidate{}
		for _, cand := range cands {
			out[cand.branch] = cand
		}
		return out
	}

	week := byBranch(a.worktreeCandidates(7, false))
	if len(week) != 3 {
		t.Fatalf("7-day candidates = %d, want 3: %+v", len(week), week)
	}
	clean := week["feat-clean"]
	if clean.skipReason != "" {
		t.Fatalf("feat-clean skip reason = %q, want none", clean.skipReason)
	}
	if clean.age < 7*24*time.Hour {
		t.Fatalf("feat-clean age = %v, want at least 7 days", clean.age)
	}
	dirty := week["feat-dirty"]
	if !strings.Contains(dirty.skipReason, tr("1 uncommitted change(s)", "1 项未提交改动")) {
		t.Fatalf("feat-dirty skip reason = %q, want the uncommitted change", dirty.skipReason)
	}
	unknown := week["feat-unknown"]
	if unknown.skipReason != tr("creation time unknown", "创建时间未知") {
		t.Fatalf("feat-unknown skip reason = %q, want unknown creation time", unknown.skipReason)
	}

	// "All worktrees" ignores age but still skips risk and unknown age.
	all := byBranch(a.worktreeCandidates(7, true))
	if len(all) != 3 {
		t.Fatalf("all candidates = %d, want 3", len(all))
	}
	if all["feat-clean"].skipReason != "" {
		t.Fatalf("all scope skips feat-clean: %q", all["feat-clean"].skipReason)
	}
	if all["feat-dirty"].skipReason == "" {
		t.Fatal("all scope does not skip the dirty worktree")
	}
	if all["feat-unknown"].skipReason == "" {
		t.Fatal("all scope does not skip the worktree with unknown creation time")
	}

	// When git cannot answer (repository broken) every risk check is -1 and
	// every candidate is skipped, even in the "all" scope.
	if err := os.Rename(filepath.Join(project, ".git"), filepath.Join(project, ".git-broken")); err != nil {
		t.Skipf("cannot rename .git: %v", err)
	}
	broken := a.worktreeCandidates(7, true)
	if len(broken) != 3 {
		if err := os.Rename(filepath.Join(project, ".git-broken"), filepath.Join(project, ".git")); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("broken-repo candidates = %d, want 3", len(broken))
	}
	for _, cand := range broken {
		if cand.skipReason == "" {
			if err := os.Rename(filepath.Join(project, ".git-broken"), filepath.Join(project, ".git")); err != nil {
				t.Fatal(err)
			}
			t.Fatalf("%s was not skipped while git is broken", cand.branch)
		}
		if cand.branch == "feat-unknown" {
			continue
		}
		if !strings.Contains(cand.skipReason, tr("could not check", "无法检查")) {
			if err := os.Rename(filepath.Join(project, ".git-broken"), filepath.Join(project, ".git")); err != nil {
				t.Fatal(err)
			}
			t.Fatalf("%s skip reason while git is broken = %q, want a failed check", cand.branch, cand.skipReason)
		}
	}
	if err := os.Rename(filepath.Join(project, ".git-broken"), filepath.Join(project, ".git")); err != nil {
		t.Fatal(err)
	}

	// Confirming the 7-day cleanup removes only the clean, old worktree.
	a.askCleanupWorktrees()
	tt.Frame()
	a.runCleanupWorktrees()
	tt.Frame()
	if cClean.worktree != "" {
		t.Fatalf("feat-clean still recorded after cleanup: %q", cClean.worktree)
	}
	if _, err := os.Stat(clean.dir); !os.IsNotExist(err) {
		t.Fatalf("feat-clean folder remains after cleanup: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-clean"); strings.Contains(out, "feat-clean") {
		t.Fatalf("feat-clean branch remains after cleanup: %q", out)
	}
	if cDirty.worktree == "" {
		t.Fatal("cleanup removed the dirty worktree")
	}
	if _, err := os.Stat(dirty.dir); err != nil {
		t.Fatalf("dirty worktree folder is gone: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-dirty"); !strings.Contains(out, "feat-dirty") {
		t.Fatalf("dirty branch is gone: %q", out)
	}
	if cUnknown.worktree == "" {
		t.Fatal("cleanup removed the worktree with unknown creation time")
	}
	if _, err := os.Stat(unknown.dir); err != nil {
		t.Fatalf("unknown-age worktree folder is gone: %v", err)
	}
	if !tt.HasText(tr("Removed 1 old worktree(s).", "已清理 1 个旧工作树。")) {
		t.Fatalf("no cleanup toast: %q", tt.Texts())
	}
}

// TestWorktreeCleanupConfirmList: the cleanup dialog lists what would be
// removed and what would be skipped with reasons, switches between older
// than 7 days and all worktrees, cancels without removing anything, and
// removes only the listed candidates when confirmed.
func TestWorktreeCleanupConfirmList(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)

	cOld := a.cur
	a.worktreeCommand("/worktree", "feat-old")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	setWorktreeCreatedAt(t, cOld, time.Now().Add(-8*24*time.Hour))

	a.newChat()
	cDirty := a.cur
	a.worktreeCommand("/worktree", "feat-dirty")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	writeTestFile(t, filepath.Join(cDirty.worktree, "wip.txt"), "wip\n")
	setWorktreeCreatedAt(t, cDirty, time.Now().Add(-8*24*time.Hour))

	a.newChat()
	cYoung := a.cur
	a.worktreeCommand("/worktree", "feat-young")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	setWorktreeCreatedAt(t, cYoung, time.Now().Add(-24*time.Hour))

	oldDir, dirtyDir, youngDir := cOld.worktree, cDirty.worktree, cYoung.worktree
	if oldDir == "" || dirtyDir == "" || youngDir == "" {
		t.Fatalf("worktrees not created: %q %q %q", oldDir, dirtyDir, youngDir)
	}

	a.openWorktreeDialog()
	tt.Frame()
	if err := tt.Click(tr("Clean up…", "清理…")); err != nil {
		t.Fatalf("click Clean up: %v", err)
	}
	tt.Frame()
	d := a.worktreeUI()
	if !d.cleanOpen.Peek() {
		t.Fatalf("cleanup dialog did not open: %q", tt.Texts())
	}
	for _, want := range []string{
		"feat-old", "feat-dirty", "feat-young",
		tr("younger than 7 day(s)", "创建不足 7 天"),
		tr("1 uncommitted change(s)", "1 项未提交改动"),
		tr("Remove 1 worktree(s)", "清理 1 个工作树"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("cleanup list missing %q: %q", want, tt.Texts())
		}
	}

	// The all-worktrees scope lists the young clean one as removable too.
	if err := tt.Click(tr("All worktrees", "全部工作树")); err != nil {
		t.Fatalf("click All worktrees: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("Scope: all worktrees", "范围：全部工作树")) {
		t.Fatalf("scope did not switch to all: %q", tt.Texts())
	}
	if !tt.HasText(tr("Remove 2 worktree(s)", "清理 2 个工作树")) {
		t.Fatalf("all scope does not count the young clean worktree: %q", tt.Texts())
	}

	// Cancelling removes nothing.
	if err := tt.Click(tr("Cancel", "取消")); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if d.cleanOpen.Peek() {
		t.Fatal("the cleanup dialog stayed open after Cancel")
	}
	for _, dir := range []string{oldDir, dirtyDir, youngDir} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("cancelling removed %s: %v", dir, err)
		}
	}
	if cOld.worktree == "" || cDirty.worktree == "" || cYoung.worktree == "" {
		t.Fatal("cancelling cleared a chat's worktree")
	}

	// Reopening resets to the 7-day scope; confirming removes only feat-old.
	if err := tt.Click(tr("Clean up…", "清理…")); err != nil {
		t.Fatalf("reopen Clean up: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("Scope: worktrees older than 7 days", "范围：7 天前创建的工作树")) {
		t.Fatalf("reopened cleanup did not reset to 7 days: %q", tt.Texts())
	}
	if err := tt.Click(tr("Remove 1 worktree(s)", "清理 1 个工作树")); err != nil {
		t.Fatalf("click Remove 1 worktree(s): %v", err)
	}
	tt.Frame()
	if d.cleanOpen.Peek() {
		t.Fatal("the cleanup dialog stayed open after confirming")
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("feat-old folder remains: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-old"); strings.Contains(out, "feat-old") {
		t.Fatalf("feat-old branch remains: %q", out)
	}
	if cOld.worktree != "" {
		t.Fatalf("feat-old chat still records %q", cOld.worktree)
	}
	if _, err := os.Stat(dirtyDir); err != nil {
		t.Fatalf("dirty worktree was removed: %v", err)
	}
	if _, err := os.Stat(youngDir); err != nil {
		t.Fatalf("young worktree was removed: %v", err)
	}
	if !tt.HasText(tr("Removed 1 old worktree(s).", "已清理 1 个旧工作树。")) {
		t.Fatalf("no cleanup toast: %q", tt.Texts())
	}

	// The all-worktrees scope then removes the young clean one and still
	// leaves the dirty one.
	if err := tt.Click(tr("Clean up…", "清理…")); err != nil {
		t.Fatalf("reopen Clean up: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("All worktrees", "全部工作树")); err != nil {
		t.Fatalf("click All worktrees: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("Remove 1 worktree(s)", "清理 1 个工作树")) {
		t.Fatalf("all scope after the first cleanup does not count 1 removable worktree: %q", tt.Texts())
	}
	if err := tt.Click(tr("Remove 1 worktree(s)", "清理 1 个工作树")); err != nil {
		t.Fatalf("click Remove 1 worktree(s): %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(youngDir); !os.IsNotExist(err) {
		t.Fatalf("feat-young folder remains after all-scope cleanup: %v", err)
	}
	if cYoung.worktree != "" {
		t.Fatalf("feat-young chat still records %q", cYoung.worktree)
	}
	if _, err := os.Stat(dirtyDir); err != nil {
		t.Fatalf("the dirty worktree was removed by the all scope: %v", err)
	}
	if cDirty.worktree == "" {
		t.Fatal("the dirty worktree's chat lost its worktree")
	}
}

// TestWorktreeCountHint: below 25 machine worktrees there is no cleanup
// hint; at 25 /worktree list mentions it, and the 26th worktree is still
// created (not refused) and says there are now 26 to clean up.
func TestWorktreeCountHint(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)

	base := t.TempDir()
	seed := func(from, to int) {
		extra := make([]*conversation, 0, to-from)
		for i := from; i < to; i++ {
			extra = append(extra, &conversation{
				id:             1000 + i,
				sid:            fmt.Sprintf("seed-%d", i),
				title:          ui.NewSignal(fmt.Sprintf("seed %d", i)),
				worktree:       filepath.Join(base, fmt.Sprintf("wt-%d", i)),
				worktreeBranch: fmt.Sprintf("seed-branch-%d", i),
			})
		}
		a.updateConvs(func(cs []*conversation) []*conversation { return append(extra, cs...) })
	}
	lastNotice := func() string {
		turns := a.turns.Peek()
		if len(turns) == 0 {
			return ""
		}
		return turns[len(turns)-1].text.Peek()
	}

	// 24 worktrees: /worktree list has no hint yet.
	seed(0, 24)
	a.worktreeCommand("/worktree", "list")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if n := a.worktreeCount(); n != 24 {
		t.Fatalf("worktreeCount = %d, want 24", n)
	}
	if strings.Contains(lastNotice(), "clean up old ones") {
		t.Fatalf("hint shown with 24 worktrees: %q", lastNotice())
	}

	// 25 worktrees: /worktree list mentions cleaning up.
	seed(24, 25)
	a.worktreeCommand("/worktree", "list")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if !strings.Contains(lastNotice(), "25 worktrees") {
		t.Fatalf("/worktree list at 25 worktrees has no hint: %q", lastNotice())
	}

	// The 26th worktree is created, not refused, and the hint says 26.
	c := a.cur
	a.worktreeCommand("/worktree", "feat-26")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" || c.worktreeBranch != "feat-26" {
		t.Fatalf("the 26th worktree was not created: worktree=%q branch=%q texts=%q", c.worktree, c.worktreeBranch, tt.Texts())
	}
	if _, err := os.Stat(c.worktree); err != nil {
		t.Fatalf("the 26th worktree folder is missing: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-26"); !strings.Contains(out, "feat-26") {
		t.Fatalf("the 26th branch is missing: %q", out)
	}
	hint := a.worktreeCountHint()
	if !strings.Contains(hint, "26 worktrees") {
		t.Fatalf("count hint = %q, want 26 worktrees", hint)
	}
	if !tt.HasText(hint) {
		t.Fatalf("no hint toast after creating the 26th worktree: %q", tt.Texts())
	}
}
