package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/mcp"
	"yy/internal/runtime"
)

// fakeMCPManyHTTP starts a streamable HTTP MCP server with one echo tool per
// name; each tool answers "echo <name>: <text>" and has a two-line
// description, so a listing shows only the first line.
func fakeMCPManyHTTP(t *testing.T, names ...string) string {
	t.Helper()
	srv := sdk.NewServer(&sdk.Implementation{Name: "fake", Version: "1"}, nil)
	for _, name := range names {
		name := name
		srv.AddTool(&sdk.Tool{
			Name:        name,
			Description: "Echo text back through " + name + ".\nA second line the list does not show.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"text": map[string]any{"type": "string"}},
				"required":   []any{"text"},
			},
		}, func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			var in map[string]any
			_ = json.Unmarshal(req.Params.Arguments, &in)
			text, _ := in["text"].(string)
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "echo " + name + ": " + text}}}, nil
		})
	}
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts.URL
}

// manyToolNames returns n tool names: tool01, tool02, ...
func manyToolNames(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("tool%02d", i+1)
	}
	return names
}

// mountedNames lists the names of the tools a.mcpTools returns, sorted.
func mountedNames(a *app, url string) []string {
	client := mcp.NewClient(map[string]mcp.Server{"s": {URL: url}})
	var names []string
	for _, t := range a.mcpTools(client) {
		names = append(names, t.Name())
	}
	sort.Strings(names)
	return names
}

// TestMCPGatewayThreshold checks a server with up to 15 tools is mounted one
// tool per schema, a larger one gets its two gateway tools instead, and a
// server that already has a tool named like a gateway keeps every tool.
func TestMCPGatewayThreshold(t *testing.T) {
	a := &app{}
	exact := mountedNames(a, fakeMCPManyHTTP(t, manyToolNames(15)...))
	if len(exact) != 15 {
		t.Fatalf("15-tool server mounted %d tools, want 15: %v", len(exact), exact)
	}
	if !hasString(exact, "mcp__s__tool01") || !hasString(exact, "mcp__s__tool15") {
		t.Fatalf("15-tool server tools = %v, want each tool mounted", exact)
	}
	if hasString(exact, "mcp__s__list_tools") || hasString(exact, "mcp__s__call_tool") {
		t.Fatalf("15-tool server got a gateway: %v", exact)
	}

	over := mountedNames(a, fakeMCPManyHTTP(t, manyToolNames(16)...))
	if len(over) != 2 || over[0] != "mcp__s__call_tool" || over[1] != "mcp__s__list_tools" {
		t.Fatalf("16-tool server mounted %v, want the two gateway tools", over)
	}

	// gateway_threshold 0 turns grouping off: every tool is mounted on its own.
	zero := 0
	off := &app{}
	off.cfg.MCP = mcpConfig{GatewayThreshold: &zero}
	all := mountedNames(off, fakeMCPManyHTTP(t, manyToolNames(20)...))
	if len(all) != 20 {
		t.Fatalf("threshold 0 mounted %d tools, want 20: %v", len(all), all)
	}

	// A server with a real tool named list_tools or call_tool is mounted one
	// by one, so the gateway never hides a real tool.
	names := append(manyToolNames(20), mcp.GatewayCallTool)
	clash := mountedNames(a, fakeMCPManyHTTP(t, names...))
	if len(clash) != 21 || !hasString(clash, "mcp__s__call_tool") || !hasString(clash, "mcp__s__tool01") {
		t.Fatalf("clashing server mounted %d tools (%v), want all 21", len(clash), clash)
	}
}

