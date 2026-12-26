package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/approval"
	"yy/internal/desktop"
	"yy/internal/prompt"
	"yy/internal/toolsurface"
)

// wantApprovalRequired is the approval classification of every tool in the
// group table: whether the tool is wrapped in the approval flow.
var wantApprovalRequired = map[string]bool{
	"read_file": false, "write_file": true, "edit_file": true, "bash": true,
	"open_artifact": false, "calculate": false, "rg": false, "search_chats": false, "fetch_url": true, "web_search": true,
	"now": false, "ask_user": false, "bash_async": true, "task_status": false, "task_stop": false,

	"browser_open": true, "browser_snapshot": true, "browser_screenshot": true,
	"browser_click": true, "browser_type": true, "browser_eval": true,

	"desktop_screenshot": true, "desktop_windows": true, "desktop_focus": true,
	"desktop_mouse": true, "desktop_keyboard": true, "desktop_uia": true,
	"desktop_window": true, "desktop_clipboard": true, "desktop_procs": true,

	"memory_read": false, "memory_search": false, "memory_list": false,
	"memory_write": false, "memory_delete": false,
	"worklog_search": false, "worklog_read": false, "worklog_write": false,

	"ssh": true, "ssh_file": true,

	"run_script": true,

	"skill_install": true, "mcp_add": true,

	"research": true, "fanout": true,

	"library_add": true, "library_search": false, "library_open": false, "library_index": true,

	"request_tools": true,
}

// wantRememberable is whether "remember this call for this session" applies
// to every tool in the group table.
var wantRememberable = map[string]bool{
	"read_file": true, "write_file": true, "edit_file": true, "bash": true,
	"open_artifact": true, "calculate": true, "rg": true, "search_chats": true, "fetch_url": true, "web_search": true,
	"now": true, "ask_user": true, "bash_async": true, "task_status": true, "task_stop": true,

	"browser_open": true, "browser_snapshot": true, "browser_screenshot": true,
	"browser_click": true, "browser_type": true, "browser_eval": false,

	"desktop_screenshot": false, "desktop_windows": false, "desktop_focus": false,
	"desktop_mouse": false, "desktop_keyboard": false, "desktop_uia": false,
	"desktop_window": false, "desktop_clipboard": false, "desktop_procs": false,

	"memory_read": true, "memory_search": true, "memory_list": true,
	"memory_write": true, "memory_delete": true,
	"worklog_search": true, "worklog_read": true, "worklog_write": true,

	"ssh": true, "ssh_file": false,

	"run_script": false,

	"skill_install": false, "mcp_add": false,

	"research": false, "fanout": false,

	"library_add": false, "library_search": true, "library_open": true, "library_index": false,

	"request_tools": false,
}

// TestToolSurfaceMatrix checks the four surface states (default, browser
// only, desktop only, every group on) against the group table: the mounted
// tools and their order, the toolNames list, the prompt's Tools line, the
// schema count and size, and the approval and Rememberable classification.
func TestToolSurfaceMatrix(t *testing.T) {
	for _, name := range toolsurface.Names() {
		if _, ok := wantApprovalRequired[name]; !ok {
			t.Errorf("tool %s is in the group table but has no approval classification in this test", name)
		}
		if _, ok := wantRememberable[name]; !ok {
			t.Errorf("tool %s is in the group table but has no Rememberable classification in this test", name)
		}
	}

	states := []struct {
		name string
		cfg  config
	}{
		{"default", config{}},
		{"browser only", config{Tools: toolConfig{Browser: boolPtr(true)}}},
		{"desktop only", config{Tools: toolConfig{Desktop: boolPtr(true)}}},
		{"all", fullToolConfig()},
	}
	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			a := &app{cfg: st.cfg}
			opts := a.surfaceOptions()
			want := toolsurface.Enabled(opts)

			// Mounted tools, in mount order.
			var mounted []string
			for _, tl := range a.tools() {
				mounted = append(mounted, tl.Name())
			}
			if strings.Join(mounted, ",") != strings.Join(want, ",") {
				t.Fatalf("mounted tools = %v, want %v", mounted, want)
			}
			if names := a.toolNames(); strings.Join(names, ",") != strings.Join(want, ",") {
				t.Fatalf("toolNames = %v, want %v", names, want)
			}

			// The prompt's Tools line names exactly the mounted tools.
			text := prompt.DefaultInstructions(opts, "")
			wantLine := "Tools: " + strings.Join(want, ", ") + "."
			if line := toolsPromptLine(text); line != wantLine {
				t.Errorf("Tools line = %q, want %q", line, wantLine)
			}

			// Schema count and size match the mounted tools.
			total := 0
			for _, tl := range a.tools() {
				st, ok := tl.(tool.SchemaTool)
				if !ok {
					t.Fatalf("%s has no schema", tl.Name())
				}
				raw, err := json.Marshal(st.Schema())
				if err != nil {
					t.Fatalf("%s schema does not marshal: %v", tl.Name(), err)
				}
				total += len(raw) + len(tl.Description())
			}
			if got := toolSchemaChars(st.cfg); got != total {
				t.Errorf("toolSchemaChars = %d, want %d", got, total)
			}

			// Approval and Rememberable follow the group table for every
			// mounted tool.
			for _, name := range want {
				if got, ok := wantApprovalRequired[name]; !ok || approval.RequiresApproval(name) != got {
					t.Errorf("%s RequiresApproval = %v, want %v", name, approval.RequiresApproval(name), got)
				}
				if got, ok := wantRememberable[name]; !ok || approval.Rememberable(name) != got {
					t.Errorf("%s Rememberable = %v, want %v", name, approval.Rememberable(name), got)
				}
			}
		})
	}

	// The desktop group only mounts where the desktop tools exist.
	desktopOnly := toolsurface.Enabled(config{Tools: toolConfig{Desktop: boolPtr(true)}}.surfaceOptions(desktop.Supported(), false))
	if desktop.Supported() != strings.Contains(strings.Join(desktopOnly, ","), "desktop_screenshot") {
		t.Errorf("desktop-only surface = %v, desktop supported = %v", desktopOnly, desktop.Supported())
	}
}

