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

	// Deleting the chat removes the worktree and the branch.
	wtPath := c.worktree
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
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	if got := a.dirPath.Peek(); got != c.worktree {
		t.Fatalf("the explorer shows %q, want the worktree %q", got, c.worktree)
	}
	a.worktreeCommand("/worktree", "off")
	tt.Frame()
	if c.worktree != "" {
		t.Fatalf("the worktree stayed: %q", c.worktree)
	}
	if got := a.dirPath.Peek(); got != project {
		t.Fatalf("the explorer shows %q, want the project folder %q", got, project)
	}
}
