// Git worktrees for parallel chats: a chat can work in its own worktree on
// its own branch, so two chats in one repository do not overwrite each
// other's edits. Without a git project the command says so and the chat keeps
// working in the project folder as before.
package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"yy/internal/applog"
	"yy/internal/tools"
	"yy/internal/yyhome"
)

// gitWorktreeAdd is the git call createWorktree makes; a test replaces it
// to simulate a failing git worktree add that left a branch or a folder
// behind.
var gitWorktreeAdd = runGit

// gitWorktreeDir is where a chat's worktree lives:
// %USERPROFILE%\.yy\worktrees\<session id>.
func gitWorktreeDir(sid string) (string, error) {
	base, err := yyhome.ResolveDir("worktrees")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, sid), nil
}

// sameCleanPath compares two paths after cleaning them, ignoring case on
// Windows where the file system does.
func sameCleanPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// validWorktreeDir reports whether dir is the worktree folder yy keeps for
// session sid. meta.json can be rewritten by any shell, so a stored worktree
// path is never trusted as it is.
func validWorktreeDir(sid, dir string) bool {
	if strings.TrimSpace(sid) == "" || strings.TrimSpace(dir) == "" {
		return false
	}
	want, err := gitWorktreeDir(sid)
	if err != nil {
		return false
	}
	return sameCleanPath(want, dir)
}

// restoredWorktreeDir returns the worktree folder stored in meta.json when
// it is this chat's own worktree folder; anything else is dropped and logged
// instead of being trusted later.
func restoredWorktreeDir(sid, dir string) string {
	if dir == "" {
		return ""
	}
	if !validWorktreeDir(sid, dir) {
		applog.Printf("chat %s: ignoring worktree %q from meta.json: not this chat's worktree folder", sid, dir)
		return ""
	}
	return filepath.Clean(dir)
}

// restoredWorktreeBranch returns the branch stored in meta.json only when the
// worktree folder stored beside it is this chat's own.
func restoredWorktreeBranch(sid, dir, branch string) string {
	if !validWorktreeDir(sid, dir) {
		return ""
	}
	return branch
}

// runGit runs one git command in dir and returns its combined output.
func runGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	full := append([]string{"-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("git %s: %s", strings.Join(args, " "), text)
	}
	return text, nil
}

