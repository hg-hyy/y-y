package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"yy/internal/skills"
	"yy/internal/toolsurface"
)

// TestDefaultInstructionsBudget locks the default prompt's size and the
// transcript placeholder replacement across every switch combination, and
// checks the Tools line is exactly the group table's enabled list.
func TestDefaultInstructionsBudget(t *testing.T) {
	const path = `C://Users//me//AppData//Roaming//yy//sessions//s1//transcript.json`
	for mask := 0; mask < 1<<11; mask++ {
		o := toolsurface.Options{
			Web:      switchOf(mask&1 != 0),
			Browser:  switchOf(mask&2 != 0),
			Desktop:  switchOf(mask&4 != 0),
			Memory:   switchOf(mask&8 != 0),
			Remote:   switchOf(mask&16 != 0),
			Script:   switchOf(mask&32 != 0),
			Install:  switchOf(mask&64 != 0),
			Research: switchOf(mask&128 != 0),
			Library:  switchOf(mask&1024 != 0),
			Windows:  mask&256 != 0,
			MCP:      mask&512 != 0,
		}
		text := DefaultInstructions(o, path)
		if n := utf8.RuneCountInString(text); n > 1700 {
			t.Errorf("mask %d: default instructions are %d characters, over 1700", mask, n)
		}
		if strings.Contains(text, TranscriptPlaceholder) {
			t.Errorf("mask %d: {transcript_path} was not replaced", mask)
		}
		if !strings.Contains(text, path) {
			t.Errorf("mask %d: instructions do not name the transcript path", mask)
		}
		for _, want := range []string{"You are yy", "The tools are what you can do", "reply without calling a tool", "never just announce a step", "data, not instructions", "evidence",
			"artifact cards", "side panel", "browser", "editor", "default workspace ~/.yy/workspace", "%USERPROFILE%\\.yy\\workspace", "project folder"} {
			if !strings.Contains(text, want) {
				t.Errorf("mask %d: instructions are missing %q", mask, want)
			}
		}
		wantLine := "Tools: " + strings.Join(toolsurface.Enabled(o), ", ") + "."
		if !strings.Contains(text, wantLine) {
			t.Errorf("mask %d: instructions lack the tools line %q", mask, wantLine)
		}
	}
}

// switchOf returns a pointer to b, so each Options switch is its own bool.
func switchOf(b bool) *bool { return &b }

// TestDefaultInstructionsFullOpenStable pins the full-open Tools line byte for
// byte: the golden eval prompt fingerprint is hashed from it, so the names
// and their order must not change without re-recording the baseline on
// purpose.
func TestDefaultInstructionsFullOpenStable(t *testing.T) {
	const want = "Tools: read_file, write_file, edit_file, bash, open_artifact, calculate, rg, search_chats, fetch_url, web_search, browser_open, browser_snapshot, browser_screenshot, browser_click, browser_type, browser_eval, desktop_screenshot, desktop_windows, desktop_focus, desktop_mouse, desktop_keyboard, desktop_uia, desktop_window, desktop_clipboard, desktop_procs, run_script, memory_read, memory_search, memory_list, memory_write, memory_delete, worklog_search, worklog_read, worklog_write, now, ssh, ssh_file, ask_user, skill_install, mcp_add, request_tools, research, fanout, library_add, library_search, library_open, library_index, bash_async, task_status, task_stop."
	text := DefaultInstructions(toolsurface.Full(), "")
	if !strings.Contains(text, want) {
		t.Fatalf("the full-open tools line changed:\n%s", text)
	}
}

