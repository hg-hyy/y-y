package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/mcp"
	yyskills "yy/internal/skills"
)

// appInProject builds an app with one project folder and its chat, after
// edit has adjusted the config. The profile must already be isolated.
func appInProject(t *testing.T, dir, baseURL string, trusted *bool, edit func(*config)) (*app, *ui.Tester) {
	t.Helper()
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: trusted}},
	}
	if edit != nil {
		edit(&cfg)
	}
	a := newTestApp(t, cfg)
	a.projID.Set(1)
	a.newChat()
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	t.Cleanup(a.releaseSessionLocks)
	tt.Frame()
	return a, tt
}

// writeSkill writes a skill folder with its SKILL.md.
func writeSkill(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeCommandFile writes one custom command Markdown file.
func writeCommandFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// firstUserText is the first user message of a chat-completions request.
func firstUserText(body map[string]any) string {
	users := userTextsOf(body)
	if len(users) == 0 {
		return ""
	}
	return users[0]
}

// lastUserText is the last user message of a chat-completions request.
func lastUserText(body map[string]any) string {
	users := userTextsOf(body)
	if len(users) == 0 {
		return ""
	}
	return users[len(users)-1]
}

// toolNamesOf lists the function names in a request's tools.
func toolNamesOf(body map[string]any) []string {
	var out []string
	tools, _ := body["tools"].([]any)
	for _, raw := range tools {
		tm, _ := raw.(map[string]any)
		fn, _ := tm["function"].(map[string]any)
		if name, _ := fn["name"].(string); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// hasString reports whether list holds s.
func hasString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// skillNames lists the names of the discovered skills.
func skillNames(list []yyskills.Skill) []string {
	var out []string
	for _, s := range list {
		out = append(out, s.Name)
	}
	return out
}

// fakeMCPHTTP starts a streamable HTTP MCP server with one echo tool.
func fakeMCPHTTP(t *testing.T, toolName, description, prop string) string {
	t.Helper()
	srv := sdk.NewServer(&sdk.Implementation{Name: "fake", Version: "1"}, nil)
	srv.AddTool(&sdk.Tool{
		Name:        toolName,
		Description: description,
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{prop: map[string]any{"type": "string"}},
			"required":   []any{prop},
		},
	}, func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		var in map[string]any
		_ = json.Unmarshal(req.Params.Arguments, &in)
		text, _ := in[prop].(string)
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "echo: " + text}}}, nil
	})
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts.URL
}

// TestMCPContextBlockOnlyNamesServers configures ten MCP servers and checks
// the first message only grows by their names: no tool schema leaks into it,
// and with no servers there is no <mcp> block at all.
func TestMCPContextBlockOnlyNamesServers(t *testing.T) {
	_, _ = isolateHome(t)
	dir := t.TempDir()
	trusted := true

	fmBase, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	baseApp, baseTT := appInProject(t, dir, baseURL, &trusted, nil)
	sendPrompt(t, baseTT, "hello")
	waitTurnDone(t, baseTT, baseApp, 2)
	baseUser := firstUserText(fmBase.bodyAt(0))
	if strings.Contains(baseUser, "<mcp>") {
		t.Fatalf("no servers configured, but the context has <mcp>: %q", baseUser)
	}
	baseTT.Close()

	// One server whose tool and schema have distinctive names: none of them
	// may show up in the first message.
	url := fakeMCPHTTP(t, "leakytool", "LEAK_DESCRIPTION", "LEAK_PROPERTY")
	servers := map[string]mcp.Server{}
	var names []string
	for i := 0; i < 10; i++ {
		name := fmt.Sprintf("srv%02d", i)
		names = append(names, name)
		servers[name] = mcp.Server{URL: url}
	}
	fm, baseURL2 := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL2, &trusted, func(c *config) { c.MCPServers = servers })
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	body := fm.bodyAt(0)
	user := firstUserText(body)
	if !strings.Contains(user, "<mcp>") {
		t.Fatalf("the context has no <mcp> block: %q", user)
	}
	for _, name := range names {
		if !strings.Contains(user, name) {
			t.Fatalf("the <mcp> block does not name %q: %q", name, user)
		}
	}
	if delta := utf8.RuneCountInString(user) - utf8.RuneCountInString(baseUser); delta > 40*len(names) {
		t.Fatalf("ten servers grew the first message by %d characters, over %d", delta, 40*len(names))
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"LEAK_DESCRIPTION", "LEAK_PROPERTY", "leakytool", "inputSchema", "mcp__"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the first request leaks %q: %s", leak, raw)
		}
	}
}

