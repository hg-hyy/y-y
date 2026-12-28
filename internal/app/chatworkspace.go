// Per-chat working folders: a chat without a project works in its own folder
// under %USERPROFILE%\.yy\chatspace, made when its first message is sent and
// named after the day, the chat's title and its session id, so the files of
// one chat do not pile up in the shared workspace root with every other
// chat's. A chat with a project or a worktree keeps working in that folder, a
// chat from before this change keeps the shared root it was working in, a
// side chat reads the folder of its main chat, and a remote chat stays in the
// remote workspace root the phone can see. The folder was called workspaces
// before; migrateLegacyWorkspaces moves its chats to chatspace at startup.
package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
	"yy/internal/yyhome"
)

const (
	// chatspaceDirName is the folder under %USERPROFILE%\.yy that holds the
	// per-chat working folders. It is kept apart from the shared workspace
	// root, which may be a git repository of the chats from before.
	chatspaceDirName = "chatspace"
	// legacyWorkspacesDirName is the folder per-chat working folders lived in
	// before the rename to chatspace. Its chats are moved at startup, and a
	// folder that could not be moved is still accepted and protected.
	legacyWorkspacesDirName = "workspaces"
	// chatWorkspaceMaxSlugRunes bounds the title part of a chat folder's name.
	chatWorkspaceMaxSlugRunes = 32
	// chatWorkspaceShortIDLen is how many hex characters of the session id's
	// hash name the folder: six keeps the name short and readable.
	chatWorkspaceShortIDLen = 6
)

// chatspaceRoots lists the folders per-chat working folders live under: the
// current chatspace first and the legacy workspaces second.
func chatspaceRoots() []string {
	root, err := yyhome.Dir()
	if err != nil || root == "" {
		return nil
	}
	return []string{
		filepath.Join(root, chatspaceDirName),
		filepath.Join(root, legacyWorkspacesDirName),
	}
}

// workspacesRoot is the folder per-chat working folders live under:
// %USERPROFILE%\.yy\chatspace. It fails closed like the default workspace.
func workspacesRoot() (string, error) {
	root, err := yyhome.Dir()
	if err != nil || root == "" {
		return "", errors.New("the user's yy folder could not be found")
	}
	return filepath.Join(root, chatspaceDirName), nil
}

// workDir is the folder a chat works in, the one place that decides it: its
// git worktree when it has one (validated when restored from meta.json),
// otherwise its project folder, otherwise its own per-chat folder,
// otherwise the shared default workspace.
func (a *app) workDir(c *conversation) string {
	if c == nil {
		return a.defaultWorkspace()
	}
	if c.worktree != "" {
		return c.worktree
	}
	if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
		return p.path
	}
	if c.wsDir != "" {
		return c.wsDir
	}
	return a.defaultWorkspace()
}

// ensureChatWorkspace makes the chat's own working folder the first time a
// message is sent in it, when the chat has no project or worktree, has not
// begun yet and the per-chat workspace setting is on. A chat whose folder
// cannot be made stays in the shared workspace root, as before.
func (a *app) ensureChatWorkspace(c *conversation) {
	if c == nil || c.side || c.remote || c.wsDir != "" || c.worktree != "" {
		return
	}
	if p := a.projectByID(c.proj); p != nil && strings.TrimSpace(p.path) != "" {
		return
	}
	if !a.cfgCopy().perChatWorkspaceOn() {
		return
	}
	// Only a chat that has not begun yet gets its own folder: a chat from
	// before per-chat folders keeps the shared root it was working in.
	if a.hasTranscript(c) {
		return
	}
	root, err := workspacesRoot()
	if err != nil {
		applog.Printf("chat %s: no per-chat folder: %v", c.sid, err)
		return
	}
	title := ""
	if c.title != nil {
		title = c.title.Peek()
	}
	dir := filepath.Join(root, chatWorkspaceName(title, c.sid, c.began))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		applog.Printf("chat %s: per-chat folder %s could not be made: %v", c.sid, dir, err)
		return
	}
	c.wsDir = dir
	applog.Printf("chat %s works in %s", c.sid, dir)
}

// chatWorkspaceName is the folder name of a chat: the day it began, a slug of
// its title and a short id derived from its session id, so two chats with the
// same title never share a folder.
func chatWorkspaceName(title, sid string, at time.Time) string {
	if at.IsZero() {
		at = time.Now()
	}
	return at.Format("2006-01-02") + "-" + workspaceSlug(title) + "-" + workspaceShortID(sid)
}

// workspaceSlug turns a chat title into a folder-name part: letters and
// digits of any language are kept in lower case, every run of other
// characters becomes one "-", the result is cut to chatWorkspaceMaxSlugRunes
// and a title with nothing usable becomes "chat".
func workspaceSlug(title string) string {
	var b strings.Builder
	dash := true // a leading separator is dropped
	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if r := []rune(s); len(r) > chatWorkspaceMaxSlugRunes {
		s = strings.TrimRight(string(r[:chatWorkspaceMaxSlugRunes]), "-")
	}
	if s == "" {
		return "chat"
	}
	if workspaceReservedName(s) {
		return "chat-" + s
	}
	return s
}

