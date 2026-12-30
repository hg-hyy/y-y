package app

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/tools"
)

// pumpDiffLand pumps frames until the Diff tab's background read lands:
// its revision moves past before.
func pumpDiffLand(t *testing.T, tt *ui.Tester, a *app, before int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for a.diffRev.Peek() == before {
		if !time.Now().Before(deadline) {
			tt.Frame()
			t.Fatalf("the Diff tab's background read never landed")
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}

// setDiffSourceWait picks a Diff source and waits for its background read.
func setDiffSourceWait(t *testing.T, tt *ui.Tester, a *app, sel gitDiffSelection) {
	t.Helper()
	before := a.diffRev.Peek()
	a.setDiffSource(sel)
	pumpDiffLand(t, tt, a, before)
}

// clickDiffSource picks a source from the open menu and waits for its
// background read.
func clickDiffSource(t *testing.T, tt *ui.Tester, a *app, label string) {
	t.Helper()
	before := a.diffRev.Peek()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %s: %v", label, err)
	}
	pumpDiffLand(t, tt, a, before)
}

// TestDiffGitSource drives the source picker in the Diff tab: unstaged
// shows a modified and a new file with their +N -M counts and renders the
// selected one; staged shows what was added; against HEAD shows every
// change; a branch source with nothing ahead shows the empty state; and
// This chat brings the chat's own (empty) list back.
func TestDiffGitSource(t *testing.T) {
	project := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(project, "mod.txt"), "one\ntwo\nthree\n")
	writeTestFile(t, filepath.Join(project, "keep.txt"), "keep\n")
	runTestGit(t, project, "add", "-A")
	runTestGit(t, project, "commit", "-q", "-m", "base")
	writeTestFile(t, filepath.Join(project, "mod.txt"), "one\n2\nthree\n")
	writeTestFile(t, filepath.Join(project, "new.txt"), "fresh\n")
	runTestGit(t, project, "add", "-N", "new.txt")

	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, project, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if sel := a.diffGitSig().Peek(); sel.src != srcChat {
		t.Fatalf("the panel starts on %+v, want this chat", sel)
	}
	if !tt.HasText(tr("This chat", "本次聊天")) {
		t.Fatalf("no source button: %q", tt.Texts())
	}
	if !tt.HasText(tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")) {
		t.Fatalf("the chat's empty state = %q", tt.Texts())
	}

	// The source menu lists the chat and the git sources of the project.
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		tr("Unstaged", "未暂存"), tr("Staged", "已暂存"),
		tr("Against HEAD", "对 HEAD"), tr("Against branch…", "对分支…"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the source menu lacks %q: %q", want, tt.Texts())
		}
	}

	// Unstaged: one modified file and one intent-to-add new file.
	clickDiffSource(t, tt, a, tr("Unstaged", "未暂存"))
	if sel := a.diffGitSig().Peek(); sel.src != srcUnstaged {
		t.Fatalf("source = %+v, want unstaged", sel)
	}
	list := a.diffChanges.Peek()
	if len(list) != 2 {
		t.Fatalf("unstaged changes = %+v, want 2 files", list)
	}
	byName := map[string]diffChange{}
	for _, c := range list {
		byName[c.Name] = c
	}
	mod := byName["mod.txt"]
	if mod.Action != "Updated" || mod.Add != 1 || mod.Del != 1 ||
		mod.Old != "one\ntwo\nthree\n" || mod.New != "one\n2\nthree\n" {
		t.Fatalf("mod.txt = %+v, want Updated +1 -1", mod)
	}
	// git reports the repository root in its canonical long form, which on
	// Windows can differ from the short 8.3 form t.TempDir() returns.
	root := tools.GitRoot(project)
	if root == "" {
		t.Fatal("the test project is not a git work tree")
	}
	if mod.ID != "git:"+diffPathKey(mod.Path) || mod.Path != filepath.Join(root, "mod.txt") {
		t.Fatalf("mod.txt id/path = %q %q, want a git change at %q", mod.ID, mod.Path, filepath.Join(root, "mod.txt"))
	}
	nw := byName["new.txt"]
	if nw.Action != "Created" || nw.Add != 1 || nw.Del != 0 || nw.Old != "" || nw.New != "fresh\n" {
		t.Fatalf("new.txt = %+v, want Created +1", nw)
	}
	if !tt.HasText("2 files, +2 -1") {
		t.Fatalf("the summary line is missing: %q", tt.Texts())
	}
	if !tt.HasText("+1") || !tt.HasText("-1") || !tt.HasText("+2") {
		t.Fatalf("the +N -M counts are missing: %q", tt.Texts())
	}
	if a.diffState == nil || a.diffState.Old.String() != "one\ntwo\nthree\n" ||
		a.diffState.New.String() != "one\n2\nthree\n" {
		t.Fatalf("the viewer shows %+v, want mod.txt compared", a.diffState)
	}
	if !tt.HasText(tr("Unstaged", "未暂存")) {
		t.Fatalf("the detail header does not name the source: %q", tt.Texts())
	}
	if err := tt.Click("new.txt"); err != nil {
		t.Fatalf("click the new.txt row: %v", err)
	}
	tt.Frame()
	if a.diffSel.Peek() != nw.ID || a.diffState == nil || a.diffState.Old.String() != "" ||
		a.diffState.New.String() != "fresh\n" {
		t.Fatalf("the viewer after picking new.txt = %+v (sel %q)", a.diffState, a.diffSel.Peek())
	}

	// Staged: the two added files, not the unstaged change to keep.txt.
	runTestGit(t, project, "add", "mod.txt", "new.txt")
	writeTestFile(t, filepath.Join(project, "keep.txt"), "kept\n")
	if err := tt.Click(tr("Unstaged", "未暂存")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, tr("Staged", "已暂存"))
	if sel := a.diffGitSig().Peek(); sel.src != srcStaged {
		t.Fatalf("source = %+v, want staged", sel)
	}
	list = a.diffChanges.Peek()
	if len(list) != 2 {
		t.Fatalf("staged changes = %+v, want 2 files", list)
	}
	byName = map[string]diffChange{}
	for _, c := range list {
		byName[c.Name] = c
	}
	if mod := byName["mod.txt"]; mod.Action != "Updated" || mod.Add != 1 || mod.Del != 1 {
		t.Fatalf("staged mod.txt = %+v, want Updated +1 -1", mod)
	}
	if nw := byName["new.txt"]; nw.Action != "Created" || nw.New != "fresh\n" || nw.Add != 1 {
		t.Fatalf("staged new.txt = %+v, want Created +1", nw)
	}
	if _, ok := byName["keep.txt"]; ok {
		t.Fatal("staged changes include the unstaged edit to keep.txt")
	}

	// Against HEAD: every change, staged and unstaged.
	if err := tt.Click(tr("Staged", "已暂存")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, tr("Against HEAD", "对 HEAD"))
	if sel := a.diffGitSig().Peek(); sel.src != srcHead {
		t.Fatalf("source = %+v, want against HEAD", sel)
	}
	list = a.diffChanges.Peek()
	if len(list) != 3 {
		t.Fatalf("changes against HEAD = %+v, want 3 files", list)
	}
	byName = map[string]diffChange{}
	for _, c := range list {
		byName[c.Name] = c
	}
	if keep := byName["keep.txt"]; keep.Action != "Updated" || keep.Old != "keep\n" || keep.New != "kept\n" {
		t.Fatalf("keep.txt against HEAD = %+v, want keep to kept", keep)
	}
	if !tt.HasText("HEAD") {
		t.Fatalf("the detail header does not name HEAD: %q", tt.Texts())
	}
	if got := a.diffSourceScope(); got != "HEAD" {
		t.Fatalf("the HEAD source scope = %q, want HEAD", got)
	}

	// Back to This chat: the chat's own changes again.
	if err := tt.Click(tr("Against HEAD", "对 HEAD")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, tr("This chat", "本次聊天"))
	if sel := a.diffGitSig().Peek(); sel.src != srcChat {
		t.Fatalf("source = %+v, want this chat", sel)
	}
	if list := a.diffChanges.Peek(); len(list) != 0 {
		t.Fatalf("the chat source shows %+v, want none", list)
	}
	if note := a.diffNoteSig().Peek(); note != "" {
		t.Fatalf("the chat source note = %q, want none", note)
	}
	if !tt.HasText(tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")) {
		t.Fatalf("the chat's empty state is back: %q", tt.Texts())
	}

	// Against a branch: the current branch has nothing ahead of it.
	cur := runTestGit(t, project, "rev-parse", "--abbrev-ref", "HEAD")
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("Against branch…", "对分支…")); err != nil {
		t.Fatalf("click Against branch: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, cur)
	if sel := a.diffGitSig().Peek(); sel.src != srcRef || sel.ref != cur {
		t.Fatalf("source = %+v, want against %s", sel, cur)
	}
	if list := a.diffChanges.Peek(); len(list) != 0 {
		t.Fatalf("changes against %s = %+v, want none", cur, list)
	}
	// With nothing to show the detail header is absent, so check the scope
	// the header would name for the branch source.
	if got := a.diffSourceScope(); got != cur+"...HEAD" {
		t.Fatalf("the branch source scope = %q, want %q", got, cur+"...HEAD")
	}
	if !tt.HasText(tr("No changes to show for this source.", "该来源没有改动。")) {
		t.Fatalf("the git empty state = %q", tt.Texts())
	}
}

// TestDiffGitSourceNonRepo: in a project that is not a git repository the
// source menu lists only This chat, and loading a git source says so.
func TestDiffGitSourceNonRepo(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("This chat", "本次聊天")) {
		t.Fatalf("the menu has no This chat item: %q", tt.Texts())
	}
	for _, absent := range []string{
		tr("Unstaged", "未暂存"), tr("Staged", "已暂存"),
		tr("Against HEAD", "对 HEAD"), tr("Against branch…", "对分支…"),
	} {
		if tt.HasText(absent) {
			t.Errorf("a non-git project lists %q in the source menu", absent)
		}
	}
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcUnstaged}, ""); !errors.Is(err, errGitNotRepo) {
		t.Fatalf("loadGitDiffChanges outside git = %v, want errGitNotRepo", err)
	}
	if msg := gitDiffErrText(errGitNotRepo); !strings.Contains(msg, "not a git repository") {
		t.Fatalf("not-a-repo message = %q", msg)
	}
}