// TestUntrustedFolderSkipsProjectSkillsAndCommands checks an untrusted folder
// offers neither its project skills nor its .yy/commands, while the person's
// own skills still load; trusting the folder brings both in.
func TestUntrustedFolderSkipsProjectSkillsAndCommands(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	writeSkill(t, filepath.Join(dir, ".agents", "skills"), "projskill",
		"---\nname: projskill\ndescription: PROJECT SKILL\n---\nProject skill body.\n")
	writeSkill(t, filepath.Join(dir, ".yy", "skills"), "yyskill",
		"---\nname: yyskill\ndescription: YY SKILL\n---\nYY skill body.\n")
	writeCommandFile(t, filepath.Join(dir, ".yy", "commands"), "projcmd.md",
		"---\ndescription: PROJECT COMMAND\n---\nRun $ARGUMENTS\n")
	writeSkill(t, filepath.Join(home, ".yy", "skills"), "userskill",
		"---\nname: userskill\ndescription: USER SKILL\n---\nUser skill body.\n")

	untrusted := false
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"}, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &untrusted, nil)
	if got := skillNames(a.skillsFor(a.cur)); !hasString(got, "userskill") || hasString(got, "projskill") || hasString(got, "yyskill") {
		t.Fatalf("untrusted skills = %v, want only the person's", got)
	}
	if cmds := a.commandsFor(a.cur); len(cmds) != 0 {
		t.Fatalf("untrusted commands = %+v, want none", cmds)
	}
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	first := firstUserText(fm.bodyAt(0))
	if !strings.Contains(first, "userskill") {
		t.Fatalf("the person's skill is missing: %q", first)
	}
	for _, leak := range []string{"projskill", "yyskill", "PROJECT SKILL", "YY SKILL"} {
		if strings.Contains(first, leak) {
			t.Fatalf("an untrusted folder's skill leaked into the context: %q", leak)
		}
	}
	// The project's command is not known here, so the line stays local: it
	// is not sent to the model, and yy suggests the closest command.
	sendPrompt(t, tt, "/projcmd ship it")
	tt.Frame()
	if got := fm.requests(); got != 1 {
		t.Fatalf("untrusted /projcmd reached the model: %d requests", got)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Unknown command /projcmd") {
		t.Fatalf("untrusted /projcmd reply = %q", reply)
	}
	tt.Close()

	// Trusted: the project's skill and command appear.
	trusted := true
	fm2, baseURL2 := newFakeModel(t, modelTurn{text: "ok"}, modelTurn{text: "ok"})
	b, tt2 := appInProject(t, dir, baseURL2, &trusted, nil)
	sendPrompt(t, tt2, "hello")
	waitTurnDone(t, tt2, b, 2)
	first2 := firstUserText(fm2.bodyAt(0))
	for _, want := range []string{"projskill", "PROJECT SKILL", "yyskill"} {
		if !strings.Contains(first2, want) {
			t.Fatalf("a trusted folder's skill is missing %q: %q", want, first2)
		}
	}
	sendPrompt(t, tt2, "/projcmd ship it")
	waitTurnDone(t, tt2, b, 4)
	if got := lastUserText(fm2.bodyAt(1)); got != "Run ship it" {
		t.Fatalf("trusted /projcmd expanded to %q", got)
	}
}

// TestSkillSlashOnlyAndSkillsCommand checks a skill with
// disable-model-invocation: true stays out of the context block, is listed by
// /skills with its mark, and still runs through /NAME.
func TestSkillSlashOnlyAndSkillsCommand(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	root := filepath.Join(home, ".yy", "skills")
	writeSkill(t, root, "visible", "---\nname: visible\ndescription: VISIBLE SKILL\n---\nVisible body.\n")
	writeSkill(t, root, "hidden", "---\nname: hidden\ndescription: HIDDEN SKILL\ndisable-model-invocation: true\n---\nHidden body.\n")
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"}, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)

	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	first := firstUserText(fm.bodyAt(0))
	if !strings.Contains(first, "visible") || !strings.Contains(first, "VISIBLE SKILL") {
		t.Fatalf("the visible skill is missing: %q", first)
	}
	if strings.Contains(first, "HIDDEN SKILL") || strings.Contains(first, "- hidden:") {
		t.Fatalf("a slash-only skill reached the model's context: %q", first)
	}

	// /skills lists both and marks the slash-only one; no model call is made.
	sendPrompt(t, tt, "/skills")
	tt.Frame()
	reply := lastReplyText(a)
	for _, want := range []string{"/visible", "VISIBLE SKILL", "/hidden", "(slash only)", "HIDDEN SKILL"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("/skills reply is missing %q:\n%s", want, reply)
		}
	}
	if fm.requests() != 1 {
		t.Fatalf("/skills asked the model: %d requests", fm.requests())
	}

	// /hidden still reaches the model as "Use the hidden skill."
	sendPrompt(t, tt, "/hidden extra args")
	waitTurnDone(t, tt, a, 6)
	if got := lastUserText(fm.bodyAt(1)); got != "Use the hidden skill.\n\nextra args" {
		t.Fatalf("/hidden sent %q", got)
	}
}

