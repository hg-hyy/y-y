// Background worktree work: the git part of creating, removing and listing
// worktrees runs in a goroutine, and the chat's state, notices and toasts
// are applied on the window's thread through post. The explicit actions
// (a pending worktree on first send, /worktree, the Diff refresh) use these
// so a git subprocess never holds a frame.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/tools"
	"yy/internal/yyhome"
)

// worktreeBusyText is the notice when a chat already has a background
// worktree operation running.
func worktreeBusyText() string {
	return tr("A worktree operation is already running for this chat: wait for it to finish.",
		"当前聊天的工作树操作仍在进行：请等待完成。")
}

// worktreeCreateRefusal is the window-thread check before a background
// creation: the refusals that need no git, with the sentences the person
// reads. The git repository check runs in the background.
func worktreeCreateRefusal(a *app, c *conversation) error {
	if c == nil {
		return fmt.Errorf("%s", tr("No chat is open.", "当前没有打开的聊天。"))
	}
	if c.side {
		return fmt.Errorf("%s", tr("A side chat is read-only and cannot have a worktree.", "侧栏对话是只读的，不能创建独立工作树。"))
	}
	if c.busy {
		return fmt.Errorf("%s", tr("Stop the run first: /worktree only changes folders between turns.", "请先停止正在运行的任务：/worktree 只能在两轮之间切换目录。"))
	}
	if c.worktree != "" {
		return fmt.Errorf("%s", fmt.Sprintf(tr("This chat already works in a worktree (%s). Run /worktree off first.", "当前聊天已经在独立工作树中（%s），请先执行 /worktree off。"), c.worktree))
	}
	p := a.projectByID(c.proj)
	if p == nil || strings.TrimSpace(p.path) == "" {
		return fmt.Errorf("%s", tr("/worktree needs a git project: this chat is not under a project folder, so it keeps using the default workspace.", "/worktree 需要 git 项目：当前聊天不在项目目录下，会继续使用默认工作区。"))
	}
	return nil
}

// worktreeCreateResult is what creating a worktree off the window's thread
// brings back: the new folder, branch and base and the cleanup hint on
// success, or the failure sentence.
type worktreeCreateResult struct {
	dir, branch, baseRef, hint string
	errText                    string
}

// worktreeCreateIn creates the worktree for chat sid under projPath on a new
// branch from base (HEAD when empty). It runs in a goroutine and reads or
// writes no window state: the chat's id, project folder, branch, base and
// the other chats' worktree folders are passed in. Every check runs before
// git touches anything, and on failure whatever the add left behind is
// rolled back.
func worktreeCreateIn(sid, projPath, branch, base string, knownDirs []string) worktreeCreateResult {
	root := ""
	if strings.TrimSpace(projPath) != "" {
		root = tools.GitRoot(projPath)
	}
	if root == "" {
		return worktreeCreateResult{errText: tr("/worktree needs a git repository: this project folder is not one, so nothing changed.", "/worktree 需要 git 仓库：当前项目目录不是 git 仓库，未做任何改动。")}
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = autoWorktreeBranch(root, baseOrHEAD(base))
	}
	if !validWorktreeBranch(branch) {
		return worktreeCreateResult{errText: tr("That branch name is not valid: use plain letters, digits, '/', '-', '_' or '.', without spaces or '..'.", "分支名无效：只能使用字母、数字、'/'、'-'、'_' 或 '.'，不能包含空格或 '..'。")}
	}
	baseRef := "HEAD"
	if strings.TrimSpace(base) != "" {
		resolved, err := resolveWorktreeBase(root, base)
		if err != nil {
			return worktreeCreateResult{errText: err.Error()}
		}
		baseRef = resolved
	}
	dir, err := gitWorktreeDir(sid)
	if err != nil {
		return worktreeCreateResult{errText: tr("Could not find the worktrees folder: ", "无法找到工作树目录：") + err.Error()}
	}
	if _, err := os.Stat(dir); err == nil {
		return worktreeCreateResult{errText: fmt.Sprintf(tr("A worktree folder already exists at %s; remove it first.", "工作树目录已存在：%s，请先移除。"), dir)}
	}
	existed := worktreeBranchExists(root, branch)
	if out, err := gitWorktreeAdd(root, "worktree", "add", "-b", branch, dir, baseRef); err != nil {
		msg := out
		if msg == "" {
			msg = err.Error()
		}
		if rb := rollbackWorktreeAdd(sid, root, dir, branch, existed); rb != "" {
			msg += "; " + tr("rollback failed: ", "回滚失败：") + rb
		}
		return worktreeCreateResult{errText: tr("Could not create the worktree: ", "无法创建工作树：") + msg}
	}
	return worktreeCreateResult{dir: dir, branch: branch, baseRef: baseRef, hint: worktreeCountHintFrom(knownDirs)}
}