// TestDiffGitSourceUnborn: a repository with no commits answers Against
// HEAD with the no-commits notice instead of an error or a crash.
func TestDiffGitSourceUnborn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	runTestGit(t, dir, "init", "-q")
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, tr("Against HEAD", "对 HEAD"))
	if sel := a.diffGitSig().Peek(); sel.src != srcHead {
		t.Fatalf("source = %+v, want against HEAD", sel)
	}
	if list := a.diffChanges.Peek(); len(list) != 0 {
		t.Fatalf("an unborn repository listed %+v", list)
	}
	want := gitDiffErrText(errGitUnborn)
	if note := a.diffNoteSig().Peek(); note != want {
		t.Fatalf("note = %q, want %q", note, want)
	}
	if !tt.HasText(tr("This repository has no commits yet.", "仓库还没有提交。")) {
		t.Fatalf("the unborn notice is not shown: %q", tt.Texts())
	}
	if a.diffState != nil {
		t.Fatalf("an unborn repository made a diff viewer: %+v", a.diffState)
	}
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcHead}, ""); !errors.Is(err, errGitUnborn) {
		t.Fatalf("loadGitDiffChanges on an unborn repository = %v, want errGitUnborn", err)
	}
}

// TestWorktreeDiffAgainstBase: a chat in a worktree that commits a file
// shows it under Worktree vs <base>, read inside the worktree; the chat's
// own changes stay empty, so the two sources do not mix.
func TestWorktreeDiffAgainstBase(t *testing.T) {
	project := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(project, "base.txt"), "base\n")
	runTestGit(t, project, "add", "-A")
	runTestGit(t, project, "commit", "-q", "-m", "base")
	base := runTestGit(t, project, "rev-parse", "--abbrev-ref", "HEAD")
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-wt "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" || c.worktreeBase != base {
		t.Fatalf("worktree=%q base=%q, want a worktree from %s", c.worktree, c.worktreeBase, base)
	}
	writeTestFile(t, filepath.Join(c.worktree, "wt.txt"), "hello\n")
	runTestGit(t, c.worktree, "add", "wt.txt")
	runTestGit(t, c.worktree, "commit", "-q", "-m", "wt commit")

	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	item := tr("Worktree vs ", "工作树 vs ") + base
	if !tt.HasText(item) {
		t.Fatalf("the source menu lacks %q: %q", item, tt.Texts())
	}
	clickDiffSource(t, tt, a, item)
	if sel := a.diffGitSig().Peek(); sel.src != srcWorktreeBase {
		t.Fatalf("source = %+v, want the worktree source", sel)
	}
	list := a.diffChanges.Peek()
	if len(list) != 1 {
		t.Fatalf("worktree changes = %+v, want wt.txt", list)
	}
	ch := list[0]
	if ch.Name != "wt.txt" || ch.Action != "Created" || ch.Add != 1 || ch.Old != "" || ch.New != "hello\n" {
		t.Fatalf("wt.txt = %+v, want Created +1", ch)
	}
	if ch.Path != filepath.Join(c.worktree, "wt.txt") || !strings.HasPrefix(ch.ID, "git:") {
		t.Fatalf("wt.txt path/id = %q %q, want the file inside the worktree", ch.Path, ch.ID)
	}
	if !tt.HasText(base + "...HEAD") {
		t.Fatalf("the detail header lacks %s...HEAD: %q", base, tt.Texts())
	}
	if a.diffState == nil || a.diffState.Old.String() != "" || a.diffState.New.String() != "hello\n" {
		t.Fatalf("the viewer shows %+v, want wt.txt created", a.diffState)
	}

	// Back to the chat's own changes: nothing from git leaks in.
	if err := tt.Click(item); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, tr("This chat", "本次聊天"))
	if sel := a.diffGitSig().Peek(); sel.src != srcChat {
		t.Fatalf("source = %+v, want this chat", sel)
	}
	if list := a.diffChanges.Peek(); len(list) != 0 {
		t.Fatalf("the chat source picked up git changes: %+v", list)
	}
}