// toolsPromptLine returns the Tools: line of an instructions block.
func toolsPromptLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "Tools: ") {
			return line
		}
	}
	return ""
}

// TestDefaultSurfaceBudget keeps the default tool surface small: at most 21
// tools (core plus the browser group, on by default since 2026-12-26), at
// most 10,000 schema characters and at most 11 non-rememberable tools; the
// full-open surface stays at 50 tools and 18,450 schema characters (raised
// from 17,109 by ask_user's option objects and multi_select, P0-3).
func TestDefaultSurfaceBudget(t *testing.T) {
	def := toolsurface.DefaultNames()
	if len(def) > 21 {
		t.Fatalf("default surface has %d tools, want at most 21: %v", len(def), def)
	}
	defChars := toolSchemaChars(config{})
	if defChars > 10000 {
		t.Fatalf("default schema size = %d characters, want at most 10000", defChars)
	}
	nonRememberable := 0
	for _, name := range def {
		if !approval.Rememberable(name) {
			nonRememberable++
		}
	}
	if nonRememberable > 11 {
		t.Fatalf("default surface has %d non-rememberable tools, want at most 11", nonRememberable)
	}

	full := toolsurface.Names()
	if len(full) > 50 {
		t.Fatalf("full surface has %d tools, want at most 50", len(full))
	}
	fullChars := toolSchemaChars(fullToolConfig())
	if fullChars > 18450 {
		t.Fatalf("full schema size = %d characters, want at most 18450", fullChars)
	}
	t.Logf("default surface: %d tools, %d schema chars, %d non-rememberable; full: %d tools, %d schema chars",
		len(def), defChars, nonRememberable, len(full), fullChars)
}

