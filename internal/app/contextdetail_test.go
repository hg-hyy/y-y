package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/mcp"
	"yy/internal/transcript"
)

// openContextDetail clicks the meter and then the legend row of a part.
func openContextDetail(t *testing.T, tt *ui.Tester, row string) {
	t.Helper()
	if err := tt.Click("Context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// TestContextDetailSystemPreviewAndAgentsDoc opens the System prompt
// drill-down: it shows a read-only preview of the runtime instructions and
// opens the project's AGENTS.md in the panel, without touching the draft or
// starting a run.
func TestContextDetailSystemPreviewAndAgentsDoc(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	agentsPath := filepath.Join(dir, "AGENTS.md")
	writeTestFile(t, agentsPath, "PROJECT AGENTS RULE\n")
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Model = "unknown-model" })
	openContextDetail(t, tt, "System prompt")
	if a.ctxDetail.Peek() != ctxDetailSystem {
		t.Fatalf("ctxDetail = %q, want the system prompt", a.ctxDetail.Peek())
	}
	for _, want := range []string{
		"System prompt · ", "read-only", "Read-only preview",
		"You are yy, a desktop coding and computer-use agent.",
		"Open AGENTS.md",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the system drill-down lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Open AGENTS.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ctxOpen.Peek() {
		t.Fatal("opening AGENTS.md left the context panel open")
	}
	if !a.panel.Peek() || a.docPath.Peek() != agentsPath {
		t.Fatalf("panel=%v doc=%q, want AGENTS.md open in the panel", a.panel.Peek(), a.docPath.Peek())
	}
	if !strings.Contains(a.docText.Peek(), "PROJECT AGENTS RULE") {
		t.Fatalf("the panel's AGENTS.md lacks its text: %q", a.docText.Peek())
	}
	if a.draft.Peek() != "" || len(a.turns.Peek()) != 0 {
		t.Fatalf("the drill-down changed the chat: draft=%q turns=%d", a.draft.Peek(), len(a.turns.Peek()))
	}
}

// TestContextDetailToolsList opens the Tools drill-down: it lists the
// mounted tools with their schema tokens, and clicking the row again folds
// the detail away.
func TestContextDetailToolsList(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "unknown-model", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	openContextDetail(t, tt, "Tools")
	if a.ctxDetail.Peek() != ctxDetailTools {
		t.Fatalf("ctxDetail = %q, want the tools", a.ctxDetail.Peek())
	}
	names := a.toolNames()
	if len(names) == 0 {
		t.Fatal("no tools are mounted")
	}
	for _, want := range []string{"Tools · ", "read-only", "tools mounted for this chat", names[0]} {
		if !tt.HasText(want) {
			t.Fatalf("the tools drill-down lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Tools"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ctxDetail.Peek() != "" {
		t.Fatalf("clicking the row again left ctxDetail = %q", a.ctxDetail.Peek())
	}
	if tt.HasText("tools mounted for this chat") {
		t.Fatalf("the tools drill-down stayed after folding: %q", tt.Texts())
	}
}

// TestContextDetailMessagesSummaryAndContext opens the Messages drill-down:
// it shows the message and turn counts, the compaction summary with its
// tokens, and the blocks of the <context> text; the parsers are checked on
// their own too.
func TestContextDetailMessagesSummaryAndContext(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "PROJECT AGENTS RULE\n")
	writeSkill(t, filepath.Join(dir, ".yy", "skills"), "projskill",
		"---\nname: projskill\ndescription: PROJECT SKILL\n---\nBody.\n")
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Model = "unknown-model"
		c.MCPServers = map[string]mcp.Server{"srv1": {URL: "https://example.test/mcp"}}
	})
	ctx := a.contextBlock(a.cur)
	st, err := transcript.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	summary := message.NewText("[Summary]\n## Goal\nShip the context drill-down.")
	summary.Role = message.RoleAssistant
	st.ReplaceItems([]*message.Message{
		summary,
		message.NewText(ctx + "question"),
		message.NewText("answer"),
	})
	st.SetMeta(func(m *transcript.Meta) { m.Turn = 3 })
	a.cur.store = st
	a.bumpContext()
	tt.Frame()

	openContextDetail(t, tt, "Messages")
	if a.ctxDetail.Peek() != ctxDetailMessages {
		t.Fatalf("ctxDetail = %q, want messages", a.ctxDetail.Peek())
	}
	for _, want := range []string{
		"Messages · ", "summary editable", "3 messages in the window · 3 turns",
		"Compaction summary", "Edit summary", "Ship the context drill-down.",
		"Context block", "Environment", "Project instructions", "AGENTS.md",
		"Skills index", "MCP servers",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the messages drill-down lacks %q: %q", want, tt.Texts())
		}
	}

	// The parsers: blocks keep their order, paths and tokens; the summary
	// parser finds the marker message; previews cut at the bound.
	blocks := contextBlockList(ctx)
	tags := make([]string, 0, len(blocks))
	for _, b := range blocks {
		tags = append(tags, b.Tag)
		if b.Tokens <= 0 {
			t.Errorf("block %s tokens = %d, want > 0", b.Tag, b.Tokens)
		}
	}
	wantTags := []string{"environment", "project_instructions", "skills", "mcp"}
	if strings.Join(tags, ",") != strings.Join(wantTags, ",") {
		t.Fatalf("context blocks = %v, want %v", tags, wantTags)
	}
	if got := blocks[1].Path; got != filepath.Join(dir, "AGENTS.md") {
		t.Fatalf("project instructions path = %q, want AGENTS.md", got)
	}
	if got := contextBlockList("<context>\n<unknown>x</unknown>\n</context>"); len(got) != 0 {
		t.Fatalf("an unknown block was reported: %+v", got)
	}
	text, tokens, ok := contextSummary([]*message.Message{summary})
	if !ok || tokens <= 0 || !strings.HasPrefix(text, "## Goal") {
		t.Fatalf("contextSummary = %q, %d, %v", text, tokens, ok)
	}
	if _, _, ok := contextSummary([]*message.Message{message.NewText("plain")}); ok {
		t.Fatal("contextSummary found a summary in a plain message")
	}
	if got := contextPreview("abcdef", 3); got != "abc…" {
		t.Fatalf("contextPreview = %q, want abc…", got)
	}
	if got := contextPreview("abc", 3); got != "abc" {
		t.Fatalf("contextPreview cut a short text: %q", got)
	}
}

