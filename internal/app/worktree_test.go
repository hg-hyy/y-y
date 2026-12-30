package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/yyhome"
)

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func newGitProject(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	runTestGit(t, dir, "init", "-q")
	runTestGit(t, dir, "config", "user.email", "test@example.com")
	runTestGit(t, dir, "config", "user.name", "Test")
	runTestGit(t, dir, "config", "commit.gpgsign", "false")
	runTestGit(t, dir, "commit", "--allow-empty", "-q", "-m", "init")
	return dir
}

// TestWorktreeChatParallel checks /worktree puts a chat in its own git
// worktree on a new branch: tools write there instead of the project folder,
// the worktree is saved in meta and restored after a restart, and deleting
// the chat removes the worktree and the branch.
func TestWorktreeChatParallel(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	// A dependent chat keeps the project folder as before.
	cleanup := func() {}
	defer cleanup()
	args, _ := json.Marshal(map[string]string{"path": "in-worktree.txt", "content": "hello"})
	fm, baseURL := newFakeModel(t,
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
	tt.Frame()
	c := a.cur
	a.worktreeCommand("/worktree", "feat-x")
	waitWorktreeIdle(t, tt, a)
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	if info, err := os.Stat(c.worktree); err != nil || !info.IsDir() {
		t.Fatalf("worktree folder: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-x"); !strings.Contains(out, "feat-x") {
		t.Fatalf("branch feat-x was not created: %q", out)
	}
	// Tools write inside the worktree, not the project folder.
	sendPrompt(t, tt, "create a file")
	// The /worktree notice added two turns of its own, so the reply is the
	// fourth turn.
	waitTurnDone(t, tt, a, 4)
	raw, err := os.ReadFile(filepath.Join(c.worktree, "in-worktree.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != "hello" {
		t.Fatalf("file in worktree = %q (%v)", raw, err)
	}
	if _, err := os.Stat(filepath.Join(project, "in-worktree.txt")); err == nil {
		t.Fatal("the file landed in the project folder instead of the worktree")
	}
	// The choice is written to meta.json and restored with the chat.
	m := a.cur.store.MetaCopy()
	if m.Worktree != c.worktree || m.WorktreeBranch != "feat-x" {
		t.Fatalf("meta worktree = %q branch %q", m.Worktree, m.WorktreeBranch)
	}
	b := newTestApp(t, cfg)
	var restored *conversation
	for _, x := range b.convs.Peek() {
		if x.sid == c.sid {
			restored = x
		}
	}
	if restored == nil || restored.worktree != c.worktree || restored.worktreeBranch != "feat-x" {
		t.Fatalf("restored chat = %+v, want worktree %q", restored, c.worktree)
	}
	_ = fm

	// Deleting the chat removes the worktree and the branch when they hold
	// nothing unmerged or uncommitted. The tool left in-worktree.txt
	// untracked, so clear it first; a dirty or unmerged worktree is kept and
	// covered by TestDeleteChatKeepsRiskyWorktree.
	wtPath := c.worktree
	if err := os.Remove(filepath.Join(wtPath, "in-worktree.txt")); err != nil {
		t.Fatalf("clear the untracked file before deleting the chat: %v", err)
	}
	a.deleteConversation(c)
	if _, err := os.Stat(wtPath); err == nil {
		t.Fatalf("worktree folder %s still exists after deleting the chat", wtPath)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-x"); strings.Contains(out, "feat-x") {
		t.Fatalf("branch feat-x still exists after deleting the chat: %q", out)
	}
	if out := runTestGit(t, project, "worktree", "list", "--porcelain"); strings.Contains(strings.ReplaceAll(out, "\\", "/"), filepath.ToSlash(wtPath)) {
		t.Fatalf("git still lists the removed worktree: %s", out)
	}
}

// TestWorktreeNeedsGitProject checks /worktree explains itself and changes
// nothing for a chat outside a git repository.
func TestWorktreeNeedsGitProject(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	tt.Frame()
	a.worktreeCommand("/worktree", "feat")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if a.cur.worktree != "" {
		t.Fatalf("a worktree was set outside git: %q", a.cur.worktree)
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "git") {
		t.Fatalf("no explanation about git: %q", tt.Texts())
	}
	// An invalid branch name is refused before touching git.
	project := newGitProject(t)
	a.cfg.Projects = []projectConfig{{Name: "p", Path: project, Trusted: &yes}}
	a.projID.Set(1)
	a.newChat()
	a.worktreeCommand("/worktree", "-bad name")
	waitWorktreeIdle(t, tt, a)
	if a.cur.worktree != "" {
		t.Fatalf("invalid branch made a worktree: %q", a.cur.worktree)
	}
	_ = context.Background()
}

// TestWorktreeExplorerFollowsWorktree checks the file explorer follows the
// chat into its worktree and back to the project folder when the worktree is
// removed.
func TestWorktreeExplorerFollowsWorktree(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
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
	a.loadDir(project)
	tt.Frame()

	c := a.cur
	a.worktreeCommand("/worktree", "feat-explorer")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	if got := a.dirPath.Peek(); got != c.worktree {
		t.Fatalf("the explorer shows %q, want the worktree %q", got, c.worktree)
	}
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree != "" {
		t.Fatalf("the worktree stayed: %q", c.worktree)
	}
	if got := a.dirPath.Peek(); got != project {
		t.Fatalf("the explorer shows %q, want the project folder %q", got, project)
	}
}

// newWorktreeApp builds an app with one git project chat and returns its
// tester, for the worktree command and dialog tests.
func newWorktreeApp(t *testing.T, project string) (*app, *ui.Tester) {
	t.Helper()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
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
	t.Cleanup(tt.Close)
	t.Cleanup(a.releaseSessionLocks)
	tt.Frame()
	return a, tt
}

// TestWorktreeOffRefusesUnmergedAndDirty checks /worktree off without --force
// refuses while the worktree has uncommitted changes or the branch has commits
// not merged into the project's HEAD, keeps the worktree and branch, and
// removes both with --force.
func TestWorktreeOffRefusesUnmergedAndDirty(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-u")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	dir := c.worktree
	// An uncommitted change blocks the plain off.
	writeTestFile(t, filepath.Join(dir, "draft.txt"), "not committed\n")
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("a worktree with uncommitted changes was removed: %v", err)
	}
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, tr("uncommitted change", "未提交的改动")) || !strings.Contains(texts, "--force") {
		t.Fatalf("no uncommitted-changes refusal: %q", texts)
	}
	if c.worktree == "" {
		t.Fatal("the chat lost its worktree after the refusal")
	}
	// Committed, the branch now has an unmerged commit: still blocked.
	runTestGit(t, dir, "add", "draft.txt")
	runTestGit(t, dir, "commit", "-q", "-m", "draft")
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("a worktree with an unmerged commit was removed: %v", err)
	}
	texts = strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, tr("not merged into the project's current HEAD", "未合并到项目当前 HEAD")) {
		t.Fatalf("no unmerged-commits refusal: %q", texts)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-u"); !strings.Contains(out, "feat-u") {
		t.Fatalf("branch gone after the refusal: %q", out)
	}
	// --force discards both.
	a.worktreeCommand("/worktree", "off --force")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree != "" {
		t.Fatalf("force off left the worktree: %q", c.worktree)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatalf("worktree folder %s survived off --force", dir)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-u"); strings.Contains(out, "feat-u") {
		t.Fatalf("branch feat-u survived off --force: %q", out)
	}
}

