package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/approval"
	"yy/internal/sandbox"
	"yy/internal/tools"
)

// TestZeroConfigDefaults pins the first-run configuration: a fresh profile
// works without writing any config, with the safe defaults on and every
// optional extension off.
func TestZeroConfigDefaults(t *testing.T) {
	isolateProfile(t)
	cfg := loadConfig()
	if cfg.provider() != "openai" {
		t.Errorf("provider = %q, want openai", cfg.provider())
	}
	if cfg.Approval != "ask" {
		t.Errorf("approval = %q, want network", cfg.Approval)
	}
	if got := cfg.sandboxMode(); got != sandbox.WorkspaceWrite {
		t.Errorf("sandbox = %v, want workspace_write", got)
	}
	if !cfg.Compaction.enabled() {
		t.Error("compaction is off by default, want on")
	}
	if got := cfg.Compaction.threshold(); got != DefaultCompactPercent {
		t.Errorf("compaction threshold = %d, want %d", got, DefaultCompactPercent)
	}
	for name, on := range map[string]bool{
		"todo":            cfg.Extensions.todo(),
		"plan":            cfg.Extensions.plan(),
		"file_memory":     cfg.Extensions.fileMemory(),
		"llm_classifier":  cfg.Extensions.llmClassifier(),
		"otel":            cfg.Extensions.otel(),
		"mcp.mount":       cfg.MCP.mountTools(),
		"skills.provider": cfg.Skills.provider(),
	} {
		if on {
			t.Errorf("%s is on by default, want off", name)
		}
	}
	if len(cfg.MCPServers) != 0 {
		t.Errorf("MCP servers = %v, want none", cfg.MCPServers)
	}
	if !cfg.Tools.web() {
		t.Error("fetch_url is off by default, want on")
	}
	if !cfg.trashSessions() {
		t.Error("trashSessions is off by default, want on")
	}
	if got, want := cfg.outputMaxChars(), tools.DefaultOutputMaxChars; got != want {
		t.Errorf("outputMaxChars = %d, want %d", got, want)
	}
	// A config that names unsafe starts in the default mode: unsafe is session-only.
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, path, `{"approval":"unsafe"}`)
	if got := loadConfig().Approval; got != approval.Default.String() {
		t.Errorf("stored approval unsafe loaded as %q, want %q", got, approval.Default)
	}
}

// TestLegacyConfigMovesToYYDir checks a config still at the old
// <user config dir>/yy/config.json is read and moved to %USERPROFILE%\.yy.
func TestLegacyConfigMovesToYYDir(t *testing.T) {
	home, appdata := isolateHome(t)
	legacyDir := filepath.Join(appdata, "yy")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(legacyDir, "config.json")
	writeSignedConfig(t, legacy, `{"model":"gpt-legacy"}`)
	if got := loadConfig().Model; got != "gpt-legacy" {
		t.Fatalf("loadConfig model = %q, want the legacy config's model", got)
	}
	moved := filepath.Join(home, ".yy", "config.json")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("config.json was not moved to %s: %v", moved, err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("old config.json is still there: %v", err)
	}
}

// TestSecurityDocStatesBoundaries locks the statements docs/2026-12-19-security.md must
// keep making: the shell's OS sandbox on Windows and Linux and its limits
// (reads outside the hidden credential folders are not blocked, the network
// is only blocked by the proxy switch), approval is not an isolation
// boundary, untrusted folders skip project instructions and skills, and the
// key and transcripts are plaintext with 0600 permissions.
func TestSecurityDocStatesBoundaries(t *testing.T) {
	raw, err := os.ReadFile("../../docs/2026-12-19-security.md")
	if err != nil {
		t.Fatalf("read docs/2026-12-19-security.md: %v", err)
	}
	doc := string(raw)
	for _, want := range []string{
		"Windows 与 Linux 有 OS 级沙箱",
		"只拦写、不拦读（凭据目录除外）",
		"凭据目录对命令隐藏",
		"网络默认不拦",
		"Fail-Closed",
		"审批是防误操作，不是隔离边界",
		"未信任目录不加载 AGENTS.md 与项目 skills",
		"0600",
		"auth.json",
		"明文",
		"以当前用户权限运行",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs/2026-12-19-security.md does not state %q", want)
		}
	}
}

// TestReadmeCoversBuildAndHeadless keeps the README usable from a clean
// checkout: build command, config path, headless flags and command table.
func TestReadmeCoversBuildAndHeadless(t *testing.T) {
	raw, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	doc := string(raw)
	for _, want := range []string{
		"-H=windowsgui",
		"config.json",
		"yy -p",
		"--json",
		"yy mcp",
		"/unsafe",
		"/tools",
		"docs/2026-12-19-security.md",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("README.md does not mention %q", want)
		}
	}
}