// validWorktreeBranch keeps a branch name to plain ref characters: the name
// is passed as an argument (never a shell), but a name like -f or .. would
// still be read by git as an option or a range.
func validWorktreeBranch(name string) bool {
	if name == "" || len(name) > 100 || strings.HasPrefix(name, "-") ||
		strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") ||
		strings.HasSuffix(name, ".") || strings.Contains(name, "..") ||
		strings.Contains(name, "@{") || strings.Contains(name, "\\") {
		return false
	}
	for _, r := range name {
		if r == ' ' || r == '\t' || r == '\n' || r == '~' || r == '^' || r == ':' ||
			r == '?' || r == '*' || r == '[' || r == '\x7f' || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// worktreeCommand answers /worktree: with no argument (or "status") it
// shows the chat's worktree, "list" lists every worktree on this machine,
// "off [--force]" removes the chat's worktree, and any other first word
// creates one on a new branch of that name, optionally from the base named
// second (a branch, tag or commit; HEAD when omitted). Removing a worktree
// whose branch still has unmerged commits, or whose folder has uncommitted
// changes, is refused unless --force is given.
func (a *app) worktreeCommand(cmd, arg string) {
	c := a.cur
	if c == nil {
		return
	}
	fields := strings.Fields(strings.TrimSpace(arg))
	head := ""
	if len(fields) > 0 {
		head = strings.ToLower(fields[0])
	}
	switch head {
	case "", "status":
		if c.worktree != "" && !validWorktreeDir(c.sid, c.worktree) {
			applog.Printf("chat %s: ignoring worktree %q from meta.json: not this chat's worktree folder", c.sid, c.worktree)
			c.worktree, c.worktreeBranch, c.worktreeBase = "", "", ""
			a.persistMeta(c)
		}
		if c.worktree == "" {
			a.notice(cmd, tr("This chat has no worktree yet: /worktree <branch> [base] creates one on a new branch of the project (from HEAD, or from the given branch, tag or commit), so parallel chats do not share the same files.",
				"当前聊天还没有独立工作树：/worktree <分支名> [基线] 会在项目的新分支上创建一个（默认从 HEAD，也可指定分支、标签或提交），避免并行聊天互相覆盖文件。"))
			return
		}
		a.notice(cmd, fmt.Sprintf(tr("This chat works in its own worktree: %s (branch %s, base %s). /worktree off removes it and returns to the project folder; /worktree list shows every worktree on this machine.",
			"当前聊天正在独立工作树中工作：%s（分支 %s，基线 %s）。/worktree off 会移除它并回到项目目录；/worktree list 列出本机的全部工作树。"), c.worktree, c.worktreeBranch, baseOrHEAD(c.worktreeBase)))
		return
	case "list", "ls":
		text := a.worktreeListText()
		if hint := a.worktreeCountHint(); hint != "" {
			text += "\n" + hint
		}
		a.notice(cmd, text)
		return
	case "new":
		if len(fields) > 2 {
			a.notice(cmd, tr("Usage: /worktree <branch> [base] · /worktree new [base] · /worktree list · /worktree off [--force]",
				"用法：/worktree <分支名> [基线] · /worktree new [基线] · /worktree list · /worktree off [--force]"))
			return
		}
		base := ""
		if len(fields) == 2 {
			base = fields[1]
		}
		root := ""
		if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
			root = tools.GitRoot(p.path)
		}
		branch := autoWorktreeBranch(root, baseOrHEAD(base))
		dir, err := a.createWorktree(c, branch, base)
		if err != nil {
			a.notice(cmd, err.Error())
			return
		}
		a.notice(cmd, fmt.Sprintf(tr("This chat now works in its own worktree: %s on branch %s (from %s). Files, snapshots and /undo follow it; deleting the chat removes the worktree and branch when they hold nothing unmerged or uncommitted.",
			"当前聊天改为在独立工作树中工作：%s（分支 %s，基线 %s）。文件、快照与 /undo 都跟随它；删除聊天时，若工作树与分支没有未合并或未提交的内容，会一并移除。"), dir, branch, baseOrHEAD(base)))
		return
	case "off", "remove":
		force := false
		for _, f := range fields[1:] {
			if f == "--force" || f == "-f" || strings.EqualFold(f, "force") {
				force = true
			}
		}
		if len(fields) > 1 && !force {
			a.notice(cmd, tr("Unknown option for /worktree off: use /worktree off, or /worktree off --force to discard unmerged work.",
				"/worktree off 的选项无法识别：请用 /worktree off，或用 /worktree off --force 丢弃未合并的工作。"))
			return
		}
		if c.worktree == "" {
			a.notice(cmd, tr("This chat has no worktree to remove.", "当前聊天没有可移除的工作树。"))
			return
		}
		if c.busy {
			a.notice(cmd, tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
			return
		}
		// A stored path that is not this chat's worktree folder is refused
		// and forgotten before any risk check runs git in it.
		if !validWorktreeDir(c.sid, c.worktree) {
			if err := a.removeWorktree(c); err != nil {
				a.persistMeta(c)
				a.notice(cmd, tr("Could not remove the worktree: ", "无法移除工作树：")+err.Error())
			}
			return
		}
		if !force {
			if msg, blocked := a.worktreeOffBlock(c); blocked {
				a.notice(cmd, msg)
				return
			}
		}
		dir, branch := c.worktree, c.worktreeBranch
		if err := a.removeWorktree(c); err != nil {
			a.persistMeta(c)
			a.notice(cmd, tr("Could not remove the worktree: ", "无法移除工作树：")+err.Error())
			return
		}
		a.persistMeta(c)
		a.followProject()
		a.notice(cmd, fmt.Sprintf(tr("Removed the worktree %s (branch %s); this chat works in the project folder again.", "已移除工作树 %s（分支 %s），当前聊天回到项目目录工作。"), dir, branch))
		return
	}
	if len(fields) > 2 {
		a.notice(cmd, tr("Usage: /worktree <branch> [base] · /worktree new [base] · /worktree list · /worktree off [--force]",
			"用法：/worktree <分支名> [基线] · /worktree new [基线] · /worktree list · /worktree off [--force]"))
		return
	}
	branch, base := fields[0], ""
	if len(fields) == 2 {
		base = fields[1]
	}
	dir, err := a.createWorktree(c, branch, base)
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	a.notice(cmd, fmt.Sprintf(tr("This chat now works in its own worktree: %s on branch %s (from %s). Files, snapshots and /undo follow it; deleting the chat removes the worktree and branch when they hold nothing unmerged or uncommitted.",
		"当前聊天改为在独立工作树中工作：%s（分支 %s，基线 %s）。文件、快照与 /undo 都跟随它；删除聊天时，若工作树与分支没有未合并或未提交的内容，会一并移除。"), dir, branch, baseOrHEAD(base)))
}

// createWorktree creates the chat's worktree on a new branch from base (HEAD
// when empty). Every check runs before git touches anything, and the error
// text is the sentence the person reads.
func (a *app) createWorktree(c *conversation, branch, base string) (string, error) {
	if c == nil {
		return "", fmt.Errorf("%s", tr("No chat is open.", "当前没有打开的聊天。"))
	}
	if c.side {
		return "", fmt.Errorf("%s", tr("A side chat is read-only and cannot have a worktree.", "侧栏对话是只读的，不能创建独立工作树。"))
	}
	if c.busy {
		return "", fmt.Errorf("%s", tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
	}
	if c.worktree != "" {
		return "", fmt.Errorf("%s", fmt.Sprintf(tr("This chat already works in a worktree (%s). Run /worktree off first.", "当前聊天已经在独立工作树中（%s），请先执行 /worktree off。"), c.worktree))
	}
	p := a.projectByID(c.proj)
	if p == nil || strings.TrimSpace(p.path) == "" {
		return "", fmt.Errorf("%s", tr("/worktree needs a git project: this chat is not under a project folder, so it keeps using the default workspace.", "/worktree 需要 git 项目：当前聊天不在项目目录下，会继续使用默认工作区。"))
	}
	root := tools.GitRoot(p.path)
	if root == "" {
		return "", fmt.Errorf("%s", tr("/worktree needs a git repository: this project folder is not one, so nothing changed.", "/worktree 需要 git 仓库：当前项目目录不是 git 仓库，未做任何改动。"))
	}
	branch = strings.TrimSpace(branch)
	if !validWorktreeBranch(branch) {
		return "", fmt.Errorf("%s", tr("That branch name is not valid: use plain letters, digits, '/', '-', '_' or '.', without spaces or '..'.", "分支名无效：只能使用字母、数字、'/'、'-'、'_' 或 '.'，不能包含空格或 '..'。"))
	}
	baseRef := "HEAD"
	if strings.TrimSpace(base) != "" {
		resolved, err := resolveWorktreeBase(root, base)
		if err != nil {
			return "", err
		}
		baseRef = resolved
	}
	dir, err := gitWorktreeDir(c.sid)
	if err != nil {
		return "", fmt.Errorf("%s", tr("Could not find the worktrees folder: ", "无法找到工作树目录：")+err.Error())
	}
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("%s", fmt.Sprintf(tr("A worktree folder already exists at %s; remove it first.", "工作树目录已存在：%s，请先移除。"), dir))
	}
	// The new branch starts at baseRef (HEAD unless the person named a
	// branch, tag or commit); existing branches are refused (-b) so the chat
	// never shares a branch's working state. When the call fails, whatever
	// it left behind (a branch it made, a worktree registration, a folder)
	// is rolled back; a branch that existed before is never touched.
	existed := worktreeBranchExists(root, branch)
	if out, err := gitWorktreeAdd(root, "worktree", "add", "-b", branch, dir, baseRef); err != nil {
		msg := out
		if msg == "" {
			msg = err.Error()
		}
		if rb := rollbackWorktreeAdd(c.sid, root, dir, branch, existed); rb != "" {
			msg += "; " + tr("rollback failed: ", "回滚失败：") + rb
		}
		return "", fmt.Errorf("%s", tr("Could not create the worktree: ", "无法创建工作树：")+msg)
	}
	c.worktree = dir
	c.worktreeBranch = branch
	c.worktreeBase = baseRef
	a.persistMeta(c)
	a.followProject()
	a.bumpWorktreeUI()
	if hint := a.worktreeCountHint(); hint != "" {
		a.toast(hint)
	}
	applog.Printf("worktree created for chat %s: %s (branch %s, base %s)", c.sid, dir, branch, baseRef)
	return dir, nil
}

// validWorktreeBase keeps a base ref reasonable: a branch, tag, remote ref or
// revision such as HEAD~1, never an option or a revision range.
func validWorktreeBase(name string) bool {
	if name == "" || len(name) > 200 || strings.HasPrefix(name, "-") {
		return false
	}
	if strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.Contains(name, "\\") {
		return false
	}
	for _, r := range name {
		if r == ' ' || r == '\t' || r == '\n' || r == ':' || r == '?' || r == '*' ||
			r == '[' || r == '\x7f' || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// resolveWorktreeBase checks that base names a commit in root and returns the
// ref to give git worktree add.
func resolveWorktreeBase(root, base string) (string, error) {
	base = strings.TrimSpace(base)
	if !validWorktreeBase(base) {
		return "", fmt.Errorf("%s", tr("That base is not valid: name a branch, tag or commit such as HEAD, main or v1.0.0.", "基线无效：请填写分支、标签或提交，例如 HEAD、main 或 v1.0.0。"))
	}
	if out, err := runGit(root, "rev-parse", "--verify", "--quiet", base+"^{commit}"); err != nil || strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("%s", fmt.Sprintf(tr("Base not found in this repository: %s", "仓库中找不到该基线：%s"), base))
	}
	return base, nil
}

// baseOrHEAD names the base a worktree was created from, HEAD when the chat
// recorded none (worktrees made before the base was stored).
func baseOrHEAD(base string) string {
	if strings.TrimSpace(base) == "" {
		return "HEAD"
	}
	return base
}

// removeWorktree force-removes a chat's worktree and the branch yy made for
// it, then clears the chat's fields; /worktree off and the dialog check
// worktreeOffBlock first and pass only with --force, and deleting a chat
// checks it too and keeps a worktree with unmerged commits, uncommitted
// changes or an unknown state (git failed) instead of removing it. A missing
// folder is not an error. A folder that is not this chat's own worktree
// folder is refused and forgotten: the path comes from meta.json, which any
// shell can rewrite.
func (a *app) removeWorktree(c *conversation) error {
	if c == nil || c.worktree == "" {
		return nil
	}
	dir, branch := c.worktree, c.worktreeBranch
	if !validWorktreeDir(c.sid, dir) {
		c.worktree, c.worktreeBranch = "", ""
		applog.Printf("chat %s: refused to remove worktree %q: not this chat's worktree folder", c.sid, dir)
		return fmt.Errorf("%s", fmt.Sprintf(tr("refusing to remove %s: it is not this chat's worktree folder", "拒绝删除 %s：它不是当前聊天的工作树目录"), dir))
	}
	var errs []string
	if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
		if root := tools.GitRoot(p.path); root != "" {
			if _, err := runGit(root, "worktree", "remove", "--force", dir); err != nil {
				// The folder may already be gone: prune the registry either way.
				_, _ = runGit(root, "worktree", "prune")
				if _, statErr := os.Stat(dir); statErr == nil {
					errs = append(errs, err.Error())
				}
			}
			if branch != "" {
				if _, err := runGit(root, "branch", "-D", branch); err != nil {
					errs = append(errs, err.Error())
				}
			}
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) == 0 {
		c.worktree = ""
		c.worktreeBranch = ""
		a.bumpWorktreeUI()
		return nil
	}
	// Keep the fields when something could not be removed, so the person can
	// retry; the folder itself is no longer a valid worktree if it is gone.
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		c.worktree = ""
		c.worktreeBranch = ""
		a.bumpWorktreeUI()
	}
	return fmt.Errorf("%s", strings.Join(errs, "; "))
}

// chatRoot is the folder the chat works in: its worktree when it has one,
// otherwise its project folder, otherwise the default workspace.
func (a *app) chatRoot(c *conversation) string {
	if c != nil && c.worktree != "" && (c.side || validWorktreeDir(c.sid, c.worktree)) {
		return c.worktree
	}
	if c != nil {
		if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
			return p.path
		}
	}
	return defaultWorkspace()
}
