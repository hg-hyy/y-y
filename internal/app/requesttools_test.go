package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/mcp"
)

// groupTool is a small echo tool for building MCP groups without a server.
func groupTool(name string) tool.FuncTool {
	return functool.MustNew(functool.Config{
		Name:        name,
		Description: "Echo text through " + name + ".",
		ArgName:     "text",
	}, func(_ context.Context, text string) (string, error) {
		return name + ": " + text, nil
	})
}

// runCtxFor returns a context carrying the run of chat conv.
func runCtxFor(conv int) context.Context {
	return context.WithValue(context.Background(), runKey{}, &runContext{conv: conv})
}

// TestRequestToolsListsAndUnlocks checks request_tools lists the groups with
// their counts, unlocks one for the chat, describes its tools with schemas,
// and rejects a group name it does not know.
func TestRequestToolsListsAndUnlocks(t *testing.T) {
	a := &app{}
	groups := []mcpGroup{
		{Name: "alpha", Tools: []tool.Tool{groupTool("mcp__alpha__echo")}, Count: 1},
		{Name: "beta", Tools: []tool.Tool{groupTool("mcp__beta__ping")}, Count: 3, Gateway: true},
	}
	list := a.requestToolGroup(7, groups, "")
	for _, want := range []string{"MCP tool groups", "- alpha: 1 tools", "- beta: 3 tools (behind a list/call gateway)"} {
		if !strings.Contains(list, want) {
			t.Fatalf("listing lacks %q: %q", want, list)
		}
	}
	if got := a.toolGroups.get(7); got != "" {
		t.Fatalf("listing unlocked group %q", got)
	}

	// A group name is matched without regard to case and unlocks that group.
	desc := a.requestToolGroup(7, groups, "ALPHA")
	for _, want := range []string{`Group "alpha" is now active (1 tools)`, "mcp__alpha__echo", "schema:", `"text"`} {
		if !strings.Contains(desc, want) {
			t.Fatalf("unlock description lacks %q: %q", want, desc)
		}
	}
	if got := a.toolGroups.get(7); got != "alpha" {
		t.Fatalf("unlocked group = %q, want alpha", got)
	}
	// Requesting another group replaces the first one.
	desc = a.requestToolGroup(7, groups, "beta")
	if !strings.Contains(desc, `Group "beta" is now active (3 tools)`) || !strings.Contains(desc, "mcp__beta__list_tools") {
		t.Fatalf("gateway unlock description = %q", desc)
	}
	if got := a.toolGroups.get(7); got != "beta" {
		t.Fatalf("unlocked group = %q, want beta", got)
	}

	bad := a.requestToolGroup(7, groups, "gamma")
	if !strings.HasPrefix(bad, `Error: there is no MCP tool group named "gamma".`) || !strings.Contains(bad, "- alpha: 1 tools") {
		t.Fatalf("unknown group answer = %q", bad)
	}
	if got := a.toolGroups.get(7); got != "beta" {
		t.Fatalf("unknown group changed the active group to %q", got)
	}
}

// TestRequestToolsOneGroupAtATime checks the deferred tools are callable only
// while their own group is unlocked, the error says how to unlock it, and the
// unlocked group is per chat and cleared by resetToolGroup.
func TestRequestToolsOneGroupAtATime(t *testing.T) {
	a := &app{}
	groups := []mcpGroup{
		{Name: "alpha", Tools: []tool.Tool{groupTool("mcp__alpha__echo")}, Count: 1},
		{Name: "beta", Tools: []tool.Tool{groupTool("mcp__beta__ping")}, Count: 1},
	}
	deferred := a.deferredMCPTools(groups)
	if len(deferred) != 2 {
		t.Fatalf("deferred tools = %d, want 2", len(deferred))
	}
	byName := map[string]tool.FuncTool{}
	for _, d := range deferred {
		ft, ok := d.(tool.FuncTool)
		if !ok {
			t.Fatalf("%s is not callable", d.Name())
		}
		if ar, ok := d.(tool.ApprovalRequiredTool); !ok || !ar.ApprovalRequired() {
			t.Fatalf("%s does not ask for approval", d.Name())
		}
		byName[d.Name()] = ft
	}

	ctxA, ctxB := runCtxFor(7), runCtxFor(8)
	// Nothing is unlocked yet: every group's tools answer locked.
	out, err := byName["mcp__alpha__echo"].Call(ctxA, `{"text":"hi"}`)
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := out.(string); !strings.Contains(s, `Error: the tools of group "alpha" are locked; call request_tools with group "alpha" first`) {
		t.Fatalf("locked answer = %q", out)
	}

	// Unlocking alpha in chat 7 opens alpha's tools there and nowhere else.
	a.requestToolGroup(7, groups, "alpha")
	if out, _ := byName["mcp__alpha__echo"].Call(ctxA, `{"text":"hi"}`); out != "mcp__alpha__echo: hi" {
		t.Fatalf("unlocked alpha call = %q", out)
	}
	if out, _ := byName["mcp__beta__ping"].Call(ctxA, `{"text":"hi"}`); !strings.Contains(out.(string), `locked because group "alpha" is active`) {
		t.Fatalf("other group while alpha is active = %q", out)
	}
	if out, _ := byName["mcp__alpha__echo"].Call(ctxB, `{"text":"hi"}`); !strings.Contains(out.(string), `group "alpha" are locked`) {
		t.Fatalf("another chat saw chat 7's unlock: %q", out)
	}

	// Resetting a chat locks its group again.
	a.resetToolGroup(7)
	if out, _ := byName["mcp__alpha__echo"].Call(ctxA, `{"text":"hi"}`); !strings.Contains(out.(string), `locked`) {
		t.Fatalf("reset did not lock the group: %q", out)
	}
}

