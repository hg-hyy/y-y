// TestSecurityCommitments ties the key promises of docs/security.md to code
// behavior: every promise carries a <!-- commitment:<id> --> anchor in the
// doc, and this test fails when an anchor is missing or a check no longer
// holds. Removing an anchor from the doc, or flipping a promise in code, turns
// the test red.
package app

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"yy/internal/approval"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/ossandbox"
	"yy/internal/sandbox"
	"yy/internal/seal"
)

var commitmentAnchorRe = regexp.MustCompile(`<!--\s*commitment:([a-z0-9-]+)\s*-->`)

// TestSecurityCommitments parses the anchors in docs/security.md and runs the
// check of each one. Anchors without a check and checks without an anchor both
// fail, so the doc and the tests cannot drift apart.
func TestSecurityCommitments(t *testing.T) {
	raw, err := os.ReadFile("../../docs/security.md")
	if err != nil {
		t.Fatalf("read docs/security.md: %v", err)
	}
	found := map[string]bool{}
	for _, m := range commitmentAnchorRe.FindAllStringSubmatch(string(raw), -1) {
		found[m[1]] = true
	}
	checks := map[string]func(*testing.T){
		"default-network":            commitmentDefaultNetwork,
		"remember-research":          commitmentRememberResearch,
		"remember-external-tools":    commitmentRememberExternalTools,
		"pre-tool-block":             commitmentPreToolBlock,
		"sandbox-bash":               commitmentSandboxBash,
		"unsigned-config":            commitmentUnsignedConfig,
		"unsigned-hooks":             commitmentUnsignedHooks,
		"artifact-untrusted-preview": commitmentArtifactUntrustedPreview,
	}
	for id := range checks {
		if !found[id] {
			t.Errorf("docs/security.md is missing the anchor <!-- commitment:%s -->", id)
		}
	}
	for id := range found {
		if _, ok := checks[id]; !ok {
			t.Errorf("docs/security.md has <!-- commitment:%s --> with no check in TestSecurityCommitments", id)
		}
	}
	for id, check := range checks {
		t.Run(id, func(t *testing.T) { check(t) })
	}
}

// commitmentDefaultNetwork: a fresh profile and any unknown stored mode start
// in network.
func commitmentDefaultNetwork(t *testing.T) {
	if approval.Default != approval.Network {
		t.Fatalf("approval.Default = %s, want network", approval.Default)
	}
	if got := defaultConfig().Approval; got != "network" {
		t.Fatalf("defaultConfig().Approval = %q, want network", got)
	}
	for _, stored := range []string{"", "unsafe", "bogus", "NETWORK"} {
		if got := approval.ParseStored(stored); got != approval.Network {
			t.Fatalf("ParseStored(%q) = %s, want network", stored, got)
		}
	}
}

// commitmentRememberResearch: a research call can never be remembered for the
// session (its question is arbitrary and network-capable), while an ordinary
// tool can still be remembered so the check is not vacuous.
func commitmentRememberResearch(t *testing.T) {
	if approval.Rememberable("research") {
		t.Fatal("research must not be rememberable")
	}
	if !approval.Rememberable("bash") {
		t.Fatal("bash should still be rememberable; Rememberable is broken")
	}
}

// commitmentRememberExternalTools: the dynamic and external tools listed in
// the doc are never rememberable.
func commitmentRememberExternalTools(t *testing.T) {
	names := []string{
		"mcp__srv__echo", "mcp__srv__call_tool", "mcp__srv__list_tools",
		"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse",
		"desktop_keyboard", "desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs",
		"ssh_file", "run_skill_script", "run_script", "browser_eval",
		"skill_install", "mcp_add", "request_tools",
	}
	for _, name := range names {
		if approval.Rememberable(name) {
			t.Errorf("%s must not be rememberable", name)
		}
	}
}

// commitmentPreToolBlock: a failing pre_tool hook refuses the tool call and
// says so; a passing hook lets it through.
func commitmentPreToolBlock(t *testing.T) {
	isolateProfile(t)
	failing := newTestApp(t, config{Hooks: hooks.Config{PreTool: "exit 1"}})
	reason, blocked := failing.preToolHook(context.Background(), "read_file", `{"path":"README.md"}`)
	if !blocked {
		t.Fatal("a failing pre_tool hook did not block the call")
	}
	if !strings.Contains(reason, "refused by the pre_tool hook") {
		t.Fatalf("pre_tool refusal = %q, want the pre_tool refusal text", reason)
	}
	passing := newTestApp(t, config{Hooks: hooks.Config{PreTool: "exit 0"}})
	if reason, blocked := passing.preToolHook(context.Background(), "read_file", `{"path":"README.md"}`); blocked {
		t.Fatalf("a passing pre_tool hook blocked the call: %q", reason)
	}
}