// TestContextDetailMCPAndSkillsSettings opens the Connectors & MCP and
// Skills drill-downs: each lists its entries with source and state, and its
// Open settings button closes the panel and opens the Model page.
func TestContextDetailMCPAndSkillsSettings(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	writeSkill(t, filepath.Join(home, ".yy", "skills"), "notes",
		"---\nname: notes\ndescription: USER SKILL\n---\nBody.\n")
	writeSkill(t, filepath.Join(dir, ".yy", "skills"), "projskill",
		"---\nname: projskill\ndescription: PROJECT SKILL\n---\nBody.\n")
	writeSkill(t, filepath.Join(dir, ".yy", "skills"), "quiet",
		"---\nname: quiet\ndescription: QUIET SKILL\ndisable-model-invocation: true\n---\nBody.\n")
	_, baseURL := newFakeModel(t)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Model = "unknown-model"
		c.MCPServers = map[string]mcp.Server{
			"remote": {URL: "https://example.test/mcp"},
			"local":  {Command: "srv", Enabled: boolPtr(false)},
		}
		c.Skills.Provider = boolPtr(true)
		c.MCP = mcpConfig{MountTools: boolPtr(true)}
	})
	openContextDetail(t, tt, "Connectors & MCP")
	if a.ctxDetail.Peek() != ctxDetailMCP {
		t.Fatalf("ctxDetail = %q, want mcp", a.ctxDetail.Peek())
	}
	for _, want := range []string{
		"Connectors & MCP · ", "read-only",
		"remote", "local", "HTTP", "stdio", "· on", "· off",
		"Mount MCP tools: on", "Open settings",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the MCP drill-down lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Source: config.json") {
		t.Fatalf("the MCP drill-down kept its top note: %q", tt.Texts())
	}
	if err := tt.Click("Open settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ctxOpen.Peek() {
		t.Fatal("Open settings left the context panel open")
	}
	if !a.open.Peek() || a.settingsTab.Peek() != settingsModelTab {
		t.Fatalf("settings open=%v tab=%d, want the Model page", a.open.Peek(), a.settingsTab.Peek())
	}
	a.open.Set(false)
	tt.Frame()

	// The Skills drill-down: user and project sources, the skill kept out of
	// the model's context, the provider state, and the same settings way.
	openContextDetail(t, tt, "Skills")
	if a.ctxDetail.Peek() != ctxDetailSkills {
		t.Fatalf("ctxDetail = %q, want skills", a.ctxDetail.Peek())
	}
	for _, want := range []string{
		"Skills · ", "read-only", "notes", "projskill", "quiet",
		"Skills provider: on", "Open settings",
		filepath.Join(home, ".yy", "skills", "notes", "SKILL.md"),
		filepath.Join(dir, ".yy", "skills", "projskill", "SKILL.md"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the skills drill-down lacks %q: %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{"Source: your yy folder", "· user", "· project", "not in the model context"} {
		if tt.HasText(gone) {
			t.Fatalf("the skills drill-down kept %q: %q", gone, tt.Texts())
		}
	}
	if err := tt.Click("Open settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.open.Peek() || a.settingsTab.Peek() != settingsModelTab {
		t.Fatalf("settings open=%v tab=%d, want the Model page", a.open.Peek(), a.settingsTab.Peek())
	}
}