// TestRequestToolsToolSchema checks the request_tools schema: group is
// optional, the description says how to list and unlock, and it asks for
// approval.
func TestRequestToolsToolSchema(t *testing.T) {
	a := &app{}
	tl := a.requestToolsTool([]mcpGroup{{Name: "alpha", Tools: []tool.Tool{groupTool("mcp__alpha__echo")}, Count: 1}})
	if ar, ok := tl.(tool.ApprovalRequiredTool); !ok || !ar.ApprovalRequired() {
		t.Fatal("request_tools does not ask for approval")
	}
	if !strings.Contains(tl.Description(), "One group is available at a time") {
		t.Fatalf("description = %q", tl.Description())
	}
	st, ok := tl.(tool.SchemaTool)
	if !ok {
		t.Fatal("request_tools has no schema")
	}
	raw, err := json.Marshal(st.Schema())
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if _, ok := schema.Properties["group"]; !ok {
		t.Fatalf("schema has no group property: %s", raw)
	}
	if len(schema.Required) != 0 {
		t.Fatalf("schema marks %v required, want group optional", schema.Required)
	}
}

// TestRequestToolsLockedWithoutRequest drives a small server through the real
// agent: request_tools unlocks the group and a deferred tool runs; on the
// next turn the group is locked again until request_tools is called, and the
// model gets an error it can correct.
func TestRequestToolsLockedWithoutRequest(t *testing.T) {
	_, _ = isolateHome(t)
	url := fakeMCPManyHTTP(t, "echo", "ping")
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-req", name: "request_tools", args: `{"group":"small"}`}},
		modelTurn{call: &modelCall{id: "call-echo1", name: "mcp__small__echo", args: `{"text":"one"}`}},
		modelTurn{text: "first done"},
		modelTurn{call: &modelCall{id: "call-echo2", name: "mcp__small__echo", args: `{"text":"two"}`}},
		modelTurn{text: "second done"},
	)
	trusted := true
	on := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"small": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "use small")
	waitDialog(t, tt, a)
	if !tt.HasText("request_tools") || !tt.HasText("Unlocks the MCP server group small for this turn") {
		t.Fatalf("unlock dialog = %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitDialog(t, tt, a)
	if !tt.HasText("Calls the MCP tool echo on server small.") {
		t.Fatalf("echo dialog = %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	first := fm.lastToolResults()
	if len(first) != 2 || first[1] != "echo echo: one" {
		t.Fatalf("first turn tool results = %q, want unlock and echo", first)
	}

	// The next turn starts locked: calling the tool directly asks first (it
	// is an MCP tool), then answers with the locked error.
	sendPrompt(t, tt, "again")
	waitDialog(t, tt, a)
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 4)
	second := fm.lastToolResults()
	if len(second) != 3 {
		t.Fatalf("second turn tool results = %d (%q), want 3", len(second), second)
	}
	if !strings.Contains(second[2], `Error: the tools of group "small" are locked; call request_tools with group "small" first`) {
		t.Fatalf("second turn echo result = %q, want the locked error", second[2])
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "second done") {
		t.Fatalf("reply = %q", reply)
	}
}
