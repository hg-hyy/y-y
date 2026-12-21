// Cross-chat write protection: two chats in the same folder (two chats of
// one project, or two chats without a project in the default workspace)
// would otherwise run their tools at the same time and overwrite each other's
// files. A turn holds the folder's lock from internal/workspacelock for its
// whole run; a second chat in the same folder is refused with a message that
// says what is running and what the person can do, and /undo takes the same
// lock before it puts files back. A side chat is read-only and does not take
// it; a chat with its own git worktree has its own folder and its own lock.
package app

import (
	"errors"
	"fmt"
	"strings"

	"yy/internal/workspacelock"
)

// turnRoot is the folder a turn of c works in: its worktree when it has one,
// otherwise its project folder, otherwise the default workspace. It is the
// root ask() gives the run's tools and the folder the workspace lock guards.
func (a *app) turnRoot(c *conversation) string {
	if c == nil {
		return defaultWorkspace()
	}
	root := defaultWorkspace()
	if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
		root = p.path
	}
	if c.worktree != "" {
		root = c.worktree
	}
	return root
}

// lockTurnWorkspace runs fn with the workspace lock of t's chat held. A side
// chat is read-only and runs without the lock; a chat whose folder another
// chat is writing is refused instead of running alongside it.
func (a *app) lockTurnWorkspace(t *turn, fn func() error) error {
	c := a.conversationOf(t)
	if c == nil || c.side {
		return fn()
	}
	root := a.turnRoot(c)
	lock, err := workspacelock.Acquire(root)
	if err != nil {
		return workspaceLockError(root, err)
	}
	defer func() { _ = lock.Release() }()
	return fn()
}

// workspaceLockError turns a failed workspace lock into a message that says
// what is wrong and what the person can do about it.
func workspaceLockError(root string, err error) error {
	if errors.Is(err, workspacelock.ErrBusy) {
		return fmt.Errorf("%s", fmt.Sprintf(tr(
			"Another chat is running in this folder (%s): wait for it to finish, or give this chat its own worktree with /worktree.",
			"另一个聊天正在这个文件夹里运行（%s）：请等它结束，或用 /worktree 给这个聊天单独开一个工作树。"), root))
	}
	return fmt.Errorf("%s", tr("Could not lock this chat's folder: ", "无法锁定此聊天的文件夹：")+err.Error())
}
