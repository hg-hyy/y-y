// Package prompt holds what the model is told: the short system instructions
// describing the runtime, and the <context> block that opens a session's
// first message with the folder, the person's and project's AGENTS.md, the
// skills and the MCP servers.
package prompt

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"yy/internal/skills"
)

// TranscriptPlaceholder is replaced by the session's transcript.json path.
const TranscriptPlaceholder = "{transcript_path}"

// DefaultMaxChars is the budget for an instruction file in the context block,
// including every @path import it pulls in.
const DefaultMaxChars = 40000

// instructionsMD is the built-in runtime prompt. It lives in yy.md next to
// this file so it can be edited as text, and is embedded at build time: change
// the file and rebuild yy. {{tools}} is replaced by the tool list and
// {transcript_path} by the chat's transcript path.
//
//go:embed yy.md
var instructionsMD string

// DefaultInstructions is the runtime description: what the loop does, what
// the tools are, that the model owns its transcript, and what the meter line
// means. It stays within 1600 characters. web adds the web and browser tools;
// desktop adds the Windows desktop tools; memory adds the long-term memory
// tools; requestTools adds request_tools, the MCP tool outlet.
func DefaultInstructions(web, desktop, memory, requestTools bool, transcriptPath string) string {
	names := []string{"read_file", "write_file", "edit_file", "bash", "calculate", "rg"}
	if web {
		names = append(names, "fetch_url", "web_search",
			"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval")
	}
	if desktop {
		names = append(names, "desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard",
			"desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs")
	}
	names = append(names, "run_script")
	if memory {
		names = append(names, "memory_read", "memory_search", "memory_list", "memory_write", "memory_delete",
			"worklog_search", "worklog_read", "worklog_write")
	}
	names = append(names, "now", "ssh", "ssh_file", "ask_user", "skill_install", "mcp_add")
	if requestTools {
		names = append(names, "request_tools")
	}
	names = append(names, "research", "bash_async", "task_status", "task_stop")
	return instructionsFor(strings.Join(names, ", "), transcriptPath)
}

// BasicInstructions is the runtime description when only the four basic tools
// are mounted: read_file, write_file, edit_file and bash. /tools on and unsafe
// mode both use it.
func BasicInstructions(transcriptPath string) string {
	return instructionsFor("read_file, write_file, edit_file, bash", transcriptPath)
}

func instructionsFor(tools, transcriptPath string) string {
	// Normalize line endings so the prompt (and the golden eval fingerprint
	// hashed from it) is identical on a CRLF checkout and an LF one.
	text := strings.ReplaceAll(strings.TrimRight(instructionsMD, "\r\n"), "\r\n", "\n")
	text = strings.ReplaceAll(text, "{{tools}}", tools)
	return strings.ReplaceAll(text, TranscriptPlaceholder, transcriptPath)
}

// UnsafeInstructions is the whole prompt in unsafe mode: only the four basic
// tools are mounted, no context block is attached, the tools run without
// asking, the sandbox is off, the red lines still hold, and conclusions still
// need evidence. It is four lines, each at most 78 columns, and stays within
// 500 characters.
func UnsafeInstructions(transcriptPath string) string {
	text := `UNSAFE：只挂 read_file/write_file/edit_file/bash 4 个工具。
自动放行、沙箱关闭、不挂上下文；红线仍硬拒（rm -rf 根/家/系统盘、
格式化/分区、凭据外发、关机重启），换个写法同样被拒，不要重试。
结论只写证据支撑的，不确定就直说；` + TranscriptPlaceholder + `可编辑，每轮 meter。`
	return strings.ReplaceAll(text, TranscriptPlaceholder, transcriptPath)
}

// Context is everything the first message's <context> block is built from.
type Context struct {
	Cwd string
	// Trusted is whether the folder is trusted: without it the user's and the
	// project's AGENTS.md are left out.
	Trusted bool
	// UserFile is the person's AGENTS.md; "" when there is none.
	UserFile string
	// ProjectFiles are the project's instruction files, outermost first.
	ProjectFiles []string
	// Skills are the skills discovered for this session. Project skills are
	// only in the list when the folder is trusted.
	Skills []skills.Skill
	// MCPServers are the configured MCP server names.
	MCPServers []string
	// Memory is the <memory> block: how to use the memory tools and the
	// global and project indexes. Only shown when the folder is trusted.
	Memory string
	// Shell is tools.Shell.Label().
	Shell   string
	GitRoot string
	// OS defaults to "GOOS (GOARCH)".
	OS string
	// Date defaults to today, YYYY-MM-DD.
	Date string
	// MaxChars bounds each instruction file; zero means DefaultMaxChars.
	MaxChars int
}

// ContextBlock builds the <context> block that opens a session's first
// message. Parts with nothing in them are left out, so an empty setup has
// only <environment>.
func ContextBlock(c Context) string {
	parts := []string{environmentBlock(c)}
	if c.Trusted {
		if c.UserFile != "" {
			if text, ok := readInstruction(c.UserFile, c.MaxChars); ok {
				parts = append(parts, fmt.Sprintf("<user_instructions path=\"%s\">\n%s\n</user_instructions>", c.UserFile, text))
			}
		}
		for _, f := range c.ProjectFiles {
			if text, ok := readInstruction(f, c.MaxChars); ok {
				parts = append(parts, fmt.Sprintf("<project_instructions path=\"%s\">\n%s\n</project_instructions>", f, text))
			}
		}
	}
	if block := skillsBlock(c.Skills); block != "" {
		parts = append(parts, block)
	}
	if c.Trusted && c.Memory != "" {
		parts = append(parts, c.Memory)
	}
	if block := mcpBlock(c.MCPServers); block != "" {
		parts = append(parts, block)
	}
	return "<context>\n" + strings.Join(parts, "\n") + "\n</context>\n\n"
}

