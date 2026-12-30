package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// waitWorktreeMenuFacts pumps frames until the chat's git facts are cached:
// the composer's worktree picker reads them from the cache, and opening a
// chat asks for them in the background.
func waitWorktreeMenuFacts(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	folder, _ := a.diffGitFolderNow()
	deadline := time.Now().Add(3 * time.Second)
	for !diffFactsReady(a, folder) {
		if !time.Now().Before(deadline) {
			tt.Frame()
			t.Fatalf("the git facts for %q never landed", folder)
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}

// TestCreateWorktreeRollsBackOnFailure checks a failed git worktree add
// leaves nothing behind: an existing branch is kept and the error is
// shown, a branch the failed call made is deleted, a folder it made is
// removed, and the same branch name works on retry.
func TestCreateWorktreeRollsBackOnFailure(t *testing.T) {
	isolateProfile(t)
	t.Run("existing branch is kept", func(t *testing.T) {
		project := newGitProject(t)
		runTestGit(t, project, "branch", "feat-dup")
		a, tt := newWorktreeApp(t, project)
		c := a.cur
		a.worktreeCommand("/worktree", "feat-dup")
		waitWorktreeIdle(t, tt, a)
		tt.Frame()
		if c.worktree != "" {
			t.Fatalf("a worktree was made on an existing branch: %q", c.worktree)
		}
		if out := runTestGit(t, project, "branch", "--list", "feat-dup"); !strings.Contains(out, "feat-dup") {
			t.Fatalf("the existing branch was removed: %q", out)
		}
		dir, err := gitWorktreeDir(c.sid)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("worktree folder exists after the failure: %v", err)
		}
		if out := runTestGit(t, project, "worktree", "list", "--porcelain"); strings.Contains(strings.ReplaceAll(out, "\\", "/"), filepath.ToSlash(dir)) {
			t.Fatalf("git lists a worktree after the failure: %s", out)
		}
		if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, tr("Could not create the worktree: ", "无法创建工作树：")) {
			t.Fatalf("the failure is not shown: %q", texts)
		}
	})
	t.Run("leftover branch is rolled back and retry works", func(t *testing.T) {
		project := newGitProject(t)
		a, _ := newWorktreeApp(t, project)
		c := a.cur
		orig := gitWorktreeAdd
		t.Cleanup(func() { gitWorktreeAdd = orig })
		// Simulate git failing after it already made the new branch, as
		// happens on Windows when the worktree path is too long.
		gitWorktreeAdd = func(_ string, args ...string) (string, error) {
			runTestGit(t, project, "branch", "feat-left", "HEAD")
			return "", errors.New("simulated git failure")
		}
		if _, err := a.createWorktree(c, "feat-left", ""); err == nil {
			t.Fatal("createWorktree succeeded although git failed")
		}
		if c.worktree != "" {
			t.Fatalf("the chat was put in a worktree after a failed create: %q", c.worktree)
		}
		if out := runTestGit(t, project, "branch", "--list", "feat-left"); strings.Contains(out, "feat-left") {
			t.Fatalf("the leftover branch was not rolled back: %q", out)
		}
		dir, err := gitWorktreeDir(c.sid)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("worktree folder exists after the failure: %v", err)
		}
		if out := runTestGit(t, project, "worktree", "list", "--porcelain"); strings.Contains(strings.ReplaceAll(out, "\\", "/"), filepath.ToSlash(dir)) {
			t.Fatalf("git lists a worktree after the failure: %s", out)
		}
		gitWorktreeAdd = orig
		if _, err := a.createWorktree(c, "feat-left", ""); err != nil {
			t.Fatalf("retry with the same branch name failed: %v", err)
		}
		if c.worktree != dir || c.worktreeBranch != "feat-left" {
			t.Fatalf("retry left worktree=%q branch=%q", c.worktree, c.worktreeBranch)
		}
	})
	t.Run("leftover folder is removed", func(t *testing.T) {
		project := newGitProject(t)
		a, _ := newWorktreeApp(t, project)
		c := a.cur
		dir, err := gitWorktreeDir(c.sid)
		if err != nil {
			t.Fatal(err)
		}
		orig := gitWorktreeAdd
		t.Cleanup(func() { gitWorktreeAdd = orig })
		gitWorktreeAdd = func(_ string, args ...string) (string, error) {
			runTestGit(t, project, "branch", "feat-dir", "HEAD")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return "", err
			}
			writeTestFile(t, filepath.Join(dir, "partial.txt"), "partial\n")
			return "", errors.New("simulated git failure")
		}
		if _, err := a.createWorktree(c, "feat-dir", ""); err == nil {
			t.Fatal("createWorktree succeeded although git failed")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("the leftover folder was not removed: %v", err)
		}
		if out := runTestGit(t, project, "branch", "--list", "feat-dir"); strings.Contains(out, "feat-dir") {
			t.Fatalf("the leftover branch was not rolled back: %q", out)
		}
	})
}

