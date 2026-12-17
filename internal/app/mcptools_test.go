package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/mcp"
)

// TestMCPLongOutputSaved calls a mounted MCP tool whose answer is longer
// than the model's cap: the model sees the capped answer with the omission
// marker and the complete answer is saved under the chat's outputs folder.
func TestMCPLongOutputSaved(t *testing.T) {
	_, _ = isolateHome(t)
	dir := t.TempDir()
	url := fakeMCPHTTP(t, "echo", "Echo text back", "text")
	long := strings.Repeat("abcdefghij", 2500) // 25000 characters
	args, _ := json.Marshal(map[string]string{"text": long})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "mcp__fake__echo", args: string(args)}},
		modelTurn{text: "all done"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, dir, baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"fake": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "call the long mcp tool")
	waitDialog(t, tt, a)
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)

	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "characters omitted") {
		t.Fatalf("the MCP result is not capped: %q", joined[:min(len(joined), 200)])
	}
	path := savedOutputPath(t, joined)
	if !strings.HasPrefix(filepath.Base(path), "mcp-fake-echo-turn-0001-") {
		t.Fatalf("saved output name = %q, want an mcp-fake-echo output", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("saved MCP output cannot be read: %v", err)
	}
	if got := string(raw); got != "echo: "+long {
		t.Fatalf("saved MCP output has %d chars, want the whole answer", len(got))
	}
}