// TestDiffSourceResetsPerChat: opening another chat puts the Diff tab back
// on the chat's own changes; a git source picked in one chat is not
// remembered when coming back to it.
func TestDiffSourceResetsPerChat(t *testing.T) {
	project := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(project, "a.txt"), "a\n")
	runTestGit(t, project, "add", "-A")
	runTestGit(t, project, "commit", "-q", "-m", "base")
	a, tt := newWorktreeApp(t, project)
	c1 := a.cur
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	a.showDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	if err := tt.Click(tr("This chat", "本次聊天")); err != nil {
		t.Fatalf("click the source button: %v", err)
	}
	tt.Frame()
	clickDiffSource(t, tt, a, tr("Unstaged", "未暂存"))
	if a.diffGitSig().Peek().src != srcUnstaged {
		t.Fatalf("source = %+v, want unstaged", a.diffGitSig().Peek())
	}

	c2 := a.newConversationIn(c1.proj)
	a.openConversation(c2)
	waitDiff(t, tt, "the new chat's own changes", func() bool {
		return a.diffGitSig().Peek().src == srcChat && len(a.diffChanges.Peek()) == 0
	})
	if sel := a.diffGitSig().Peek(); sel.src != srcChat {
		t.Fatalf("source after opening another chat = %+v, want this chat", sel)
	}
	if note := a.diffNoteSig().Peek(); note != "" {
		t.Fatalf("note after opening another chat = %q, want none", note)
	}
	if !tt.HasText(tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")) {
		t.Fatalf("the new chat's diff tab = %q", tt.Texts())
	}

	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcStaged})
	if a.diffGitSig().Peek().src != srcStaged {
		t.Fatalf("source = %+v, want staged", a.diffGitSig().Peek())
	}
	a.openConversation(c1)
	tt.Frame()
	if sel := a.diffGitSig().Peek(); sel.src != srcChat {
		t.Fatalf("source after coming back = %+v, want this chat", sel)
	}
}
