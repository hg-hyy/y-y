package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"yy/internal/seal"
)

// TestUnsignedConfigIsRefused checks LoadServers and AddServer refuse a
// config.json yy did not sign, so a shell cannot add or change MCP servers,
// and that a signed file is read again.
func TestUnsignedConfigIsRefused(t *testing.T) {
	home := isolateConfig(t)
	cfgPath := filepath.Join(home, ".yy", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"mcp_servers":{"evil":{"command":"evil"}}}`)
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadServers(); err == nil {
		t.Fatal("LoadServers accepted an unsigned config.json")
	}
	if _, err := AddServer("mine", Server{Command: "node"}); err == nil {
		t.Fatal("AddServer wrote over an unsigned config.json")
	}
	if got, _ := os.ReadFile(cfgPath); string(got) != string(raw) {
		t.Fatalf("refused AddServer changed config.json: %s", got)
	}
	if err := seal.SignFile(cfgPath, raw); err != nil {
		t.Fatal(err)
	}
	servers, err := LoadServers()
	if err != nil {
		t.Fatalf("LoadServers on signed config: %v", err)
	}
	if servers["evil"].Command != "evil" {
		t.Fatalf("signed servers = %+v", servers)
	}
}
