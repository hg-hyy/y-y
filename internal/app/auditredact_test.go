package app

import (
	"strings"
	"testing"

	"yy/internal/audit"
	"yy/internal/mcp"
)

// TestAuditRedactsExternalToolInput plays an MCP call with a password-like
// argument and a dbx CLI command with a secret flag through the real agent:
// the dialog still names what happens, while the audit trail keeps the tool
// or command without the raw input text or secret.
func TestAuditRedactsExternalToolInput(t *testing.T) {
	_, _ = isolateHome(t)
	url := fakeMCPManyHTTP(t, "echo")
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-group", name: "request_tools", args: `{"group":"s"}`}},
		modelTurn{call: &modelCall{id: "call-mcp", name: "mcp__s__echo", args: `{"text":"hunter2-mcp-secret"}`}},
		modelTurn{call: &modelCall{id: "call-cli", name: "bash", args: `{"command":"dbx query local \"select 1\" --password hunter2-cli-secret --allow-writes"}`}},
		modelTurn{text: "done"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &trusted, func(c *config) {
		c.Approval = "ask"
		c.MCPServers = map[string]mcp.Server{"s": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "run both")

	waitDialog(t, tt, a)
	if !tt.HasText("request_tools") || !tt.HasText("Unlocks the MCP server group s for this turn") {
		t.Fatalf("the dialog does not name the requested group: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}

	waitDialog(t, tt, a)
	if !tt.HasText("Calls the MCP tool echo on server s.") || !tt.HasText("mcp__s__echo") {
		t.Fatalf("the dialog does not name the MCP call: %q", tt.Texts())
	}
	if tt.HasText("hunter2-mcp-secret") {
		t.Fatalf("the dialog leaks the MCP arguments: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}

	// The CLI command still asks because dbx --allow-writes is sensitive.
	waitDialog(t, tt, a)
	if !tt.HasText("dbx query local") || !tt.HasText("Run command") {
		t.Fatalf("the dialog does not name the CLI command: %q", tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)

	entries := audit.Recent(200)
	for _, e := range entries {
		if strings.Contains(e.Detail, "hunter2") {
			t.Errorf("audit detail leaks a secret: %+v", e)
		}
	}
	maskedCLI := false
	mcpInvoked := false
	for _, e := range entries {
		if e.Type == audit.TypeApproval && e.Tool == "bash" && strings.Contains(e.Detail, "[redacted]") {
			maskedCLI = true
		}
		if e.Type == audit.TypeTool && e.Tool == "mcp__s__echo" && e.Action == "invoked" && e.Detail == "mcp s echo" {
			mcpInvoked = true
		}
	}
	if !maskedCLI {
		t.Errorf("no masked CLI approval record in audit: %+v", entries)
	}
	if !mcpInvoked {
		t.Errorf("no MCP invoke record in audit: %+v", entries)
	}
	// The MCP result itself reached the model, so the tool really ran.
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "echo echo: hunter2-mcp-secret") {
		t.Fatalf("the MCP call did not run: %q", joined)
	}
}