// TestAutoWorktreeBranch checks auto-named worktree branches: yy/<base>-8
// hex with the base lowercased and cleaned, junk bases become task, two
// names in a row never collide, and /worktree new creates one.
func TestAutoWorktreeBranch(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	re := regexp.MustCompile(`^yy/[a-z0-9._-]+-[0-9a-f]{8}$`)
	cases := []struct{ base, slug string }{
		{"main", "main"},
		{"origin/main", "origin-main"},
		{"Feature/X", "feature-x"},
		{"feat: bad name?", "featbadname"},
		{"v1.0.0", "v1.0.0"},
		{"../evil", "evil"},
		{"a..b", "a.b"},
		{"", "task"},
		{"!!!", "task"},
		{"a-very-long-branch-name-that-goes-on-and-on", "a-very-long-branch-name"},
	}
	for _, tc := range cases {
		name := autoWorktreeBranch(project, tc.base)
		if !re.MatchString(name) {
			t.Errorf("autoWorktreeBranch(%q) = %q, does not match %s", tc.base, name, re)
		}
		if !validWorktreeBranch(name) {
			t.Errorf("autoWorktreeBranch(%q) = %q, not a valid branch name", tc.base, name)
		}
		if want := "yy/" + tc.slug + "-"; !strings.HasPrefix(name, want) {
			t.Errorf("autoWorktreeBranch(%q) = %q, want prefix %q", tc.base, name, want)
		}
	}
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		name := autoWorktreeBranch(project, "main")
		if seen[name] {
			t.Fatalf("autoWorktreeBranch repeated %q", name)
		}
		seen[name] = true
		runTestGit(t, project, "branch", name, "HEAD")
	}
	// /worktree new creates a worktree on an auto-named branch.
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "new")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" || !re.MatchString(c.worktreeBranch) {
		t.Fatalf("/worktree new: worktree=%q branch=%q texts=%q", c.worktree, c.worktreeBranch, tt.Texts())
	}
}