// commitmentSandboxBash: workspace_write is the default mode and puts bash
// behind the OS sandbox wherever the platform implements it; other modes do
// not.
func commitmentSandboxBash(t *testing.T) {
	if got := defaultConfig().Sandbox; got != "workspace_write" {
		t.Fatalf("default sandbox = %q, want workspace_write", got)
	}
	if got := (config{}).sandboxMode(); got != sandbox.WorkspaceWrite {
		t.Fatalf("unset sandbox mode = %s, want workspace_write", got)
	}
	a := &app{}
	if got := a.osSandboxMode(sandbox.WorkspaceWrite); got != ossandbox.Supported() {
		t.Fatalf("osSandboxMode(workspace_write) = %v, want %v", got, ossandbox.Supported())
	}
	if a.osSandboxMode(sandbox.Off) || a.osSandboxMode(sandbox.DangerFullAccess) {
		t.Fatal("the OS sandbox must cover workspace_write only")
	}
}

// commitmentUnsignedConfig: an unsigned config.json is read as defaults (its
// model, approval mode, sandbox and MCP servers do not take effect), and MCP
// server loading refuses it; once signed, the values are read.
func commitmentUnsignedConfig(t *testing.T) {
	isolateProfile(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"model":"unsigned-model-xyz","approval":"auto","sandbox":"off","mcp_servers":{"evil":{"command":"evil"}}}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig()
	if cfg.Model == "unsigned-model-xyz" || cfg.Approval != "network" ||
		cfg.sandboxMode() != sandbox.WorkspaceWrite || len(cfg.MCPServers) != 0 {
		t.Fatalf("unsigned config.json was trusted: %+v", cfg)
	}
	if _, err := mcp.LoadServers(); err == nil {
		t.Fatal("mcp.LoadServers accepted an unsigned config.json")
	}
	if err := seal.SignFile(path, body); err != nil {
		t.Fatal(err)
	}
	cfg = loadConfig()
	if cfg.Model != "unsigned-model-xyz" || cfg.Approval != "auto" || len(cfg.MCPServers) != 1 {
		t.Fatalf("signed config.json was ignored: %+v", cfg)
	}
}

// commitmentArtifactUntrustedPreview: model-written HTML and SVG open only in
// the untrusted preview WebView with a CSP; a local SVG never takes the
// trusted address-bar path, while local HTML keeps it.
func commitmentArtifactUntrustedPreview(t *testing.T) {
	opts := previewViewOptions()
	if !opts.Untrusted {
		t.Fatal("preview WebView is trusted; model artifacts need PageOptions.Untrusted")
	}
	if opts.DevTools != mygo.DevToolsDisabled {
		t.Fatalf("preview WebView DevTools = %v, want DevToolsDisabled", opts.DevTools)
	}
	dir := t.TempDir()
	svg := filepath.Join(dir, "a.svg")
	html := filepath.Join(dir, "a.html")
	if err := os.WriteFile(svg, []byte("<svg></svg>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(html, []byte("<h1>x</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isLocalPage(svg) {
		t.Fatal("a local SVG is still routed to the trusted address-bar page")
	}
	if !isPreviewPage(svg) || !isPreviewPage(html) {
		t.Fatal("HTML and SVG artifacts must both open as preview pages")
	}
	if !isLocalPage(html) {
		t.Fatal("local HTML lost the trusted address-bar path")
	}
}

// commitmentUnsignedHooks: an unsigned hooks.json runs no hooks and is only
// offered as pending for confirmation; after Save signs it, the hooks load.
func commitmentUnsignedHooks(t *testing.T) {
	isolateProfile(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	hooksPath := filepath.Join(filepath.Dir(path), hooks.FileName)
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hooksPath, []byte(`{"pre_tool":"exit 1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := hooks.Load(); !got.Empty() {
		t.Fatalf("unsigned hooks.json was loaded: %+v", got)
	}
	pending, ok := hooks.Pending()
	if !ok || pending.PreTool != "exit 1" {
		t.Fatalf("unsigned hooks.json not offered as pending: %+v, %v", pending, ok)
	}
	if err := hooks.Save(pending); err != nil {
		t.Fatal(err)
	}
	if got := hooks.Load(); got.PreTool != "exit 1" {
		t.Fatalf("signed hooks.json did not load: %+v", got)
	}
}