// worktreeChatDirs lists the worktree folders of the chats on this machine,
// taken on the window's thread before a background create counts them.
func (a *app) worktreeChatDirs() []string {
	var dirs []string
	for _, c := range a.convs.Peek() {
		if c == nil || c.side || c.worktree == "" {
			continue
		}
		dirs = append(dirs, c.worktree)
	}
	return dirs
}

// worktreeCountHintFrom is worktreeCountHint over a snapshot of the chats'
// worktree folders: the hint shown once this machine holds many worktrees,
// or "" below that.
func worktreeCountHintFrom(chatDirs []string) string {
	seen := map[string]bool{}
	n := 0
	for _, dir := range chatDirs {
		n++
		seen[filepath.Clean(dir)] = true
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
	if n < worktreeCleanupHintAt {
		return ""
	}
	return fmt.Sprintf(tr("There are %d worktrees on this machine; clean up old ones from the worktree dialog.",
		"本机已有 %d 个工作树，可在工作树对话框里清理旧工作树。"), n)
}

// startWorktreeCreate runs a validated creation off the window's thread and
// lands its result through post: on success the chat's worktree fields,
// meta, explorer follow, branch badge, branch-name badge and cleanup hint
// are applied there, then done runs on the window's thread. The chat is
// marked wtBusy until the landing runs.
func (a *app) startWorktreeCreate(c *conversation, branch, base string, done func(worktreeCreateResult)) {
	sid := c.sid
	projPath := ""
	if p := a.projectByID(c.proj); p != nil {
		projPath = p.path
	}
	known := a.worktreeChatDirs()
	c.wtBusy = true
	a.wtPending++
	go func() {
		res := worktreeCreateIn(sid, projPath, branch, base, known)
		a.post(func() {
			c.wtBusy = false
			a.wtPending--
			if res.errText == "" {
				c.worktree, c.worktreeBranch, c.worktreeBase = res.dir, res.branch, res.baseRef
				a.persistMeta(c)
				a.followProject()
				a.bumpWorktreeUI()
				if res.hint != "" {
					a.toast(res.hint)
				}
				applog.Printf("worktree created for chat %s: %s (branch %s, base %s)", c.sid, res.dir, res.branch, res.baseRef)
			}
			if done != nil {
				done(res)
			}
		})
	}()
}

// startWorktreeCreateCommand validates and starts /worktree <branch> or
// /worktree new, answering with the success sentence or the error when the
// work lands.
func (a *app) startWorktreeCreateCommand(cmd string, c *conversation, branch, base string) {
	if c.wtBusy {
		a.notice(cmd, worktreeBusyText())
		return
	}
	if err := worktreeCreateRefusal(a, c); err != nil {
		a.notice(cmd, err.Error())
		return
	}
	a.startWorktreeCreate(c, branch, base, func(res worktreeCreateResult) {
		if res.errText != "" {
			a.notice(cmd, res.errText)
			return
		}
		a.notice(cmd, fmt.Sprintf(tr("This chat now works in its own worktree: %s on branch %s (from %s). Files, snapshots and /undo follow it; deleting the chat removes the worktree and branch when they hold nothing unmerged or uncommitted.",
			"当前聊天改为在独立工作树中工作：%s（分支 %s，基线 %s）。文件、快照与 /undo 都跟随它；删除聊天时，若工作树与分支没有未合并或未提交的内容，会一并移除。"), res.dir, res.branch, baseOrHEAD(base)))
	})
}

// worktreeRemoveResult is what removing a worktree off the window's thread
// brings back: the risk refusal, the removal failure, or the fields to
// clear and the UI to refresh on success.
type worktreeRemoveResult struct {
	refusal     string
	errText     string
	clearFields bool
	bumpUI      bool
}

// worktreeRemoveIn is removeWorktree's git and folder work off the window's
// thread: it checks whether dir is the chat's own worktree folder, checks
// the risk unless force is set, removes the folder and branch and reports
// what the landing should apply.
func worktreeRemoveIn(sid, projPath, dir, branch string, force bool) worktreeRemoveResult {
	if !validWorktreeDir(sid, dir) {
		applog.Printf("chat %s: refused to remove worktree %q: not this chat's worktree folder", sid, dir)
		return worktreeRemoveResult{
			clearFields: true,
			errText:     fmt.Sprintf(tr("refusing to remove %s: it is not this chat's worktree folder", "拒绝删除 %s：它不是当前聊天的工作树目录"), dir),
		}
	}
	root := ""
	if strings.TrimSpace(projPath) != "" {
		root = tools.GitRoot(projPath)
	}
	if !force {
		unmerged := 0
		if root == "" {
			if branch != "" {
				unmerged = -1
			}
		} else {
			unmerged = worktreeUnmerged(root, branch)
		}
		dirty := worktreeDirty(dir)
		if unmerged != 0 || dirty != 0 {
			return worktreeRemoveResult{refusal: worktreeOffRefusal(dir, branch, unmerged, dirty)}
		}
	}
	var errs []string
	if root != "" {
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
	if err := os.RemoveAll(dir); err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) == 0 {
		return worktreeRemoveResult{clearFields: true, bumpUI: true}
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return worktreeRemoveResult{clearFields: true, bumpUI: true, errText: strings.Join(errs, "; ")}
	}
	return worktreeRemoveResult{errText: strings.Join(errs, "; ")}
}

// startWorktreeOff removes the chat's worktree off the window's thread and
// lands the result through post: the notice, the cleared fields, meta, the
// explorer follow and the branch badge refresh.
func (a *app) startWorktreeOff(cmd string, c *conversation, force bool) {
	dir, branch, sid := c.worktree, c.worktreeBranch, c.sid
	projPath := ""
	if p := a.projectByID(c.proj); p != nil {
		projPath = p.path
	}
	c.wtBusy = true
	a.wtPending++
	go func() {
		res := worktreeRemoveIn(sid, projPath, dir, branch, force)
		a.post(func() {
			c.wtBusy = false
			a.wtPending--
			a.landWorktreeOff(cmd, c, res, dir, branch)
		})
	}()
}

// landWorktreeOff applies a background removal on the window's thread.
func (a *app) landWorktreeOff(cmd string, c *conversation, res worktreeRemoveResult, dir, branch string) {
	if res.refusal != "" {
		a.notice(cmd, res.refusal)
		return
	}
	if res.clearFields {
		c.worktree, c.worktreeBranch = "", ""
	}
	if res.bumpUI {
		a.bumpWorktreeUI()
	}
	if res.errText != "" {
		a.persistMeta(c)
		a.notice(cmd, tr("Could not remove the worktree: ", "无法移除工作树：")+res.errText)
		return
	}
	a.persistMeta(c)
	a.followProject()
	a.notice(cmd, fmt.Sprintf(tr("Removed the worktree %s (branch %s); this chat works in the project folder again.", "已移除工作树 %s（分支 %s），当前聊天回到项目目录工作。"), dir, branch))
}

// wtListChat is one chat worktree captured on the window's thread before
// /worktree list reads git in the background.
type wtListChat struct {
	title, dir, branch, base, proj string
}

// worktreeListChats takes the chat worktrees /worktree list has to show.
func (a *app) worktreeListChats() []wtListChat {
	var out []wtListChat
	for _, c := range a.convs.Peek() {
		if c == nil || c.side || c.worktree == "" {
			continue
		}
		title := convTitle("New chat")
		if c.title != nil {
			title = convTitle(c.title.Peek())
		}
		proj := ""
		if p := a.projectByID(c.proj); p != nil {
			proj = p.path
		}
		out = append(out, wtListChat{title: title, dir: c.worktree, branch: c.worktreeBranch, base: baseOrHEAD(c.worktreeBase), proj: proj})
	}
	return out
}

// worktreeListTextFor is worktreeListText over a snapshot of the chats, run
// in the background: the chats, their git state and the folders under
// ~/.yy/worktrees that no chat owns.
func worktreeListTextFor(chats []wtListChat) string {
	var lines []string
	seen := map[string]bool{}
	for _, ch := range chats {
		root := ""
		if strings.TrimSpace(ch.proj) != "" {
			root = tools.GitRoot(ch.proj)
		}
		unmerged := 0
		if root == "" {
			if ch.branch != "" {
				unmerged = -1
			}
		} else {
			unmerged = worktreeUnmerged(root, ch.branch)
		}
		dirty := worktreeDirty(ch.dir)
		lines = append(lines, fmt.Sprintf(tr("- %s · branch %s (base %s) · %s → %s", "- %s · 分支 %s（基线 %s）· %s → %s"),
			ch.title, ch.branch, ch.base, worktreeStateText(ch.dir, ch.branch, root, unmerged, dirty), ch.dir))
		seen[filepath.Clean(ch.dir)] = true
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

// startWorktreeList answers "/worktree list" off the window's thread: the
// chats' worktree state and the cleanup hint are read in a goroutine and the
// notice lands through post.
func (a *app) startWorktreeList(cmd string) {
	chats := a.worktreeListChats()
	dirs := make([]string, 0, len(chats))
	for _, ch := range chats {
		dirs = append(dirs, ch.dir)
	}
	a.wtPending++
	go func() {
		text := worktreeListTextFor(chats)
		if hint := worktreeCountHintFrom(dirs); hint != "" {
			text += "\n" + hint
		}
		a.post(func() {
			a.wtPending--
			a.notice(cmd, text)
		})
	}()
}

// worktreeOpInFlight reports whether a background worktree operation is
// still running, for tests to wait on. It runs on the window's thread.
func (a *app) worktreeOpInFlight() bool {
	return a.wtPending > 0
}