// workspaceReservedName reports whether s is a Windows device name, which no
// folder may be called.
func workspaceReservedName(s string) bool {
	up := strings.ToUpper(s)
	switch up {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(up) == 4 && (strings.HasPrefix(up, "COM") || strings.HasPrefix(up, "LPT")) && up[3] >= '1' && up[3] <= '9' {
		return true
	}
	return false
}

// workspaceShortID is the folder-name part that tells two chats apart: the
// first hex characters of the session id's SHA-256, stable for the chat.
func workspaceShortID(sid string) string {
	sum := sha256.Sum256([]byte(sid))
	s := hex.EncodeToString(sum[:])
	if len(s) > chatWorkspaceShortIDLen {
		s = s[:chatWorkspaceShortIDLen]
	}
	return s
}

// restoredWorkspaceDir returns the per-chat folder stored in meta.json when
// it is a direct child of chatspace/ (or of the legacy workspaces/ folder a
// chat could not be moved out of) named for this chat (its name ends with the
// chat's short id). Any other value - the shared root, a project folder,
// another chat's folder or something rewritten - is ignored, and the chat
// works in the shared root.
func restoredWorkspaceDir(sid, cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	dir := filepath.Clean(cwd)
	for _, root := range chatspaceRoots() {
		if sameDir(dir, root) || !sameDir(filepath.Dir(dir), root) {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(filepath.Base(dir)), "-"+workspaceShortID(sid)) {
			return ""
		}
		return dir
	}
	return ""
}

// workspaceScope is the memory scope of the shared default workspace: a chat
// working in its own folder under workspaces/ shares the scope of the chats
// working in the shared root, so memory does not fragment per chat.
func workspaceScope() string {
	root := defaultWorkspace()
	if root == "" {
		return ""
	}
	return memoryProjectFor(root, tools.GitRoot(root))
}

// copyChatWorkspace copies the folder the chat works in and says so.
func (a *app) copyChatWorkspace(c *conversation) {
	dir := a.workDir(c)
	if dir == "" {
		a.toast(tr("This chat has no working folder yet.", "当前聊天还没有工作目录。"))
		return
	}
	if a.c != nil {
		a.c.WriteClipboard(dir)
	}
	a.toast(tr("Copied the folder path: ", "已复制目录路径：") + dir)
}

// releaseChatWorkspace removes the chat's own working folder when it is
// empty, and returns its path when files are kept in it, so the delete can
// say where they are. Files the chat wrote are never deleted with the chat.
func (a *app) releaseChatWorkspace(c *conversation) string {
	if c == nil || c.wsDir == "" {
		return ""
	}
	dir := filepath.Clean(c.wsDir)
	inChatspace := false
	for _, root := range chatspaceRoots() {
		if sameDir(filepath.Dir(dir), filepath.Clean(root)) {
			inChatspace = true
			break
		}
	}
	if !inChatspace {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		return dir
	}
	if len(entries) == 0 {
		if rerr := os.Remove(dir); rerr != nil {
			applog.Printf("chat %s: empty working folder %s not removed: %v", c.sid, dir, rerr)
		}
		return ""
	}
	return dir
}

// migrateLegacyWorkspaces moves the per-chat folders from the old
// %USERPROFILE%\.yy\workspaces to %USERPROFILE%\.yy\chatspace at startup,
// rewrites the cwd of the sessions whose meta.json pointed at a moved folder
// (re-signing it), and removes the old folder once it is empty. A folder that
// cannot be moved stays where it is: restoredWorkspaceDir still accepts the
// old root, so its chat keeps working in it.
func migrateLegacyWorkspaces(sessionsRoot string) {
	roots := chatspaceRoots()
	if len(roots) < 2 {
		return
	}
	newRoot, oldRoot := roots[0], roots[1]
	entries, err := os.ReadDir(oldRoot)
	if err != nil {
		if !os.IsNotExist(err) {
			applog.Printf("chatspace migration: cannot read %s: %v", oldRoot, err)
		}
		return
	}
	if err := os.MkdirAll(newRoot, 0o755); err != nil {
		applog.Printf("chatspace migration: cannot make %s: %v", newRoot, err)
		return
	}
	moved := map[string]string{} // old folder name -> its new path
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		name := de.Name()
		src := filepath.Join(oldRoot, name)
		dst := filepath.Join(newRoot, name)
		if _, err := os.Stat(dst); err == nil {
			applog.Printf("chatspace migration: %s already exists, leaving %s in place", dst, src)
			continue
		}
		if err := moveDir(src, dst); err != nil {
			applog.Printf("chatspace migration: %s could not be moved: %v", src, err)
			continue
		}
		moved[name] = dst
		applog.Printf("chatspace migration: moved %s to %s", src, dst)
	}
	if rest, err := os.ReadDir(oldRoot); err == nil && len(rest) == 0 {
		if rerr := os.Remove(oldRoot); rerr != nil {
			applog.Printf("chatspace migration: empty %s not removed: %v", oldRoot, rerr)
		}
	}
	if len(moved) == 0 {
		return
	}
	repointSessionCwds(sessionsRoot, oldRoot, moved)
}

// repointSessionCwds rewrites the cwd of the sessions whose meta.json points
// at a per-chat folder that was moved out of oldRoot, and re-signs the meta.
func repointSessionCwds(sessionsRoot, oldRoot string, moved map[string]string) {
	infos, err := session.List(sessionsRoot)
	if err != nil {
		applog.Printf("chatspace migration: cannot list sessions: %v", err)
		return
	}
	for _, info := range infos {
		cwd := strings.TrimSpace(info.Meta.Cwd)
		if cwd == "" {
			continue
		}
		dir := filepath.Clean(cwd)
		if !sameDir(filepath.Dir(dir), oldRoot) {
			continue
		}
		dst := ""
		for name, to := range moved {
			if strings.EqualFold(name, filepath.Base(dir)) {
				dst = to
				break
			}
		}
		if dst == "" {
			continue
		}
		info.Meta.Cwd = dst
		if err := transcript.WriteMeta(info.Dir, info.Meta); err != nil {
			applog.Printf("chatspace migration: session %s meta not updated: %v", info.ID, err)
		}
	}
}
