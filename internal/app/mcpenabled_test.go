package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/mcp"
)

// TestMCPDisabledServerNotMounted checks a disabled server is not started and
// its tools are not offered: request_tools is not mounted and the model's tool
// schemas carry nothing from the server. An enabled server still mounts them.
func TestMCPDisabledServerNotMounted(t *testing.T) {
	_, _ = isolateHome(t)
	url := fakeMCPManyHTTP(t, "echo")
	trusted := true

	off := false
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, t.TempDir(), baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"s": {URL: url, Enabled: &off}}
		c.MCP = mcpConfig{MountTools: boolPtr(true)}
	})
	if a.requestToolsOn() {
		t.Fatal("request_tools should be off with only a disabled server")
	}
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	raw, _ := json.Marshal(fm.bodyAt(0)["tools"])
	if strings.Contains(string(raw), "request_tools") || strings.Contains(string(raw), "mcp__s__") {
		t.Fatalf("disabled server's tools were mounted: %s", raw)
	}
	// The context block names only enabled servers.
	if block := a.contextBlock(a.cur); strings.Contains(block, "<mcp>") {
		t.Fatalf("disabled server listed in the context block: %q", block)
	}
	// /mcp marks the disabled server; /doctor counts the enabled ones.
	sendPrompt(t, tt, "/mcp")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "(disabled)") {
		t.Fatalf("/mcp reply = %q, want a disabled mark", reply)
	}
	sendPrompt(t, tt, "/doctor")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "MCP servers: 0 of 1 on") {
		t.Fatalf("/doctor reply = %q, want the enabled count", reply)
	}

	// The same server with enabled true (or no field) is mounted again.
	on := true
	fm2, baseURL2 := newFakeModel(t, modelTurn{text: "ok"})
	a2, tt2 := appInProject(t, t.TempDir(), baseURL2, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"s": {URL: url, Enabled: &on}}
		c.MCP = mcpConfig{MountTools: boolPtr(true)}
	})
	if !a2.requestToolsOn() {
		t.Fatal("request_tools should be on with an enabled server")
	}
	sendPrompt(t, tt2, "hello")
	waitTurnDone(t, tt2, a2, 2)
	raw2, _ := json.Marshal(fm2.bodyAt(0)["tools"])
	if !strings.Contains(string(raw2), "request_tools") {
		t.Fatalf("enabled server's tools were not mounted: %s", raw2)
	}
	if strings.Contains(string(raw2), "mcp__s__echo") {
		t.Fatalf("enabled server's tool should stay behind request_tools: %s", raw2)
	}
}

// TestMCPEnabledDefaultsTrue checks a server without an enabled field counts
// as on, and the settings dialog's per-server switches are saved back into
// config.json while the server's own settings stay untouched.
func TestMCPEnabledDefaultsTrue(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{
		BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark",
		MCPServers: map[string]mcp.Server{
			"dbx": {Command: "dbx", Args: []string{"serve"}},
			"web": {URL: "http://127.0.0.1:9/mcp", Enabled: boolPtr(false)},
		},
		MCP: mcpConfig{MountTools: boolPtr(true)},
	})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	a.openSettingsOn(settingsModelTab)
	tt.Frame()
	dbxSig, ok := a.fMCPEnabled["dbx"]
	if !ok || !dbxSig.Peek() {
		t.Fatalf("a server without enabled should show on: %v", a.fMCPEnabled)
	}
	webSig, ok := a.fMCPEnabled["web"]
	if !ok || webSig.Peek() {
		t.Fatalf("a disabled server should show off: %v", a.fMCPEnabled)
	}

	// Turn dbx off and web on, then save.
	dbxSig.Set(false)
	webSig.Set(true)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.MCPServers["dbx"].EnabledOn() {
		t.Fatal("dbx still enabled in memory after save")
	}
	if !a.cfg.MCPServers["web"].EnabledOn() {
		t.Fatal("web still disabled in memory after save")
	}

	servers, err := mcp.LoadServers()
	if err != nil {
		t.Fatal(err)
	}
	if servers["dbx"].EnabledOn() || !servers["web"].EnabledOn() {
		t.Fatalf("saved enabled states = %+v", servers)
	}
	if servers["dbx"].Command != "dbx" || len(servers["dbx"].Args) != 1 || servers["dbx"].Args[0] != "serve" {
		t.Fatalf("disable lost dbx's settings: %+v", servers["dbx"])
	}
	if servers["web"].URL != "http://127.0.0.1:9/mcp" {
		t.Fatalf("enable lost web's settings: %+v", servers["web"])
	}
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"enabled": false`) {
		t.Fatalf("config lacks enabled false: %s", raw)
	}
	var doc struct {
		MCPServers map[string]map[string]any `json:"mcp_servers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if v, ok := doc.MCPServers["dbx"]["enabled"]; !ok || v != false {
		t.Fatalf("dbx saved enabled = %v, want false: %s", v, raw)
	}
	if _, ok := doc.MCPServers["web"]["enabled"]; ok {
		t.Fatalf("web should omit enabled: %s", raw)
	}
}
