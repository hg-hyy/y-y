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
	"strings"
	"time"
	"unicode"

	"yy/internal/applog"
	"yy/internal/tools"
	"yy/internal/yyhome"
)

// gitWorktreeDir is where a chat's worktree lives:
// %USERPROFILE%\.yy\worktrees\<session id>.
func gitWorktreeDir(sid string) (string, error) {
	base, err := yyhome.ResolveDir("worktrees")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, sid), nil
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

// worktreeCommand answers /worktree: with no argument it shows the chat's
// worktree, "off" removes it, and any other word creates one on a new branch
// of that name.
func (a *app) worktreeCommand(cmd, arg string) {
	c := a.cur
	if c == nil {
		return
	}
	arg = strings.TrimSpace(arg)
	switch strings.ToLower(arg) {
	case "", "status":
		if c.worktree == "" {
			a.notice(cmd, tr("This chat has no worktree yet: /worktree <branch> creates one on a new branch of the project, so parallel chats do not share the same files.", "当前聊天还没有独立工作树：/worktree <分支名> 会在项目的新分支上创建一个，避免并行聊天互相覆盖文件。"))
			return
		}
		a.notice(cmd, fmt.Sprintf(tr("This chat works in its own worktree: %s (branch %s). /worktree off removes it and returns to the project folder.", "当前聊天正在独立工作树中工作：%s（分支 %s）。/worktree off 会移除它并回到项目目录。"), c.worktree, c.worktreeBranch))
		return
	case "off", "remove":
		if c.worktree == "" {
			a.notice(cmd, tr("This chat has no worktree to remove.", "当前聊天没有可移除的工作树。"))
			return
		}
		if c.busy {
			a.notice(cmd, tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
			return
		}
		dir, branch := c.worktree, c.worktreeBranch
		if err := a.removeWorktree(c); err != nil {
			a.notice(cmd, tr("Could not remove the worktree: ", "无法移除工作树：")+err.Error())
			return
		}
		a.persistMeta(c)
		a.notice(cmd, fmt.Sprintf(tr("Removed the worktree %s (branch %s); this chat works in the project folder again.", "已移除工作树 %s（分支 %s），当前聊天回到项目目录工作。"), dir, branch))
		return
	}
	if c.busy {
		a.notice(cmd, tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
		return
	}
	if c.worktree != "" {
		a.notice(cmd, fmt.Sprintf(tr("This chat already works in a worktree (%s). Run /worktree off first.", "当前聊天已经在独立工作树中（%s），请先执行 /worktree off。"), c.worktree))
		return
	}
	p := a.projectByID(c.proj)
	if p == nil || strings.TrimSpace(p.path) == "" {
		a.notice(cmd, tr("/worktree needs a git project: this chat is not under a project folder, so it keeps using the default workspace.", "/worktree 需要 git 项目：当前聊天不在项目目录下，会继续使用默认工作区。"))
		return
	}
	root := tools.GitRoot(p.path)
	if root == "" {
		a.notice(cmd, tr("/worktree needs a git repository: this project folder is not one, so nothing changed.", "/worktree 需要 git 仓库：当前项目目录不是 git 仓库，未做任何改动。"))
		return
	}
	branch := arg
	if !validWorktreeBranch(branch) {
		a.notice(cmd, tr("That branch name is not valid: use plain letters, digits, '/', '-', '_' or '.', without spaces or '..'.", "分支名无效：只能使用字母、数字、'/'、'-'、'_' 或 '.'，不能包含空格或 '..'。"))
		return
	}
	dir, err := gitWorktreeDir(c.sid)
	if err != nil {
		a.notice(cmd, tr("Could not find the worktrees folder: ", "无法找到工作树目录：")+err.Error())
		return
	}
	if _, err := os.Stat(dir); err == nil {
		a.notice(cmd, fmt.Sprintf(tr("A worktree folder already exists at %s; remove it first.", "工作树目录已存在：%s，请先移除。"), dir))
		return
	}
	// The new branch starts at the repository's HEAD; existing branches are
	// refused (-b) so the chat never shares a branch's working state.
	if out, err := runGit(root, "worktree", "add", "-b", branch, dir, "HEAD"); err != nil {
		msg := out
		if msg == "" {
			msg = err.Error()
		}
		a.notice(cmd, tr("Could not create the worktree: ", "无法创建工作树：")+msg)
		return
	}
	c.worktree = dir
	c.worktreeBranch = branch
	a.persistMeta(c)
	applog.Printf("worktree created for chat %s: %s (branch %s)", c.sid, dir, branch)
	a.notice(cmd, fmt.Sprintf(tr("This chat now works in its own worktree: %s on branch %s. Files, snapshots and /undo follow it; deleting the chat removes the worktree and branch.", "当前聊天改为在独立工作树中工作：%s（分支 %s）。文件、快照与 /undo 都跟随它；删除聊天时会移除工作树与分支。"), dir, branch))
}

// removeWorktree removes a chat's worktree and the branch yy made for it,
// then clears the chat's fields. A missing folder is not an error.
func (a *app) removeWorktree(c *conversation) error {
	if c == nil || c.worktree == "" {
		return nil
	}
	dir, branch := c.worktree, c.worktreeBranch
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
		return nil
	}
	// Keep the fields when something could not be removed, so the person can
	// retry; the folder itself is no longer a valid worktree if it is gone.
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		c.worktree = ""
		c.worktreeBranch = ""
	}
	return fmt.Errorf("%s", strings.Join(errs, "; "))
}

// chatRoot is the folder the chat works in: its worktree when it has one,
// otherwise its project folder, otherwise the default workspace.
func (a *app) chatRoot(c *conversation) string {
	if c != nil && c.worktree != "" {
		return c.worktree
	}
	if c != nil {
		if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
			return p.path
		}
	}
	return defaultWorkspace()
}