// TestMCPGatewayListsAndCalls plays a large server through the real agent:
// the model sees only request_tools, unlocks the server's group with it,
// then lists the server's tools with the gateway and calls one by name. The
// request's tool schemas grow by under 20% compared with the same app with
// no MCP server.
func TestMCPGatewayListsAndCalls(t *testing.T) {
	_, _ = isolateHome(t)
	url := fakeMCPManyHTTP(t, manyToolNames(20)...)

	// Baseline: the same app with no MCP server, to measure the schema growth.
	fmBase, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	trusted := true
	baseApp, baseTT := appInProject(t, t.TempDir(), baseURL, &trusted, nil)
	sendPrompt(t, baseTT, "hello")
	waitTurnDone(t, baseTT, baseApp, 2)
	baseRaw, _ := json.Marshal(fmBase.bodyAt(0)["tools"])
	baseTokens := textTokens(string(baseRaw))
	baseTT.Close()

	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-request", name: "request_tools", args: `{"group":"big"}`}},
		modelTurn{call: &modelCall{id: "call-list", name: "mcp__big__list_tools", args: `{"query":"tool0"}`}},
		modelTurn{call: &modelCall{id: "call-run", name: "mcp__big__call_tool", args: `{"tool":"tool07","arguments":{"text":"hi"}}`}},
		modelTurn{text: "all done"},
	)
	on := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"big": {URL: url}}
		c.MCP = mcpConfig{MountTools: &on}
	})
	sendPrompt(t, tt, "use the big server")
	// The turn is started on its own goroutine, so wait for its first model
	// request instead of reading the body right after the click.
	waitModelRequests(t, tt, fm, 1)

	names := toolNamesOf(fm.bodyAt(0))
	if !hasString(names, "request_tools") {
		t.Fatalf("request tools = %v, want request_tools", names)
	}
	for _, banned := range []string{"mcp__big__list_tools", "mcp__big__call_tool", "mcp__big__tool01", "mcp__big__tool07", "mcp__big__tool20"} {
		if hasString(names, banned) {
			t.Fatalf("request tools = %v, must not mount %s", names, banned)
		}
	}
	raw, _ := json.Marshal(fm.bodyAt(0)["tools"])
	withTokens := textTokens(string(raw))
	growth := float64(withTokens-baseTokens) / float64(baseTokens)
	if growth >= 0.20 {
		t.Fatalf("a 20-tool MCP server grew the tool schemas from %d to %d tokens (+%.1f%%), want under 20%%",
			baseTokens, withTokens, growth*100)
	}

	// First call: request_tools unlocks the group, asking like any external tool.
	waitDialog(t, tt, a)
	if !tt.HasText("request_tools") {
		t.Fatalf("the dialog does not name the requested group: %q", tt.Texts())
	}
	if !tt.HasText("Unlocks the MCP server group big for this turn") {
		t.Fatalf("the dialog does not explain the unlock: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}

	// Second call: list_tools, which still asks for approval like any MCP tool.
	waitDialog(t, tt, a)
	if !tt.HasText("Calls the MCP tool list_tools on server big.") {
		t.Fatalf("the dialog does not describe the list gateway: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}

	// Third call: call_tool names the real tool in its label and detail.
	waitDialog(t, tt, a)
	if !tt.HasText("mcp__big__call_tool") {
		t.Fatalf("the dialog does not name the gateway call: %q", tt.Texts())
	}
	if tt.HasText(`{"tool":"tool07"`) {
		t.Fatalf("the dialog leaks the MCP arguments: %q", tt.Texts())
	}
	if !tt.HasText("Calls the MCP tool tool07 on server big.") {
		t.Fatalf("the dialog does not name the real tool: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)

	results := fm.lastToolResults()
	if len(results) != 3 {
		t.Fatalf("tool results = %d (%q), want 3", len(results), results)
	}
	unlocked := results[0]
	for _, want := range []string{`Group "big" is now active (20 tools)`, "mcp__big__list_tools", "mcp__big__call_tool"} {
		if !strings.Contains(unlocked, want) {
			t.Fatalf("unlock result lacks %q: %q", want, unlocked)
		}
	}
	listing := results[1]
	if !strings.HasPrefix(listing, "Tools on MCP server big (20):") {
		t.Fatalf("listing = %q, want the server's tool count", listing)
	}
	for _, want := range []string{"- tool01: Echo text back through tool01.", "- tool07: Echo text back through tool07.", "- tool09: Echo text back through tool09."} {
		if !strings.Contains(listing, want) {
			t.Fatalf("listing lacks %q: %q", want, listing)
		}
	}
	if strings.Contains(listing, "- tool10:") || strings.Contains(listing, "second line") {
		t.Fatalf("listing did not apply the query or showed a second description line: %q", listing)
	}
	if results[2] != "echo tool07: hi" {
		t.Fatalf("call result = %q, want the server's answer", results[2])
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "all done") {
		t.Fatalf("reply = %q", reply)
	}
}

// TestMCPGatewayErrors checks the gateway answers a missing tool, a bad
// arguments object and an empty list with text the model can correct.
func TestMCPGatewayErrors(t *testing.T) {
	client := mcp.NewClient(nil)
	gateway := &runtime.GatewayTool{
		Client:      client,
		Server:      "big",
		Tools:       []mcp.Tool{{Name: "echo", Description: "Echo text back.\nMore detail."}},
		CallGateway: true,
	}
	rows := []struct {
		name string
		args string
		want string
	}{
		{"not an object", `not json`, "pass an object like"},
		{"missing tool", `{}`, "pass the tool to call"},
		{"blank tool", `{"tool":"  "}`, "pass the tool to call"},
		{"unknown tool", `{"tool":"nope"}`, `MCP server big has no tool named "nope"`},
		{"bad arguments", `{"tool":"echo","arguments":"not json"}`, "arguments must be a JSON object"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			out, err := gateway.Call(context.Background(), row.args)
			if err != nil {
				t.Fatalf("Call error: %v", err)
			}
			text, _ := out.(string)
			if !strings.HasPrefix(text, "Error: ") || !strings.Contains(text, row.want) {
				t.Fatalf("Call(%s) = %q, want an Error mentioning %q", row.args, text, row.want)
			}
			if row.name == "unknown tool" && !strings.Contains(text, "mcp__big__list_tools") {
				t.Fatalf("unknown tool error does not point at the list gateway: %q", text)
			}
		})
	}

	list := &runtime.GatewayTool{Client: client, Server: "big"}
	if out, _ := list.Call(context.Background(), `{}`); out != "MCP server big lists no tools." {
		t.Fatalf("empty list = %q", out)
	}
	list.Tools = []mcp.Tool{{Name: "echo", Description: "Echo text back.\nMore detail."}}
	text, _ := list.Call(context.Background(), `{"query":"zzz"}`)
	if s, _ := text.(string); !strings.Contains(s, `No tool on MCP server big matches "zzz"`) {
		t.Fatalf("filtered empty list = %q", text)
	}
	text, _ = list.Call(context.Background(), `{}`)
	s, _ := text.(string)
	if s != "Tools on MCP server big (1):\n- echo: Echo text back." {
		t.Fatalf("listing = %q, want one line per tool with the first description line only", s)
	}
}

// TestDescribeCallGateway checks a gateway call reads as the real tool, not
// as call_tool.
func TestDescribeCallGateway(t *testing.T) {
	lead, strong, tail := describeCall("mcp__big__call_tool", `{"tool":"tool07","arguments":{"text":"hi"}}`)
	if lead != "Called " || strong != "big tool07" || tail != "" {
		t.Fatalf("describeCall gateway = %q / %q / %q, want Called / big tool07", lead, strong, tail)
	}
	lead, strong, _ = describeCall("mcp__big__call_tool", `{}`)
	if lead != "Called " || strong != "big call_tool" {
		t.Fatalf("describeCall empty gateway = %q / %q, want the gateway name", lead, strong)
	}
}
