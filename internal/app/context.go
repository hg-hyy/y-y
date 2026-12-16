package app

import (
	"fmt"
	"path/filepath"
	"sort"

	"yy/internal/approval"
	"yy/internal/mcp"
	"yy/internal/prompt"
	"yy/internal/session"
	"yy/internal/skills"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// ensureStore opens the chat's transcript folder, making it the first time a
// message is sent in the chat. The folder is locked for this process while
// the chat is open: another yy process (the window and `yy -c`, or two
// headless runs) gets a clear "open in another process" error instead of
// both writing the same transcript.
func (a *app) ensureStore(c *conversation) *transcript.Store {
	if c == nil {
		return nil
	}
	if c.store != nil {
		return c.store
	}
	if c.sid == "" {
		c.sid = newSessionID(c.id)
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		c.storeErr = fmt.Errorf("could not find the sessions folder: %w", err)
		return nil
	}
	if c.lock == nil {
		lock, lerr := session.Acquire(dir)
		if lerr != nil {
			c.storeErr = lerr
			return nil
		}
		c.lock = lock
	}
	st, err := transcript.Open(dir)
	if err != nil {
		c.storeErr = fmt.Errorf("could not open the chat's transcript folder %s: %w", dir, err)
		return nil
	}
	c.storeErr = nil
	c.store = st
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
	return st
}

// storeErrorText says why a chat's transcript folder could not be opened:
// the lock held by another process, or the folder error.
func storeErrorText(c *conversation, fallback string) string {
	if c != nil && c.storeErr != nil {
		return c.storeErr.Error()
	}
	return fallback
}

// releaseSessionLocks lets go of every chat folder lock this process holds,
// at exit or when a test's app is torn down.
func (a *app) releaseSessionLocks() {
	if a == nil || a.convs == nil {
		return
	}
	for _, c := range a.convs.Peek() {
		if c != nil && c.lock != nil {
			_ = c.lock.Release()
			c.lock = nil
		}
	}
}

// closeStore releases a chat's store lock, as deleting the chat does.
func closeStore(c *conversation) {
	if c == nil {
		return
	}
	if c.lock != nil {
		_ = c.lock.Release()
		c.lock = nil
	}
	c.store = nil
}

// firstPrompt puts the <context> block in front of a chat's first message.
// Unsafe mode attaches no context; later messages carry none either.
func (a *app) firstPrompt(c *conversation, store *transcript.Store, text string) string {
	if c == nil || store == nil || !store.Empty() {
		return text
	}
	if a.approval != nil && a.mode() == approval.Unsafe {
		return text
	}
	block := a.contextBlock(c)
	if block == "" {
		return text
	}
	return block + text
}

// folderInfo is where a chat works and what the person allows there.
type folderInfo struct {
	cwd     string
	trusted bool
	gitRoot string
}

// userDir is the person's yy folder, %USERPROFILE%\.yy, "" when the home
// folder cannot be found. It holds AGENTS.md, skills/ and commands/.
func userDir() string {
	home := homeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".yy")
}

// userFile is the person's AGENTS.md in the user folder:
// %USERPROFILE%\.yy\AGENTS.md. It applies to every chat, project or not.
func (f folderInfo) userFile() string {
	dir := userDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "AGENTS.md")
}

// userSkills is the folder the person's skills live in.
func (f folderInfo) userSkills() string {
	dir := userDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "skills")
}

// userCommands is the folder the person's custom commands live in.
func (f folderInfo) userCommands() string {
	dir := userDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "commands")
}

// folderFor is the folder of a chat: its project's when it has one, the
// default workspace folder otherwise, which is trusted. A chat without a
// project works in the default workspace folder (%USERPROFILE%\.yy\workspace).
func (a *app) folderFor(c *conversation) folderInfo {
	cwd := defaultWorkspace()
	trusted := true
	if c != nil {
		if p := a.projectByID(c.proj); p != nil && p.path != "" {
			cwd = p.path
			trusted = p.trusted
		}
		if c.worktree != "" {
			cwd = c.worktree
		}
	}
	if cwd == "" {
		// The default workspace could not be made: keep the folder empty
		// rather than pretending the process's current folder is the
		// workspace (file and shell tools fail closed on it as well).
		return folderInfo{cwd: "", trusted: trusted}
	}
	return folderInfo{cwd: cwd, trusted: trusted, gitRoot: tools.GitRoot(cwd)}
}

// skillsFor is the skills a chat's folder offers: the person's always, the
// project's only when the folder is trusted.
func (a *app) skillsFor(c *conversation) []skills.Skill {
	f := a.folderFor(c)
	return skills.Discover(prompt.SkillDirs(f.userSkills(), f.cwd, f.gitRoot, f.trusted))
}

// commandsFor is the custom commands a chat's folder offers: the person's
// always, the project's .yy/commands only when the folder is trusted.
func (a *app) commandsFor(c *conversation) []skills.Command {
	f := a.folderFor(c)
	return skills.DiscoverCommands(prompt.CommandDirs(f.userCommands(), f.cwd, f.gitRoot, f.trusted))
}

// contextBlock builds the <context> block for a chat's folder: the
// environment, the AGENTS.md files (only when the folder is trusted), the
// skills index and the MCP servers.
func (a *app) contextBlock(c *conversation) string {
	f := a.folderFor(c)
	shell := ""
	if sh, err := tools.FindShell(""); err == nil {
		shell = sh.Label()
	}
	return prompt.ContextBlock(prompt.Context{
		Cwd:          f.cwd,
		Trusted:      f.trusted,
		UserFile:     f.userFile(),
		ProjectFiles: prompt.ProjectFiles(f.cwd, f.gitRoot),
		Skills:       skills.Discover(prompt.SkillDirs(f.userSkills(), f.cwd, f.gitRoot, f.trusted)),
		MCPServers:   mcpServerNames(a.cfg.MCPServers),
		Shell:        shell,
		GitRoot:      f.gitRoot,
	})
}

// mcpServerNames is the configured MCP servers' names, sorted, so the <mcp>
// block reads the same every time.
func mcpServerNames(servers map[string]mcp.Server) []string {
	if len(servers) == 0 {
		return nil
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