// TestWorktreeFromBase checks /worktree <branch> <base> starts the new branch
// at the named tag or revision instead of HEAD, records the base in meta,
// refuses a missing base before touching git, and clean off still removes it.
func TestWorktreeFromBase(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	runTestGit(t, project, "tag", "v1")
	writeTestFile(t, filepath.Join(project, "later.txt"), "later\n")
	runTestGit(t, project, "add", "later.txt")
	runTestGit(t, project, "commit", "-q", "-m", "second")
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.ensureStore(c)
	a.worktreeCommand("/worktree", "feat-old v1")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" || c.worktreeBranch != "feat-old" || c.worktreeBase != "v1" {
		t.Fatalf("worktree = %q branch=%q base=%q, want feat-old from v1", c.worktree, c.worktreeBranch, c.worktreeBase)
	}
	if got, want := runTestGit(t, c.worktree, "rev-parse", "HEAD"), runTestGit(t, project, "rev-parse", "v1"); got != want {
		t.Fatalf("worktree HEAD = %s, want the v1 commit %s", got, want)
	}
	if _, err := os.Stat(filepath.Join(c.worktree, "later.txt")); err == nil {
		t.Fatal("the worktree has a file committed after the base v1")
	}
	if m := c.store.MetaCopy(); m.WorktreeBase != "v1" {
		t.Fatalf("meta worktree base = %q, want v1", m.WorktreeBase)
	}
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	if c.worktree != "" {
		t.Fatalf("clean worktree was not removed: %q", c.worktree)
	}
	// A base that does not exist is refused before git creates anything.
	a.worktreeCommand("/worktree", "feat-bad nope")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree != "" {
		t.Fatalf("a worktree was made from a missing base: %q", c.worktree)
	}
	if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, tr("Base not found in this repository", "仓库中找不到该基线")) {
		t.Fatalf("no missing-base refusal: %q", texts)
	}
	// A revision expression works as the base too.
	a.worktreeCommand("/worktree", "feat-prev HEAD~1")
	waitWorktreeIdle(t, tt, a)
	if c.worktree == "" || c.worktreeBase != "HEAD~1" {
		t.Fatalf("worktree from HEAD~1 = %q base %q", c.worktree, c.worktreeBase)
	}
	if got, want := runTestGit(t, c.worktree, "rev-parse", "HEAD"), runTestGit(t, project, "rev-parse", "HEAD~1"); got != want {
		t.Fatalf("worktree HEAD = %s, want HEAD~1 %s", got, want)
	}
}