func environmentBlock(c Context) string {
	osLine := c.OS
	if osLine == "" {
		osLine = runtime.GOOS + " (" + runtime.GOARCH + ")"
	}
	date := c.Date
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	shell := c.Shell
	if shell == "" {
		shell = "unknown"
	}
	var b strings.Builder
	b.WriteString("<environment>\n")
	fmt.Fprintf(&b, "cwd: %s\n", c.Cwd)
	fmt.Fprintf(&b, "os: %s\n", osLine)
	fmt.Fprintf(&b, "shell: %s\n", shell)
	fmt.Fprintf(&b, "date: %s\n", date)
	if c.GitRoot != "" {
		fmt.Fprintf(&b, "git repository: %s\n", c.GitRoot)
	}
	b.WriteString("</environment>")
	return b.String()
}

func readInstruction(path string, max int) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", false
	}
	if max <= 0 {
		max = DefaultMaxChars
	}
	text = expandImports(text, path, max)
	if utf8.RuneCountInString(text) > max {
		text = truncateRunes(text, max) + fmt.Sprintf("\n…[truncated; full file: %s]", path)
	}
	return text, true
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// skillsBlockBudget caps the whole <skills> index in the first message: a
// long SKILL.md description is shortened so the index stays a routing list,
// not a second copy of the skills. The full text is in each SKILL.md.
const skillsBlockBudget = 1000

func skillsBlock(list []skills.Skill) string {
	type entry struct{ name, desc, path string }
	var items []entry
	for _, s := range list {
		if !s.ModelInvocation {
			continue
		}
		items = append(items, entry{name: s.Name, desc: s.Description, path: s.Path})
	}
	if len(items) == 0 {
		return ""
	}
	// Shorten descriptions in steps until the block fits; names and paths
	// always stay so the model can still find and read every skill.
	var block string
	for _, max := range []int{60, 40, 24, 12, 0} {
		lines := make([]string, 0, len(items))
		for _, it := range items {
			line := "- " + it.name
			if d := shortDescription(it.desc, max); d != "" {
				line += ": " + d
			}
			if it.path != "" {
				line += " (" + it.path + ")"
			}
			lines = append(lines, line)
		}
		block = "<skills>\n" + strings.Join(lines, "\n") + "\n</skills>"
		if utf8.RuneCountInString(block) <= skillsBlockBudget {
			return block
		}
	}
	return block
}

// shortDescription trims a skill description to at most max runes on one
// line, cutting at a word boundary and marking the cut with "…".
func shortDescription(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := max - 1
	for i := cut; i > cut/2; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(r[:cut]), " ,;.") + "…"
}

func mcpBlock(names []string) string {
	var clean []string
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			clean = append(clean, n)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	return "<mcp>\nMCP servers: " + strings.Join(clean, ", ") + ". Use `yy mcp tools <server>` and `yy mcp call <server> <tool> '<json>'`.\n</mcp>"
}

// ProjectFiles lists the instruction files from the repository root down to
// cwd, outermost first, one per folder: AGENTS.md when it exists. root may
// be "" for a folder outside a repository.
func ProjectFiles(cwd, root string) []string {
	if strings.TrimSpace(cwd) == "" {
		return nil
	}
	cwd = filepath.Clean(cwd)
	if root == "" || !within(root, cwd) {
		root = cwd
	}
	root = filepath.Clean(root)
	var dirs []string
	for d := cwd; ; d = filepath.Dir(d) {
		dirs = append(dirs, d)
		if d == root || d == filepath.Dir(d) {
			break
		}
	}
	slices.Reverse(dirs)
	var out []string
	for _, d := range dirs {
		f := filepath.Join(d, "AGENTS.md")
		if info, err := os.Stat(f); err == nil && !info.IsDir() {
			out = append(out, f)
		}
	}
	return out
}

// within reports whether dir is root or under it.
func within(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// projectBases lists the folders a project's own files are read from: the
// repository root when cwd is inside one, and cwd.
func projectBases(cwd, gitRoot string) []string {
	cwd = filepath.Clean(cwd)
	var bases []string
	if gitRoot != "" && within(gitRoot, cwd) {
		bases = append(bases, filepath.Clean(gitRoot))
	}
	if len(bases) == 0 || !strings.EqualFold(bases[0], cwd) {
		bases = append(bases, cwd)
	}
	return bases
}

// SkillDirs lists the folders skills are discovered in: the person's skills
// always, the project's (from the repository root and cwd) only when the
// folder is trusted.
func SkillDirs(userDir, cwd, gitRoot string, trusted bool) []string {
	var dirs []string
	if userDir != "" {
		dirs = append(dirs, userDir)
	}
	if !trusted || strings.TrimSpace(cwd) == "" {
		return dirs
	}
	for _, base := range projectBases(cwd, gitRoot) {
		dirs = append(dirs, filepath.Join(base, ".agents", "skills"), filepath.Join(base, ".yy", "skills"))
	}
	return dirs
}

// CommandDirs lists the folders custom commands are discovered in: the
// person's commands always, the project's (.yy/commands, from the repository
// root and cwd) only when the folder is trusted.
func CommandDirs(userDir, cwd, gitRoot string, trusted bool) []string {
	var dirs []string
	if userDir != "" {
		dirs = append(dirs, userDir)
	}
	if !trusted || strings.TrimSpace(cwd) == "" {
		return dirs
	}
	for _, base := range projectBases(cwd, gitRoot) {
		dirs = append(dirs, filepath.Join(base, ".yy", "commands"))
	}
	return dirs
}