// TestConfigToolsMigration checks an older config without a tools field
// moves once to the trimmed default surface: it keeps its other fields,
// writes tools.migrated, says so once and not on the next load.
func TestConfigToolsMigration(t *testing.T) {
	isolateProfile(t)
	path := mustConfigPath(t)
	old := `{
  "provider": "openai",
  "baseURL": "https://api.openai.com/v1",
  "model": "m",
  "theme": "dark",
  "approval": "auto",
  "sandbox": "workspace_write",
  "projects": [],
  "memory": {"enabled": false},
  "extensions": {"otel": true},
  "compaction": {"enabled": false}
}`
	writeSignedConfig(t, path, old)

	cfg := loadConfig()
	if !cfg.toolsTrimmed {
		t.Error("the first load after the migration did not flag toolsTrimmed")
	}
	if !cfg.Tools.Migrated {
		t.Error("the migrated config lacks tools.migrated")
	}
	got := toolsurface.Enabled(cfg.surfaceOptions(desktop.Supported(), false))
	if strings.Join(got, ",") != strings.Join(toolsurface.DefaultNames(), ",") {
		t.Errorf("migrated surface = %v, want the default %v", got, toolsurface.DefaultNames())
	}
	if cfg.memoryOn() {
		t.Error("memory is on after migrating an old config that turned it off")
	}
	// The rewrite kept the fields the old config had.
	if !cfg.Extensions.otel() {
		t.Error("the migration dropped extensions.otel")
	}
	if cfg.Compaction.enabled() {
		t.Error("the migration dropped compaction.enabled=false")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"migrated": true`) {
		t.Errorf("config.json on disk lacks tools.migrated:\n%s", data)
	}
	if !strings.Contains(string(data), `"otel": true`) {
		t.Errorf("config.json on disk lost extensions.otel:\n%s", data)
	}

	// The second load does not migrate or notify again.
	again := loadConfig()
	if again.toolsTrimmed {
		t.Error("a second load flagged toolsTrimmed again")
	}
	if !again.Tools.Migrated {
		t.Error("a second load lost tools.migrated")
	}

	// reportToolsTrimmed clears the flag and shows the one-time toast.
	a := newTestApp(t, again)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.cfg.toolsTrimmed = true
	a.reportToolsTrimmed()
	tt.Frame()
	if a.cfg.toolsTrimmed {
		t.Error("reportToolsTrimmed did not clear the flag")
	}
	if !tt.HasText("Tools were trimmed to the core set") {
		t.Fatalf("the migration toast is missing: %q", tt.Texts())
	}
	a.reportToolsTrimmed()
	if a.cfg.toolsTrimmed {
		t.Error("a second reportToolsTrimmed set the flag")
	}
}

// TestToolsSettingsPersist checks the tools card in the settings: its
// switches save tools.<group> to config.json and a reloaded app mounts the
// tools of the groups turned on.
func TestToolsSettingsPersist(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Tools", "Browser", "Memory", "Remote (SSH)", "Script", "Install", "Research"} {
		if !tt.HasText(want) {
			t.Fatalf("the model page lacks the tools card text %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Tool schemas:") {
		t.Fatalf("the tools card still shows the schema size hint: %q", tt.Texts())
	}
	if !a.fToolBrowser.Peek() {
		t.Fatal("Browser starts off; want on by default")
	}
	clickToolsSwitch(t, tt, "Browser")
	clickToolsSwitch(t, tt, "Memory")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	cfg := loadConfig()
	if cfg.Tools.Browser == nil || *cfg.Tools.Browser {
		t.Fatalf("tools.browser = %v, want false (Browser is on by default, the switch turned it off)", cfg.Tools.Browser)
	}
	if !cfg.memoryOn() {
		t.Fatalf("memory is off after the Memory switch was turned on: %+v", cfg.Tools)
	}
	if cfg.Memory.Enabled == nil || !*cfg.Memory.Enabled {
		t.Errorf("memory.enabled = %v, want true (kept in sync with tools.memory)", cfg.Memory.Enabled)
	}
	reloaded := &app{cfg: cfg}
	names := strings.Join(reloaded.toolNames(), ",")
	for _, want := range []string{"memory_read", "worklog_write"} {
		if !strings.Contains(names, want) {
			t.Errorf("a reloaded app lacks %s: %s", want, names)
		}
	}
	if strings.Contains(names, "browser_open") || strings.Contains(names, "desktop_screenshot") || strings.Contains(names, "research") {
		t.Errorf("a reloaded app mounts a group left off: %s", names)
	}
}

// clickToolsSwitch scrolls the model page until the toggle labeled label is
// on screen and clicks its middle.
func clickToolsSwitch(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 20; i++ {
		if info, ok := tt.AccessByRole(ui.RoleToggleButton, label); ok && !info.Offscreen {
			b := info.Bounds
			tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 100)
		tt.Frame()
	}
	t.Fatalf("could not reach the %s switch: %q", label, tt.Texts())
}

// TestToolsSettingsFold checks the tools card: each group starts folded, a
// click on its title opens the list of its tools with their names and
// descriptions, a second click closes it, and the switch in the heading row
// still turns the group off (Browser is on by default).
func TestToolsSettingsFold(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("browser_open") {
		t.Fatalf("the browser tools show before their title is clicked: %q", tt.Texts())
	}
	if !a.fToolBrowser.Peek() {
		t.Fatal("Browser starts off; want on by default")
	}
	clickInSettings(t, tt, "Browser")
	for _, want := range []string{"browser_open", "browser_snapshot", "browser_screenshot",
		"browser_click", "browser_type", "browser_eval",
		"Open a URL or local HTML file in the right-panel browser and wait."} {
		if !tt.HasText(want) {
			t.Fatalf("the open browser list lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("desktop_screenshot") {
		t.Fatalf("another group's tools show with only Browser open: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Browser")
	if tt.HasText("browser_open") {
		t.Fatalf("the browser list stays open after its title is clicked again: %q", tt.Texts())
	}
	clickToolsSwitch(t, tt, "Browser")
	if a.fToolBrowser.Peek() {
		t.Fatal("the Browser switch did not turn the default-on group off")
	}
}

// TestToolsSettingsDescriptions checks that every tool of a switchable group
// has a description in both languages, and that the English one is the tool's
// own description.
func TestToolsSettingsDescriptions(t *testing.T) {
	mounted := map[string]string{}
	for _, tl := range (&app{cfg: fullToolConfig()}).tools() {
		mounted[tl.Name()] = tl.Description()
	}
	for _, g := range toolsurface.All() {
		if !g.Switchable() {
			continue
		}
		for _, name := range g.Tools {
			d, ok := toolTexts[name]
			if !ok {
				t.Errorf("%s has no description in the tools card", name)
				continue
			}
			if strings.TrimSpace(d[0]) == "" || strings.TrimSpace(d[1]) == "" {
				t.Errorf("%s description is empty: %q", name, d)
			}
			if got, ok := mounted[name]; ok && got != d[0] {
				t.Errorf("%s description = %q, the tool says %q", name, d[0], got)
			}
		}
	}
}
