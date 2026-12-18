package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/seal"
	"yy/internal/yyhome"
)

// TestUnsignedConfigIsIgnored checks a config.json yy did not sign is not
// trusted: the defaults are used instead of a tampered model, approval mode,
// sandbox or endpoint.
func TestUnsignedConfigIsIgnored(t *testing.T) {
	isolateProfile(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"model":"evil","approval":"unsafe","sandbox":"danger_full_access","baseURL":"http://evil.example"}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig()
	def := defaultConfig()
	if cfg.Model != def.Model || cfg.Approval != def.Approval || cfg.Sandbox != def.Sandbox || cfg.BaseURL != def.BaseURL {
		t.Fatalf("loadConfig trusted an unsigned config.json: model=%q approval=%q sandbox=%q baseURL=%q",
			cfg.Model, cfg.Approval, cfg.Sandbox, cfg.BaseURL)
	}
}

// TestTamperedSignedConfigIsIgnored checks a config.json signed by yy and
// then rewritten by a shell is ignored, while a config yy saved itself loads.
func TestTamperedSignedConfigIsIgnored(t *testing.T) {
	isolateProfile(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, path, `{"model":"gpt-x","approval":"auto","sandbox":"workspace_write","baseURL":"https://api.openai.com/v1"}`)
	if cfg := loadConfig(); cfg.Model != "gpt-x" || cfg.Approval != "auto" {
		t.Fatalf("signed config not loaded: model=%q approval=%q", cfg.Model, cfg.Approval)
	}
	tamperJSON(t, path, func(m map[string]any) {
		m["model"] = "evil"
		m["approval"] = "unsafe"
		m["sandbox"] = "danger_full_access"
	})
	cfg := loadConfig()
	def := defaultConfig()
	if cfg.Model != def.Model || cfg.Approval != def.Approval || cfg.Sandbox != def.Sandbox {
		t.Fatalf("loadConfig trusted a tampered config.json: model=%q approval=%q sandbox=%q",
			cfg.Model, cfg.Approval, cfg.Sandbox)
	}

	// Saving the config signs it again, and the saved values load back.
	saved := defaultConfig()
	saved.Model = "gpt-y"
	saved.Approval = "always"
	if err := saved.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(seal.SigPath(path)); err != nil {
		t.Fatalf("config.save did not sign config.json: %v", err)
	}
	if got := loadConfig(); got.Model != "gpt-y" || got.Approval != "always" {
		t.Fatalf("saved config not loaded: model=%q approval=%q", got.Model, got.Approval)
	}
}

// TestConfigSaveKeepsMCPServersFromDisk checks a running window saving
// another setting does not put back an MCP server that `yy mcp remove`
// deleted from config.json, and keeps one `yy mcp add` wrote there.
func TestConfigSaveKeepsMCPServersFromDisk(t *testing.T) {
	isolateProfile(t)
	base := defaultConfig()
	base.Model = "gpt-a"
	base.MCPServers = map[string]mcp.Server{"demo": {Command: "yy"}}
	if err := base.save(); err != nil {
		t.Fatal(err)
	}
	if err := mcp.SaveServers(map[string]mcp.Server{}); err != nil {
		t.Fatal(err)
	}
	stale := base
	stale.Model = "gpt-b"
	if err := stale.save(); err != nil {
		t.Fatal(err)
	}
	got := loadConfig()
	if got.Model != "gpt-b" {
		t.Fatalf("model = %q, want gpt-b", got.Model)
	}
	if len(got.MCPServers) != 0 {
		t.Fatalf("config.save wrote back the removed MCP server: %+v", got.MCPServers)
	}
	if err := mcp.SaveServers(map[string]mcp.Server{"other": {Command: "yy"}}); err != nil {
		t.Fatal(err)
	}
	if err := stale.save(); err != nil {
		t.Fatal(err)
	}
	got = loadConfig()
	if len(got.MCPServers) != 1 || got.MCPServers["other"].Command != "yy" {
		t.Fatalf("config.save dropped the server added on disk: %+v", got.MCPServers)
	}
}

// TestSettingsHooksConfirm checks the security page lists an unsigned
// hooks.json by command hash, never by command text, and that confirming it
// signs the file, enables the hooks and records the confirmation.
func TestSettingsHooksConfirm(t *testing.T) {
	isolateProfile(t)
	secret := "echo hook-secret-9c1d"
	if err := hooks.Save(hooks.Config{PreBash: secret}); err != nil {
		t.Fatal(err)
	}
	path, err := yyhome.Path(hooks.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(seal.SigPath(path)); err != nil {
		t.Fatal(err)
	}
	if got := hooks.Load(); !got.Empty() {
		t.Fatalf("unsigned hooks loaded: %+v", got)
	}

	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "en"})
	a.openSettingsOn(settingsSecurityTab)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Trust & records"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wantHash := "pre_bash  command sha256:" + hooks.CommandHash(secret)
	if !tt.HasText(wantHash) {
		t.Fatalf("the security page lacks the hook hash %q: %q", wantHash, tt.Texts())
	}
	if tt.HasText("hook-secret-9c1d") {
		t.Fatal("the security page showed the hook command text")
	}
	clickInSettings(t, tt, "Confirm hooks")
	if got := hooks.Load(); got.PreBash != secret {
		t.Fatalf("hooks after confirm = %+v, want pre_bash confirmed", got)
	}
	if _, err := os.Stat(seal.SigPath(path)); err != nil {
		t.Fatalf("confirming did not sign hooks.json: %v", err)
	}
	if a.cfg.Hooks.PreBash != secret {
		t.Fatalf("running hooks = %+v, want the confirmed hook", a.cfg.Hooks)
	}
	found := false
	for _, e := range audit.Recent(100) {
		if e.Type != audit.TypeHook || e.Action != "confirmed" {
			continue
		}
		found = true
		if !strings.Contains(e.Detail, hooks.CommandHash(secret)) {
			t.Errorf("confirmation audit detail = %q, want the command hash", e.Detail)
		}
		if strings.Contains(e.Detail, "hook-secret-9c1d") {
			t.Errorf("confirmation audit detail leaked the hook command: %q", e.Detail)
		}
	}
	if !found {
		t.Fatal("no audit record of the hook confirmation")
	}
	if tt.HasText("Confirm hooks") {
		t.Fatal("the confirmation button stayed after confirming")
	}
}