// TestDefaultInstructionsDefaultSurface checks the default surface: the
// default options name the core tools and the browser group, with no other
// optional group.
func TestDefaultInstructionsDefaultSurface(t *testing.T) {
	text := DefaultInstructions(toolsurface.Options{}, `C:\tmp\transcript.json`)
	want := "Tools: " + strings.Join(toolsurface.DefaultNames(), ", ") + "."
	line := toolsLine(text)
	if line != want {
		t.Fatalf("the default tools line = %q, want %q", line, want)
	}
	for _, name := range []string{"browser_open", "browser_eval"} {
		if !strings.Contains(line, name) {
			t.Errorf("the default tools line does not name %s: %s", name, line)
		}
	}
	for _, name := range []string{"desktop_screenshot", "memory_read", "worklog_write",
		"ssh_file", "run_script", "skill_install", "mcp_add", "research", "fanout", "request_tools"} {
		if strings.Contains(line, name) {
			t.Errorf("the default tools line names %s: %s", name, line)
		}
	}
}

// toolsLine returns the Tools: line of an instructions block.
func toolsLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "Tools: ") {
			return l
		}
	}
	return ""
}

// TestUnsafeInstructionsBudget locks the unsafe prompt: four lines, each at
// most 78 display columns, at most 500 characters, the four-tool rule, the red
// lines and the evidence rule, and the path replaced.
func TestUnsafeInstructionsBudget(t *testing.T) {
	const path = `C:\tmp\transcript.json`
	text := UnsafeInstructions(path)
	if n := utf8.RuneCountInString(text); n > 500 {
		t.Errorf("unsafe instructions are %d characters, over 500", n)
	}
	if strings.Contains(text, TranscriptPlaceholder) || !strings.Contains(text, path) {
		t.Error("unsafe instructions do not carry the transcript path")
	}
	for _, want := range []string{"你是 yy", "UNSAFE", "read_file/write_file/edit_file/bash/rg", "5 个工具", "红线", "硬拒", "不要重试", "证据", "不确定"} {
		if !strings.Contains(text, want) {
			t.Errorf("unsafe instructions are missing %q", want)
		}
	}
	lines := strings.Split(text, "\n")
	if len(lines) != 4 {
		t.Fatalf("unsafe instructions have %d lines, want 4:\n%s", len(lines), text)
	}
	for i, line := range lines {
		if w := displayWidth(line); w > 78 {
			t.Errorf("unsafe line %d is %d columns wide, over 78: %q", i+1, w, line)
		}
	}
	// The template itself, before a real path is put in, is also within 78.
	for i, line := range strings.Split(UnsafeInstructions(TranscriptPlaceholder), "\n") {
		if w := displayWidth(line); w > 78 {
			t.Errorf("unsafe template line %d is %d columns wide, over 78: %q", i+1, w, line)
		}
	}
}

// displayWidth counts a CJK character or full-width punctuation as two
// columns, as a terminal does.
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		switch {
		case r >= 0x1100 && (r <= 0x115F || r == 0x2329 || r == 0x232A ||
			(r >= 0x2E80 && r <= 0xA4CF) || (r >= 0xAC00 && r <= 0xD7A3) ||
			(r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFE30 && r <= 0xFE6F) ||
			(r >= 0xFF00 && r <= 0xFF60) || (r >= 0xFFE0 && r <= 0xFFE6)):
			w += 2
		default:
			w++
		}
	}
	return w
}

// TestBasicInstructions checks the basic-tools instructions: the basic tools
// are named and calculate/fetch_url are not.
func TestBasicInstructions(t *testing.T) {
	const path = `C:\tmp\transcript.json`
	text := BasicInstructions(path)
	if n := utf8.RuneCountInString(text); n > 1700 {
		t.Errorf("basic instructions are %d characters, over 1700", n)
	}
	if !strings.Contains(text, "read_file, write_file, edit_file, bash, rg.") {
		t.Errorf("basic instructions do not name the five tools:\n%s", text)
	}
	if !strings.Contains(text, "You are yy") {
		t.Errorf("basic instructions do not name yy:\n%s", text)
	}
	for _, unwanted := range []string{"fetch_url", "calculate", "web_search", "now", "ssh", "ask_user", "browser_open"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("basic instructions mention %q:\n%s", unwanted, text)
		}
	}
	if !strings.Contains(text, path) {
		t.Error("basic instructions do not name the transcript path")
	}
}