// TestWorktreeList checks /worktree list names every worktree on this machine
// with its branch and state, names orphan folders under the worktrees folder,
// and drops a worktree once it is removed.
func TestWorktreeList(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	a.worktreeCommand("/worktree", "list")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), tr("No chat on this machine works in a git worktree.", "本机没有聊天在使用独立工作树。")) {
		t.Fatalf("empty list text missing: %q", tt.Texts())
	}
	a.worktreeCommand("/worktree", "feat-a")
	waitWorktreeIdle(t, tt, a)
	c1 := a.cur
	a.newChat()
	a.worktreeCommand("/worktree", "feat-b")
	waitWorktreeIdle(t, tt, a)
	c2 := a.cur
	// An orphan folder under ~/.yy/worktrees is named too.
	base, err := yyhome.ResolveDir("worktrees")
	if err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(base, "orphan-dir")
	if err := os.MkdirAll(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	a.worktreeCommand("/worktree", "list")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{tr("Git worktrees on this machine:", "本机的独立工作树："), "feat-a", "feat-b", "orphan-dir", tr("not linked to a chat", "未关联到任何聊天")} {
		if !strings.Contains(texts, want) {
			t.Fatalf("worktree list missing %q: %q", want, texts)
		}
	}
	// Removing one chat's worktree takes it off the list.
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	if c2.worktree != "" {
		t.Fatalf("feat-b was not removed: %q", c2.worktree)
	}
	a.worktreeCommand("/worktree", "list")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	// Only the newest notice is checked: earlier turns still mention feat-b.
	turns := a.turns.Peek()
	last := turns[len(turns)-1].text.Peek()
	if strings.Contains(last, "feat-b") || !strings.Contains(last, "feat-a") {
		t.Fatalf("list after removing feat-b: %q", last)
	}
	if c1.worktree == "" {
		t.Fatal("feat-a worktree was lost")
	}
}

// TestWorktreeDialogEntry checks the explorer toolbar carries the worktree
// button, and the dialog creates a worktree from the branch and base fields,
// refuses to remove a dirty one without force, and force removes it.
func TestWorktreeDialogEntry(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	// The explorer lives in the right panel's Files tab.
	a.panel.Set(true)
	a.panelTab.Set(tabFiles)
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), tr("Worktree", "工作树")) {
		t.Fatalf("the explorer toolbar has no worktree button: %q", tt.Texts())
	}
	a.openWorktreeDialog()
	tt.Frame()
	a.wt.branch.Set("feat-ui")
	a.wt.base.Set("HEAD")
	a.wtCreate()
	tt.Frame()
	c := a.cur
	if c.worktree == "" || c.worktreeBranch != "feat-ui" {
		t.Fatalf("dialog create: worktree=%q branch=%q note=%q", c.worktree, c.worktreeBranch, a.wt.note.Get())
	}
	if got := a.wt.state.Get(); !strings.Contains(got, "feat-ui") {
		t.Fatalf("dialog state after create = %q, want the new worktree named", got)
	}
	if !a.wt.open.Get() {
		t.Fatal("the dialog closed after creating the worktree")
	}
	// An uncommitted change blocks the plain remove and shows the refusal.
	writeTestFile(t, filepath.Join(c.worktree, "wip.txt"), "wip\n")
	a.wtRemove(false)
	if c.worktree == "" {
		t.Fatal("the dialog removed a worktree with uncommitted changes without force")
	}
	if note := a.wt.note.Get(); !strings.Contains(note, "--force") {
		t.Fatalf("dialog note = %q, want the refusal naming --force", note)
	}
	if !a.wt.risky.Get() {
		t.Fatal("the risky flag was not set by the refusal")
	}
	a.wtRemove(true)
	if c.worktree != "" {
		t.Fatalf("force remove left the worktree: %q", c.worktree)
	}
	if got := a.wt.state.Get(); got != "" {
		t.Fatalf("dialog state after remove = %q, want the create form", got)
	}
}

