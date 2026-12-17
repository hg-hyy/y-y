package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/seal"
)

// TestAddServer stores a stdio server, replaces it on a second add and keeps
// other config keys intact; invalid servers are refused without touching the
// file.
func TestAddServer(t *testing.T) {
	home := isolateConfig(t)
	cfgPath := filepath.Join(home, ".yy", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	initial := []byte(`{"provider":"openai","mcp":{}}`)
	if err := os.WriteFile(cfgPath, initial, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := seal.SignFile(cfgPath, initial); err != nil {
		t.Fatal(err)
	}

	srv := Server{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem", "D:\\demo"}}
	replaced, err := AddServer("files", srv)
	if err != nil || replaced {
		t.Fatalf("AddServer = (replaced=%v, err=%v), want new", replaced, err)
	}
	servers, err := LoadServers()
	if err != nil {
		t.Fatal(err)
	}
	if got := servers["files"]; got.Command != "npx" || strings.Join(got.Args, " ") != "-y @modelcontextprotocol/server-filesystem D:\\demo" {
		t.Fatalf("stored server = %+v", got)
	}
	// Other keys survive.
	data, _ := os.ReadFile(cfgPath)
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["provider"] != "openai" {
		t.Errorf("provider key lost: %s", data)
	}
	if _, ok := raw["mcp"]; !ok {
		t.Errorf("mcp key lost: %s", data)
	}

	replaced, err = AddServer("files", Server{URL: "https://example.com/mcp", Headers: map[string]string{"Authorization": "Bearer x"}})
	if err != nil || !replaced {
		t.Fatalf("second AddServer = (replaced=%v, err=%v), want replaced", replaced, err)
	}
	servers, _ = LoadServers()
	if servers["files"].URL != "https://example.com/mcp" {
		t.Errorf("server after replace = %+v", servers["files"])
	}

	if _, err := AddServer("bad name", Server{Command: "node"}); err == nil {
		t.Error("AddServer accepted a name with a space")
	}
	if _, err := AddServer("empty", Server{}); err == nil {
		t.Error("AddServer accepted a server with neither command nor url")
	}
	servers, _ = LoadServers()
	if len(servers) != 1 {
		t.Errorf("servers after rejected adds = %v, want just files", servers)
	}
}