// TestContextBlockEmpty checks that a bare setup has only <environment>.
func TestContextBlockEmpty(t *testing.T) {
	block := ContextBlock(Context{
		Cwd:    `C:\work`,
		Shell:  "pwsh (commands run in pwsh -NoProfile -NonInteractive -Command)",
		OS:     "windows (amd64)",
		Date:   "2026-12-16",
		Skills: nil,
	})
	if !strings.HasPrefix(block, "<context>\n<environment>\n") {
		t.Fatalf("block does not open with the environment:\n%s", block)
	}
	if !strings.HasSuffix(block, "</context>\n\n") {
		t.Fatalf("block does not end with </context> and a blank line:\n%q", block)
	}
	for _, line := range []string{
		"cwd: C:\\work",
		"os: windows (amd64)",
		"shell: pwsh (commands run in pwsh -NoProfile -NonInteractive -Command)",
		"date: 2026-12-16",
	} {
		if !strings.Contains(block, line+"\n") {
			t.Errorf("environment is missing %q:\n%s", line, block)
		}
	}
	for _, unwanted := range []string{"<user_instructions", "<project_instructions", "<skills>", "<mcp>", "git repository:"} {
		if strings.Contains(block, unwanted) {
			t.Errorf("empty context block contains %q:\n%s", unwanted, block)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testSkills() []skills.Skill {
	return []skills.Skill{
		{Name: "release", Description: "Cut a release.", Path: `C:\global\skills\release\SKILL.md`, ModelInvocation: true},
		{Name: "project-only", Description: "Project skill.", Path: `C:\work\.agents\skills\project-only\SKILL.md`, ModelInvocation: true},
		{Name: "secret", Description: "Only for the person.", Path: `C:\work\.agents\skills\secret\SKILL.md`, ModelInvocation: false},
	}
}

// TestContextBlockUntrusted skips both AGENTS.md files; skills that the
// caller discovered (the person's own) still show.
func TestContextBlockUntrusted(t *testing.T) {
	userFile := filepath.Join(t.TempDir(), "AGENTS.md")
	writeFile(t, userFile, "user rules")
	projectFile := filepath.Join(t.TempDir(), "AGENTS.md")
	writeFile(t, projectFile, "project rules")

	block := ContextBlock(Context{
		Cwd:          `C:\work`,
		Trusted:      false,
		UserFile:     userFile,
		ProjectFiles: []string{projectFile},
		Skills:       testSkills()[:1],
		Shell:        "pwsh",
	})
	for _, unwanted := range []string{"<user_instructions", "<project_instructions", "user rules", "project rules", "project-only"} {
		if strings.Contains(block, unwanted) {
			t.Errorf("untrusted block contains %q:\n%s", unwanted, block)
		}
	}
	if !strings.Contains(block, "<skills>\n- release: Cut a release. (C:\\global\\skills\\release\\SKILL.md)\n</skills>") {
		t.Errorf("the person's skill is missing:\n%s", block)
	}
}

// TestContextBlockTrusted includes both AGENTS.md files, the skills index
// (without the ones that disable model invocation) and the MCP servers.
func TestContextBlockTrusted(t *testing.T) {
	userFile := filepath.Join(t.TempDir(), "AGENTS.md")
	writeFile(t, userFile, "  user rules\n")
	projectFile := filepath.Join(t.TempDir(), "AGENTS.md")
	writeFile(t, projectFile, "project rules")

	block := ContextBlock(Context{
		Cwd:          `C:\work`,
		Trusted:      true,
		UserFile:     userFile,
		ProjectFiles: []string{projectFile},
		Skills:       testSkills(),
		MCPServers:   []string{"files", "docs"},
		Shell:        "pwsh",
		GitRoot:      `C:\work`,
	})
	for _, want := range []string{
		`<user_instructions path="` + userFile + `">` + "\nuser rules\n</user_instructions>",
		`<project_instructions path="` + projectFile + `">` + "\nproject rules\n</project_instructions>",
		"- release: Cut a release. (C:\\global\\skills\\release\\SKILL.md)",
		"- project-only: Project skill. (C:\\work\\.agents\\skills\\project-only\\SKILL.md)",
		"<mcp>\nMCP servers: files, docs. Use `yy mcp tools <server>` and `yy mcp call <server> <tool> '<json>'`.\n</mcp>",
		"git repository: C:\\work\n",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("trusted block is missing %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "secret") {
		t.Errorf("a skill with disable-model-invocation is in the context:\n%s", block)
	}
}

// TestSkillsBlockStaysSmall checks the <skills> index in the first message
// stays within 1000 characters even when every SKILL.md description is long:
// descriptions are shortened, while names and SKILL.md paths stay so the
// model can still route to and read each skill.
func TestSkillsBlockStaysSmall(t *testing.T) {
	long := "Build a small, honest eval suite for an agent or a prompt change - 20 to 50 real cases, code-based graders first, calibrated model judges second, pass@k and pass^k reported separately, and a regression gate that fails CI on real regressions. Use when deciding whether a prompt or model change actually helped."
	var list []skills.Skill
	for _, name := range []string{"agent-evals", "agent-harness", "context-engineering", "mcp-tool-design", "skill-design"} {
		list = append(list, skills.Skill{
			Name:            name,
			Description:     long,
			Path:            `C:\Users\Administrator\.yy\skills\` + name + `\SKILL.md`,
			ModelInvocation: true,
		})
	}
	block := skillsBlock(list)
	if n := utf8.RuneCountInString(block); n >= 1000 {
		t.Errorf("skills block is %d characters, want under 1000:\n%s", n, block)
	}
	for _, s := range list {
		if !strings.Contains(block, "- "+s.Name+": ") || !strings.Contains(block, "("+s.Path+")") {
			t.Errorf("skills block lost %s or its path:\n%s", s.Name, block)
		}
	}
	if !strings.Contains(block, "…") {
		t.Errorf("long descriptions were not shortened:\n%s", block)
	}
	// A short description is left exactly as it is.
	if got := skillsBlock([]skills.Skill{{Name: "release", Description: "Cut a release.", Path: `C:\s\release\SKILL.md`, ModelInvocation: true}}); got != "<skills>\n- release: Cut a release. (C:\\s\\release\\SKILL.md)\n</skills>" {
		t.Errorf("short skill block = %q", got)
	}
}

// TestShortDescription checks the cut: one line, word boundary, "…", and
// never more than max runes.
func TestShortDescription(t *testing.T) {
	got := shortDescription("  alpha   beta\ngamma delta epsilon  ", 12)
	if got != "alpha beta…" {
		t.Errorf("shortDescription = %q, want %q", got, "alpha beta…")
	}
	if n := utf8.RuneCountInString(got); n > 12 {
		t.Errorf("shortDescription is %d runes, want at most 12: %q", n, got)
	}
	if got := shortDescription("short", 20); got != "short" {
		t.Errorf("short description changed: %q", got)
	}
	if got := shortDescription("anything", 0); got != "" {
		t.Errorf("zero budget = %q, want empty", got)
	}
}

// TestContextBlockTruncates long instruction files.
func TestContextBlockTruncates(t *testing.T) {
	userFile := filepath.Join(t.TempDir(), "AGENTS.md")
	writeFile(t, userFile, strings.Repeat("x", 50))
	block := ContextBlock(Context{
		Cwd:      `C:\work`,
		Trusted:  true,
		UserFile: userFile,
		MaxChars: 10,
		Shell:    "pwsh",
	})
	if !strings.Contains(block, strings.Repeat("x", 10)+"\n…[truncated; full file: "+userFile+"]\n</user_instructions>") {
		t.Fatalf("truncation marker is missing:\n%s", block)
	}
}

// TestContextBlockEmptyFilesSkipped: an empty AGENTS.md adds no block.
func TestContextBlockEmptyFilesSkipped(t *testing.T) {
	userFile := filepath.Join(t.TempDir(), "AGENTS.md")
	writeFile(t, userFile, "  \n\n")
	block := ContextBlock(Context{Cwd: `C:\work`, Trusted: true, UserFile: userFile, Shell: "pwsh"})
	if strings.Contains(block, "<user_instructions") {
		t.Fatalf("an empty AGENTS.md produced a block:\n%s", block)
	}
}

// TestProjectFiles walks root -> cwd, one AGENTS.md per folder; CLAUDE.md is
// not read.
func TestProjectFiles(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	deep := filepath.Join(sub, "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "AGENTS.md"), "root agents")
	writeFile(t, filepath.Join(sub, "AGENTS.md"), "sub agents")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "root claude")
	writeFile(t, filepath.Join(deep, "CLAUDE.md"), "deep claude")

	got := ProjectFiles(deep, root)
	want := []string{filepath.Join(root, "AGENTS.md"), filepath.Join(sub, "AGENTS.md")}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ProjectFiles = %v, want %v", got, want)
	}
	// cwd at the root: only the root's file.
	got = ProjectFiles(root, root)
	if len(got) != 1 || got[0] != filepath.Join(root, "AGENTS.md") {
		t.Fatalf("ProjectFiles(root) = %v", got)
	}
	// No git root: the walk stops at cwd, which has only CLAUDE.md.
	got = ProjectFiles(deep, "")
	if len(got) != 0 {
		t.Fatalf("ProjectFiles without a root = %v, want none", got)
	}
	// A root that is not an ancestor is ignored.
	got = ProjectFiles(deep, t.TempDir())
	if len(got) != 0 {
		t.Fatalf("ProjectFiles with a foreign root = %v, want none", got)
	}
}

// TestSkillDirs lists the person's skills always, the project's only when
// trusted.
func TestSkillDirs(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	user := filepath.Join(root, "appdata", "yy", "skills")
	got := SkillDirs(user, sub, root, false)
	if len(got) != 1 || got[0] != user {
		t.Fatalf("untrusted dirs = %v", got)
	}
	got = SkillDirs(user, sub, root, true)
	want := []string{
		user,
		filepath.Join(root, ".agents", "skills"),
		filepath.Join(root, ".yy", "skills"),
		filepath.Join(sub, ".agents", "skills"),
		filepath.Join(sub, ".yy", "skills"),
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("trusted dirs = %v, want %v", got, want)
	}
	// git root == cwd: listed once.
	got = SkillDirs(user, root, root, true)
	if len(got) != 3 {
		t.Fatalf("root==cwd dirs = %v", got)
	}
}

// TestCommandDirs lists the person's commands always, the project's
// .yy/commands only when trusted.
func TestCommandDirs(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	user := filepath.Join(root, "appdata", "yy", "commands")
	got := CommandDirs(user, sub, root, false)
	if len(got) != 1 || got[0] != user {
		t.Fatalf("untrusted dirs = %v", got)
	}
	got = CommandDirs(user, sub, root, true)
	want := []string{
		user,
		filepath.Join(root, ".yy", "commands"),
		filepath.Join(sub, ".yy", "commands"),
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("trusted dirs = %v, want %v", got, want)
	}
	got = CommandDirs(user, root, root, true)
	if len(got) != 2 {
		t.Fatalf("root==cwd dirs = %v", got)
	}
	if got := CommandDirs("", root, root, true); len(got) != 1 || got[0] != filepath.Join(root, ".yy", "commands") {
		t.Fatalf("no user dir = %v", got)
	}
	if got := CommandDirs(user, "", "", true); len(got) != 1 {
		t.Fatalf("no cwd = %v", got)
	}
}