// TestWorktreeRiskUnknownValues checks the risk checks fail closed: when git
// cannot answer (broken or missing repository) they return -1 (unknown)
// instead of 0 (nothing to lose), while a folder that is already gone has
// nothing left to lose and counts as clean.
func TestWorktreeRiskUnknownValues(t *testing.T) {
	notRepo := t.TempDir()
	if got := worktreeUnmerged("", "feat"); got != -1 {
		t.Fatalf("worktreeUnmerged with no repo = %d, want -1", got)
	}
	if got := worktreeUnmerged(notRepo, "feat"); got != -1 {
		t.Fatalf("worktreeUnmerged outside a repo = %d, want -1", got)
	}
	if got := worktreeUnmerged(notRepo, ""); got != 0 {
		t.Fatalf("worktreeUnmerged with no branch = %d, want 0", got)
	}
	if got := worktreeDirty(filepath.Join(t.TempDir(), "missing")); got != 0 {
		t.Fatalf("worktreeDirty on a missing folder = %d, want 0", got)
	}
	if got := worktreeDirty(notRepo); got != -1 {
		t.Fatalf("worktreeDirty outside a repo = %d, want -1", got)
	}
	if got := worktreeDirty(""); got != 0 {
		t.Fatalf("worktreeDirty with no folder = %d, want 0", got)
	}
}

// TestWorktreeOffRefusesWhenGitCannotTell checks /worktree off refuses a
// worktree whose state git cannot check (the repository is broken) without
// --force, keeps folder and branch, and names the failed check.
func TestWorktreeOffRefusesWhenGitCannotTell(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-broken")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	dir := c.worktree
	// Break the repository: git can no longer tell what the branch or the
	// worktree hold.
	if err := os.Rename(filepath.Join(project, ".git"), filepath.Join(project, ".git-broken")); err != nil {
		t.Skipf("cannot rename .git: %v", err)
	}
	defer os.Rename(filepath.Join(project, ".git-broken"), filepath.Join(project, ".git"))
	if unmerged, dirty := a.worktreeRisk(c); unmerged >= 0 || dirty >= 0 {
		t.Fatalf("worktreeRisk on a broken repo = (%d, %d), want both unknown (<0)", unmerged, dirty)
	}
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("a worktree whose state git cannot check was removed: %v", err)
	}
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, tr("could not check", "无法检查")) || !strings.Contains(texts, "--force") {
		t.Fatalf("no unknown-state refusal: %q", texts)
	}
	if c.worktree == "" {
		t.Fatal("the chat lost its worktree after the refusal")
	}
	// The list shows the unknown state instead of claiming nothing unmerged.
	list := a.worktreeListText()
	if !strings.Contains(list, tr("could not check", "无法检查")) {
		t.Fatalf("worktree list hides the unknown state: %q", list)
	}
	// --force still removes the folder.
	a.worktreeCommand("/worktree", "off --force")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if _, err := os.Stat(dir); err == nil {
		t.Fatalf("worktree folder %s survived off --force", dir)
	}
}

// TestDeleteChatKeepsRiskyWorktree checks deleting a chat does not drop
// unmerged work: a worktree with an unmerged commit or uncommitted changes
// keeps its folder and branch, and /worktree list names the folder as no
// longer linked to a chat.
func TestDeleteChatKeepsRiskyWorktree(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-keep")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	dir := c.worktree
	writeTestFile(t, filepath.Join(dir, "work.txt"), "keep me\n")
	runTestGit(t, dir, "add", "work.txt")
	runTestGit(t, dir, "commit", "-q", "-m", "unmerged work")
	a.deleteConversation(c)
	tt.Frame()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("deleting the chat removed a worktree with an unmerged commit: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-keep"); !strings.Contains(out, "feat-keep") {
		t.Fatalf("deleting the chat dropped the unmerged branch: %q", out)
	}
	list := a.worktreeListText()
	if !strings.Contains(list, tr("not linked to a chat", "未关联到任何聊天")) || !strings.Contains(list, filepath.Base(dir)) {
		t.Fatalf("the kept worktree is not listed as unowned: %q", list)
	}
	// A dirty worktree is kept too.
	a.projID.Set(1)
	a.newChat()
	c2 := a.cur
	a.worktreeCommand("/worktree", "feat-dirty")
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c2.worktree == "" {
		t.Fatalf("second worktree was not created: %q", tt.Texts())
	}
	dir2 := c2.worktree
	writeTestFile(t, filepath.Join(dir2, "draft.txt"), "not committed\n")
	a.deleteConversation(c2)
	tt.Frame()
	if _, err := os.Stat(dir2); err != nil {
		t.Fatalf("deleting the chat removed a dirty worktree: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", "feat-dirty"); !strings.Contains(out, "feat-dirty") {
		t.Fatalf("deleting the chat dropped the dirty worktree's branch: %q", out)
	}
}
