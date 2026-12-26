package app

import (
	"path/filepath"
	"sort"

	"yy/internal/approval"
	"yy/internal/mcp"
	"yy/internal/memory"
	"yy/internal/prompt"
	"yy/internal/skills"
	"yy/internal/tools"
	"yy/internal/transcript"
	"yy/internal/yyhome"
)

// firstPrompt puts the <context> block in front of a chat's first message.
// Unsafe mode attaches no context; later messages carry none either.
func (a *app) firstPrompt(c *conversation, store *transcript.Store, text string) string {
	if c == nil || store == nil || !store.Empty() {
		return text
	}
	if a.approval != nil && a.mode() == approval.Unsafe {
		return text
	}
	// The folder is resolved once: the block and the memory notes it listed
	// are both read from it, and asking git for the root is not free.
	f := a.folderFor(c)
	block := a.contextBlockAt(f, text)
	if block == "" {
		return text
	}
	a.recordMemoryInjected(store, f, text)
	return block + text
}

// folderInfo is where a chat works and what the person allows there.
type folderInfo struct {
	cwd     string
	trusted bool
	gitRoot string
	// project is the project folder the chat belongs to, "" for a chat in
	// the default workspace. It stays the project folder when the chat works
	// in a git worktree, so the worktree shares the project's memory.
	project string
}

// userDir is the person's yy folder, %USERPROFILE%\.yy (or the low-integrity
// profile when yy runs at low integrity), "" when the folder cannot be found.
// It holds AGENTS.md, skills/ and commands/.
func userDir() string {
	dir, err := yyhome.Dir()
	if err != nil {
		return ""
	}
	return dir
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

// chatDir is the folder a chat works in: its project's when it has one, its
// worktree when it works in one, its own per-chat folder when it has one, the
// default workspace folder otherwise. Unlike folderFor it does not ask git
// for the repository root, for callers that only need the folder.
func (a *app) chatDir(c *conversation) string {
	return a.workDir(c)
}

// folderFor is the folder of a chat: its project's when it has one, its own
// per-chat folder when it has one, the default workspace folder otherwise,
// which is trusted. A chat without a project works in the default workspace
// folder (%USERPROFILE%\.yy\workspace) or in its own folder under
// %USERPROFILE%\.yy\workspaces, which shares the workspace memory scope.
func (a *app) folderFor(c *conversation) folderInfo {
	cwd := a.workDir(c)
	trusted := true
	project := ""
	if c != nil {
		if p := a.projectByID(c.proj); p != nil && p.path != "" {
			project = p.path
			trusted = p.trusted
		}
	}
	if cwd == "" {
		// The default workspace could not be made: keep the folder empty
		// rather than pretending the process's current folder is the
		// workspace (file and shell tools fail closed on it as well).
		return folderInfo{cwd: "", trusted: trusted, project: project}
	}
	gitRoot := tools.GitRoot(cwd)
	if project == "" {
		// A chat in its own folder under workspaces/ shares the memory scope
		// of the shared workspace root, so memory does not fragment per chat.
		if c != nil && c.wsDir != "" {
			project = workspaceScope()
		}
		if project == "" {
			project = memoryProjectFor(cwd, gitRoot)
		}
	}
	return folderInfo{cwd: cwd, trusted: trusted, gitRoot: gitRoot, project: project}
}

// memoryProjectFor is the folder a chat's project memory is keyed by when the
// chat is not bound to a project: the repository root of its working folder
// when there is one, else the working folder itself. So every chat in the
// default workspace shares one workspace scope (instead of piling every note
// into global), and a chat in a git repository shares the repository's.
func memoryProjectFor(cwd, gitRoot string) string {
	if gitRoot != "" {
		return gitRoot
	}
	return cwd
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
// skills index and the MCP servers. It is the ungated form, for callers
// with no message to match the memory index against.
func (a *app) contextBlock(c *conversation) string {
	return a.contextBlockFor(c, "")
}

// contextBlockFor is contextBlock with the chat's opening message: the
// <memory> block lists only the notes that match query (zero-injection gate).
func (a *app) contextBlockFor(c *conversation, query string) string {
	return a.contextBlockAt(a.folderFor(c), query)
}

// contextBlockAt is contextBlockFor for a folder already resolved, so a
// caller that needs the folder as well asks git and the shell only once.
func (a *app) contextBlockAt(f folderInfo, query string) string {
	shell := ""
	if sh, err := a.shell(); err == nil {
		shell = sh.Label()
	}
	return prompt.ContextBlock(prompt.Context{
		Cwd:          f.cwd,
		Trusted:      f.trusted,
		UserFile:     f.userFile(),
		ProjectFiles: prompt.ProjectFiles(f.cwd, f.gitRoot),
		Skills:       skills.Discover(prompt.SkillDirs(f.userSkills(), f.cwd, f.gitRoot, f.trusted)),
		MCPServers:   mcpServerNames(enabledMCPServers(a.cfgCopy().MCPServers)),
		Shell:        shell,
		GitRoot:      f.gitRoot,
		Memory:       a.memoryBlockFor(f, query),
	})
}

// memoryBlockFor is the <memory> block for a chat's folder: the memory usage
// note and the global and project indexes, listing only the notes that match
// query. An untrusted folder or a config with memory turned off gets none.
func (a *app) memoryBlockFor(f folderInfo, query string) string {
	if !a.cfgCopy().memoryOn() || !f.trusted {
		return ""
	}
	root, err := memoryRoot()
	if err != nil {
		return ""
	}
	return memory.New(root).BlockFor(f.project, query)
}

// memoryRoot is where long-term memories live: %USERPROFILE%\.yy\memories.
func memoryRoot() (string, error) {
	return yyhome.ResolveDir("memories")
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