// TestWorktreeBases checks the base list: local branches first, then
// remote branches, remote HEAD left out, and a non-repository gives an
// empty list without an error.
func TestWorktreeBases(t *testing.T) {
	project := newGitProject(t)
	cur := runTestGit(t, project, "rev-parse", "--abbrev-ref", "HEAD")
	runTestGit(t, project, "branch", "feature")
	head := runTestGit(t, project, "rev-parse", "HEAD")
	runTestGit(t, project, "update-ref", "refs/remotes/origin/main", head)
	runTestGit(t, project, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	got := worktreeBases(project)
	want := []string{"feature", cur, "origin/main"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("worktreeBases = %q, want %q", got, want)
	}
	for _, b := range got {
		if strings.HasSuffix(b, "/HEAD") {
			t.Fatalf("worktreeBases listed a remote HEAD: %q", got)
		}
	}
	if got := worktreeBases(t.TempDir()); len(got) != 0 {
		t.Fatalf("worktreeBases outside a repository = %q, want empty", got)
	}
	if got := worktreeBases(""); len(got) != 0 {
		t.Fatalf("worktreeBases with no root = %q, want empty", got)
	}
}

// TestWorktreeMenuCreatesOnFirstSend drives the real interface: a new chat
// picks a new worktree from the composer's Local picker with base main,
// sends its first message, and the chat runs in a worktree on an
// auto-named branch under ~/.yy/worktrees/<sid>.
func TestWorktreeMenuCreatesOnFirstSend(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	base := runTestGit(t, project, "rev-parse", "--abbrev-ref", "HEAD")
	args, _ := json.Marshal(map[string]string{"path": "in-worktree.txt", "content": "hello"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "write_file", args: string(args)}},
		modelTurn{text: "written"},
	)
	yes := true
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: "auto",
		Projects: []projectConfig{{Name: "demo", Path: project, Trusted: &yes}},
	}
	a := newTestApp(t, cfg)
	a.projID.Set(1)
	a.newChat()
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	t.Cleanup(a.releaseSessionLocks)
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), tr("Local", "本地")) {
		t.Fatalf("the composer has no Local picker: %q", tt.Texts())
	}
	waitWorktreeMenuFacts(t, tt, a)
	if err := tt.Click(tr("Local", "本地")); err != nil {
		t.Fatalf("click the Local picker: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("New worktree…", "新建工作树…")); err != nil {
		t.Fatalf("click New worktree: %v", err)
	}
	tt.Frame()
	if err := tt.Click(base); err != nil {
		t.Fatalf("click base %s: %v", base, err)
	}
	tt.Frame()
	c := a.cur
	if c.pendingWorktree == nil || c.pendingWorktree.base != base {
		t.Fatalf("pending worktree = %+v, texts=%q", c.pendingWorktree, tt.Texts())
	}
	branch := c.pendingWorktree.branch.Peek()
	if !regexp.MustCompile(`^yy/` + regexp.QuoteMeta(base) + `-[0-9a-f]{8}$`).MatchString(branch) {
		t.Fatalf("pending branch = %q, want yy/%s-8hex", branch, base)
	}
	// The pending bar above the field names the base and the branch.
	if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, tr("New worktree · base ", "新建工作树 · 基线 ")+base) {
		t.Fatalf("no pending worktree bar: %q", texts)
	}
	if c.worktree != "" {
		t.Fatalf("the worktree was created before the first message: %q", c.worktree)
	}
	sendPrompt(t, tt, "create a file")
	waitTurnDone(t, tt, a, 2)
	if c.worktree == "" {
		t.Fatalf("no worktree was created on the first send: %q", tt.Texts())
	}
	if c.worktreeBranch != branch {
		t.Fatalf("worktree branch = %q, want the picked %q", c.worktreeBranch, branch)
	}
	wantDir, err := gitWorktreeDir(c.sid)
	if err != nil {
		t.Fatal(err)
	}
	if c.worktree != wantDir {
		t.Fatalf("worktree = %q, want %q", c.worktree, wantDir)
	}
	if info, err := os.Stat(wantDir); err != nil || !info.IsDir() {
		t.Fatalf("worktree folder: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(wantDir, "in-worktree.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != "hello" {
		t.Fatalf("file in worktree = %q (%v)", raw, err)
	}
	if _, err := os.Stat(filepath.Join(project, "in-worktree.txt")); err == nil {
		t.Fatal("the file landed in the project folder instead of the worktree")
	}
	if c.pendingWorktree != nil {
		t.Fatal("the pending worktree stayed after the worktree was created")
	}
	if m := c.store.MetaCopy(); m.Worktree != wantDir || m.WorktreeBranch != branch {
		t.Fatalf("meta worktree = %q branch %q", m.Worktree, m.WorktreeBranch)
	}
}

// TestWorktreeMenuNeedsGitProject checks a non-git project cannot pick a
// new worktree: the menu item is disabled with the reason, and a pending
// worktree that reaches send is refused with the draft kept and nothing
// sent.
func TestWorktreeMenuNeedsGitProject(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	tt.Frame()
	waitWorktreeMenuFacts(t, tt, a)
	if err := tt.Click(tr("Local", "本地")); err != nil {
		t.Fatalf("click the Local picker: %v", err)
	}
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, tr("New worktree…", "新建工作树…")) || !strings.Contains(texts, tr("Needs a git project", "需要 git 项目")) {
		t.Fatalf("no disabled reason for a non-git project: %q", texts)
	}
	_ = tt.Click(tr("New worktree…", "新建工作树…"))
	tt.Frame()
	if a.cur.pendingWorktree != nil {
		t.Fatalf("a pending worktree was picked outside git: %+v", a.cur.pendingWorktree)
	}
	// A pending worktree on a non-git chat (say the repository went away
	// after picking) fails at send: nothing sent, the draft and the
	// choice stay.
	a.cur.pendingWorktree = &pendingWorktree{base: "HEAD", branch: ui.NewSignal("yy/task-12345678")}
	a.syncWorktreePending()
	a.draft.Set("keep this draft")
	turnsBefore := len(a.turns.Peek())
	a.send()
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if a.cur.worktree != "" {
		t.Fatalf("a worktree was created outside git: %q", a.cur.worktree)
	}
	if got := len(a.turns.Peek()); got != turnsBefore {
		t.Fatalf("the message was sent although the worktree failed: %d turns, want %d", got, turnsBefore)
	}
	if got := a.draft.Peek(); got != "keep this draft" {
		t.Fatalf("the draft was dropped after the failed worktree: %q", got)
	}
	if a.cur.pendingWorktree == nil {
		t.Fatal("the pending worktree was dropped after the failed create")
	}
	if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, "git") {
		t.Fatalf("the failure is not shown: %q", texts)
	}
}