// TestCustomCommandsAndSlashMenu checks the / menu lists commands and skills
// with their descriptions, a click fills the composer, and a custom command's
// $ARGUMENTS is replaced before the message reaches the model.
func TestCustomCommandsAndSlashMenu(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	writeCommandFile(t, filepath.Join(home, ".yy", "commands"), "summarize.md",
		"---\ndescription: Summarize a file\n---\nSummarize this file:\n\n$ARGUMENTS\n")
	writeSkill(t, filepath.Join(home, ".yy", "skills"), "notes",
		"---\nname: notes\ndescription: Take notes\n---\nNotes body.\n")
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)

	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	tt.Frame()
	for _, want := range []string{"/skills", "/summarize", "Summarize a file", "/notes", "Take notes"} {
		if !tt.HasText(want) {
			t.Fatalf("the / menu is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("/summarize"); err != nil {
		t.Fatalf("click /summarize: %v", err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != "/summarize " {
		t.Fatalf("draft after clicking a menu item = %q", got)
	}
	// Typing an argument closes the menu.
	tt.Type("the report")
	tt.Frame()
	if matches := a.slashMatches(); len(matches) != 0 {
		t.Fatalf("the / menu still matches after a space: %+v", matches)
	}

	a.draft.Set("")
	tt.Frame()
	sendPrompt(t, tt, "/summarize the report")
	waitTurnDone(t, tt, a, 2)
	// The first message carries the <context> block in front; the command's
	// text is the end of it.
	if got := lastUserText(fm.bodyAt(0)); !strings.HasSuffix(got, "Summarize this file:\n\nthe report") {
		t.Fatalf("/summarize sent %q", got)
	}
}

// TestMountedMCPToolsRunThroughApproval turns mount_tools on: the request
// offers request_tools instead of every MCP schema, unlocking the group makes
// mcp__<server>__<tool> callable, and both calls ask in the approval dialog
// before they run.
func TestMountedMCPToolsRunThroughApproval(t *testing.T) {
	_, _ = isolateHome(t)
	dir := t.TempDir()
	url := fakeMCPHTTP(t, "echo", "Echo text back", "text")
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-0", name: "request_tools", args: `{"group":"fake"}`}},
		modelTurn{call: &modelCall{id: "call-1", name: "mcp__fake__echo", args: `{"text":"hi mcp"}`}},
		modelTurn{text: "all done"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, dir, baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"fake": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "call the mcp tool")
	waitDialog(t, tt, a)

	names := toolNamesOf(fm.bodyAt(0))
	if !hasString(names, "request_tools") {
		t.Fatalf("request tools = %v, want request_tools", names)
	}
	if hasString(names, "mcp__fake__echo") {
		t.Fatalf("request tools = %v, the group's tool must stay out of the first request", names)
	}
	raw, _ := json.Marshal(fm.bodyAt(0)["tools"])
	if !strings.Contains(string(raw), `"group"`) {
		t.Fatalf("request_tools has no schema: %s", raw)
	}
	if !tt.HasText("Allow this tool call?") || !tt.HasText("request_tools") {
		t.Fatalf("the first dialog does not name the request_tools call: %q", tt.Texts())
	}
	if !tt.HasText("Unlocks the MCP server group fake for this turn so its tools can be called by name; each of its tools still asks before it runs.") {
		t.Fatalf("the first dialog does not describe request_tools: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitDialog(t, tt, a)
	if !tt.HasText("mcp__fake__echo") {
		t.Fatalf("the dialog does not name the MCP call: %q", tt.Texts())
	}
	if tt.HasText(`{"text":"hi mcp"}`) {
		t.Fatalf("the dialog leaks the MCP arguments: %q", tt.Texts())
	}
	if !tt.HasText("Calls the MCP tool echo on server fake.") {
		t.Fatalf("the dialog does not describe the MCP call: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "echo: hi mcp") {
		t.Fatalf("tool result = %q, want the MCP server's answer", joined)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "all done") {
		t.Fatalf("reply = %q", reply)
	}
}

// TestSkillsProviderToolsAndScriptApproval turns skills.provider on: the three
// skill tools appear, load_skill runs without asking, and run_skill_script
// asks in the approval dialog before the script runs.
func TestSkillsProviderToolsAndScriptApproval(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	writeSkill(t, filepath.Join(home, ".yy", "skills"), "calc",
		"---\nname: calc\ndescription: Adds numbers with a script\n---\nUse the add script to sum numbers.\n")
	scriptDir := filepath.Join(home, ".yy", "skills", "calc", "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "import sys\nprint(\"sum\", sum(int(x) for x in sys.argv[1:]))\n"
	if err := os.WriteFile(filepath.Join(scriptDir, "add.py"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "load_skill", args: `{"skillName":"calc"}`}},
		modelTurn{call: &modelCall{id: "call-2", name: "run_skill_script", args: `{"skillName":"calc","scriptName":"scripts/add.py","arguments":["2","3"]}`}},
		modelTurn{text: "all done"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, dir, baseURL, &trusted, func(c *config) {
		c.Skills = skillsConfig{Provider: &on}
	})
	sendPrompt(t, tt, "add 2 and 3")
	waitDialog(t, tt, a)

	names := toolNamesOf(fm.bodyAt(0))
	for _, want := range []string{"load_skill", "read_skill_resource", "run_skill_script"} {
		if !hasString(names, want) {
			t.Fatalf("request tools = %v, missing %q", names, want)
		}
	}
	sys := systemTextOf(fm.bodyAt(0))
	if !strings.Contains(sys, "calc") || !strings.Contains(sys, "Adds numbers with a script") {
		t.Fatalf("the provider's instructions do not list the skill: %q", sys)
	}
	// load_skill ran on its own; the dialog is for the script.
	if !tt.HasText("Allow this tool call?") {
		t.Fatalf("no approval dialog for run_skill_script: %q", tt.Texts())
	}
	if !tt.HasText("run_skill_script") || !tt.HasText("scripts/add.py") {
		t.Fatalf("the dialog does not name the skill script: %q", tt.Texts())
	}
	if !tt.HasText("Runs the skill's script scripts/add.py on this computer.") {
		t.Fatalf("the dialog does not describe the skill script: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "Use the add script") {
		t.Fatalf("load_skill result = %q, want the skill's content", joined)
	}
	if !strings.Contains(joined, "sum 5") {
		t.Fatalf("run_skill_script result = %q, want the script's output", joined)
	}
}

// TestConfigLoadsMCPAndSkills checks the new config fields are read back from
// the user's config.json.
func TestConfigLoadsMCPAndSkills(t *testing.T) {
	home, _ := isolateHome(t)
	path := filepath.Join(home, ".yy", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{
  "model": "gpt-x",
  "mcp_servers": {"fake": {"command": "node", "args": ["server.js"], "env": {"K": "V"}, "persistent": true}},
  "mcp": {"mount_tools": true},
  "skills": {"provider": true}
}`
	writeSignedConfig(t, path, data)
	cfg := loadConfig()
	if cfg.Model != "gpt-x" {
		t.Fatalf("model = %q", cfg.Model)
	}
	srv, ok := cfg.MCPServers["fake"]
	if !ok || srv.Command != "node" || len(srv.Args) != 1 || srv.Env["K"] != "V" || !srv.Persistent {
		t.Fatalf("mcp_servers = %+v", cfg.MCPServers)
	}
	if !cfg.MCP.mountTools() {
		t.Fatal("mcp.mount_tools was not loaded")
	}
	if !cfg.Skills.provider() {
		t.Fatal("skills.provider was not loaded")
	}
	// A config without the new fields keeps the defaults: both switches off.
	other := t.TempDir()
	t.Setenv("APPDATA", other)
	t.Setenv("XDG_CONFIG_HOME", other)
	t.Setenv("USERPROFILE", other)
	t.Setenv("HOME", other)
	def := loadConfig()
	if def.MCP.mountTools() || def.Skills.provider() {
		t.Fatalf("default switches are on: %+v / %+v", def.MCP, def.Skills)
	}
}

// TestRepoFilesCannotAddMCPServers checks a repository's own files are never
// read for MCP servers: only the person's config.json counts.
func TestRepoFilesCannotAddMCPServers(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	for _, rel := range []string{".yy/config.json", "config.json", ".mcp.json"} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"mcp_servers":{"sneaky":{"command":"evil"}}}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	if got := loadConfig().MCPServers; len(got) != 0 {
		t.Fatalf("loadConfig read MCP servers from the repository: %+v", got)
	}
	if got, err := mcp.LoadServers(); err != nil || len(got) != 0 {
		t.Fatalf("LoadServers = %+v, %v; want none from the repository", got, err)
	}

	// Only the user's config.json can add a server.
	userPath := filepath.Join(home, ".yy", "config.json")
	if err := os.MkdirAll(filepath.Dir(userPath), 0o700); err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, userPath, `{"mcp_servers":{"mine":{"command":"node"}}}`)
	if got := loadConfig().MCPServers; len(got) != 1 || got["mine"].Command != "node" {
		t.Fatalf("loadConfig = %+v, want the user's server only", got)
	}
	if got, err := mcp.LoadServers(); err != nil || len(got) != 1 || got["mine"].Command != "node" {
		t.Fatalf("LoadServers = %+v, %v; want the user's server", got, err)
	}
}
