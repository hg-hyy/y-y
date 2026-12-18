package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/mcp"
	"yy/internal/tools"
)

// mcpTool is one MCP server's tool mounted as a function tool, named
// mcp__<server>__<tool>. It is wrapped as approval-required, so the approval
// middleware decides from the mode whether it runs on its own or asks.
type mcpTool struct {
	client *mcp.Client
	server string
	tool   mcp.Tool
	// saveOutput keeps an answer longer than the model's cap under the
	// chat's outputs folder; nil in tests that build a tool on its own.
	saveOutput func(ctx context.Context, kind, content string) (string, string)
	// shots holds the pictures the answer carries until the model's next
	// step sees them as images; nil in tests that build a tool on its own.
	shots *shotStore
}

// Name is the function name the model calls.
func (t *mcpTool) Name() string { return mcp.ToolName(t.server, t.tool.Name) }

// Description is what the server said the tool does.
func (t *mcpTool) Description() string {
	if d := strings.TrimSpace(t.tool.Description); d != "" {
		return d
	}
	return "The " + t.tool.Name + " tool on MCP server " + t.server + "."
}

// Schema is the tool's input schema, always an object.
func (t *mcpTool) Schema() any {
	if m, ok := t.tool.InputSchema.(map[string]any); ok && m != nil {
		if _, has := m["type"]; has {
			return m
		}
		// Copy, so the cached schema the server sent is not changed.
		out := make(map[string]any, len(m)+1)
		for k, v := range m {
			out[k] = v
		}
		out["type"] = "object"
		return out
	}
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

// ReturnSchema is unused: an MCP tool answers text.
func (t *mcpTool) ReturnSchema() any { return nil }

// mcpMaxResultChars bounds what an MCP tool's answer can put into the
// context; the middle is cut with a marker when a server returns more.
const mcpMaxResultChars = 20000

// Call runs the tool on its server and returns what it answered as text. A
// failure is text too, so the model sees why the call did not work. An answer
// longer than the model's cap is cut in the middle, and the whole answer is
// saved under the chat's outputs folder with its path in the result.
func (t *mcpTool) Call(ctx context.Context, args string) (any, error) {
	res, err := t.client.Call(ctx, t.server, t.tool.Name, json.RawMessage(args))
	if err != nil {
		return "Error: " + err.Error(), nil
	}
	prefix := ""
	if res.IsError {
		if res.Text == "" {
			return "Error: the MCP tool reported a failure", nil
		}
		prefix = "Error: "
	}
	out := tools.TruncateMiddle(res.Text, mcpMaxResultChars)
	if len([]rune(res.Text)) > mcpMaxResultChars && t.saveOutput != nil {
		kind := "mcp-" + outputKind(t.server+"-"+t.tool.Name)
		if path, note := t.saveOutput(ctx, kind, res.Text); path != "" {
			out += fmt.Sprintf("\n[full output saved to %s]%s", path, note)
		}
	}
	if len(res.Images) > 0 && t.shots != nil {
		if id := shotCallID(ctx); id != "" {
			for i, img := range res.Images {
				w, h := imageSize(img.Data)
				t.shots.put(id, &shot{
					Data:      img.Data,
					MediaType: img.MediaType,
					Name:      fmt.Sprintf("mcp-%s-%s-%d.png", t.server, t.tool.Name, i+1),
					W:         w,
					H:         h,
					Note:      fmt.Sprintf("Image %d returned by the MCP tool %s on server %s.", i+1, t.tool.Name, t.server),
				})
			}
		}
	}
	return prefix + out, nil
}

// mcpGroup is one MCP server's tools as a group: the unit the model requests
// with request_tools. count is how many tools the server really has, which
// differs from len(tools) when the server is behind its list/call gateway.
type mcpGroup struct {
	name    string
	tools   []tool.Tool
	count   int
	gateway bool
}

// mcpGroups lists every configured server's tools as groups. A server with
// more tools than the gateway threshold gets its two gateway tools instead
// of one function tool per schema, so a large server does not crowd the
// request with tool schemas. A server that cannot be listed is skipped: one
// broken server must not keep the others, or yy's own tools, from the model.
func (a *app) mcpGroups(client *mcp.Client) []mcpGroup {
	threshold := a.cfg.MCP.gatewayThreshold()
	var groups []mcpGroup
	for _, name := range client.ServerNames() {
		ts, err := client.ListTools(context.Background(), name)
		if err != nil {
			continue
		}
		g := mcpGroup{name: name, count: len(ts)}
		if threshold > 0 && len(ts) > threshold && !hasGatewayNameClash(ts) {
			g.gateway = true
			for _, call := range []bool{false, true} {
				g.tools = append(g.tools, tool.ApprovalRequiredFunc(&mcpGatewayTool{
					client:     client,
					server:     name,
					tools:      ts,
					call:       call,
					saveOutput: a.saveOutputFile,
					shots:      a.shots,
				}))
			}
		} else {
			for _, t := range ts {
				g.tools = append(g.tools, tool.ApprovalRequiredFunc(&mcpTool{
					client:     client,
					server:     name,
					tool:       t,
					saveOutput: a.saveOutputFile,
					shots:      a.shots,
				}))
			}
		}
		groups = append(groups, g)
	}
	return groups
}

// mcpTools lists every configured server's tools flattened, without the
// request_tools grouping; tests use it to check what a server exposes.
func (a *app) mcpTools(client *mcp.Client) []tool.Tool {
	var list []tool.Tool
	for _, g := range a.mcpGroups(client) {
		list = append(list, g.tools...)
	}
	return list
}

// hasGatewayNameClash reports whether a server already has a tool named like
// one of the gateway tools; such a server keeps its tools mounted one by one,
// so a real tool is never hidden behind a gateway of the same name.
func hasGatewayNameClash(ts []mcp.Tool) bool {
	for _, t := range ts {
		if t.Name == mcp.GatewayListTool || t.Name == mcp.GatewayCallTool {
			return true
		}
	}
	return false
}

// mcpGatewayTool is the per-server stand-in mounted for a server with too
// many tools to mount one by one: mcp__<server>__list_tools names its tools
// with a one-line description each, and mcp__<server>__call_tool runs one of
// them by name with the same result handling as a directly mounted tool.
type mcpGatewayTool struct {
	client *mcp.Client
	server string
	tools  []mcp.Tool
	// call is true for the call gateway and false for the list gateway.
	call       bool
	saveOutput func(ctx context.Context, kind, content string) (string, string)
	shots      *shotStore
}

// Name is the function name the model calls.
func (g *mcpGatewayTool) Name() string {
	if g.call {
		return mcp.ToolName(g.server, mcp.GatewayCallTool)
	}
	return mcp.ToolName(g.server, mcp.GatewayListTool)
}

// Description tells the model what the gateway does and how the two halves
// work together.
func (g *mcpGatewayTool) Description() string {
	if g.call {
		return fmt.Sprintf("Call one tool on MCP server %s: pass tool (its name) and arguments (an object matching that tool's schema). List the tools with %s first.",
			g.server, mcp.ToolName(g.server, mcp.GatewayListTool))
	}
	return fmt.Sprintf("List the tools on MCP server %s, one line each with its name and what it does. Run one with %s.",
		g.server, mcp.ToolName(g.server, mcp.GatewayCallTool))
}

// Schema is the gateway's input schema: an optional filter for the list
// gateway, a tool name and arguments object for the call gateway.
func (g *mcpGatewayTool) Schema() any {
	if g.call {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tool":      map[string]any{"type": "string", "description": "The name of the tool on the server to call."},
				"arguments": map[string]any{"type": "object", "description": "The arguments object the tool takes; omit when it takes none."},
			},
			"required": []string{"tool"},
		}
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{"type": "string", "description": "Only list tools whose name or description contains this text."},
		},
	}
}

// ReturnSchema is unused: the gateway answers text.
func (g *mcpGatewayTool) ReturnSchema() any { return nil }

// Call runs the list or call half of the gateway.
func (g *mcpGatewayTool) Call(ctx context.Context, args string) (any, error) {
	if g.call {
		return g.invoke(ctx, args), nil
	}
	return g.list(args), nil
}

// list names the server's tools with a one-line description each, optionally
// filtered by a query, capped like any other tool answer.
func (g *mcpGatewayTool) list(args string) string {
	var in struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	q := strings.ToLower(strings.TrimSpace(in.Query))
	var sb strings.Builder
	shown := 0
	for _, t := range g.tools {
		desc := brief(t.Description)
		if q != "" && !strings.Contains(strings.ToLower(t.Name+" "+desc), q) {
			continue
		}
		if shown == 0 {
			fmt.Fprintf(&sb, "Tools on MCP server %s (%d):", g.server, len(g.tools))
		}
		sb.WriteString("\n- " + t.Name)
		if desc != "" {
			sb.WriteString(": " + desc)
		}
		shown++
	}
	if shown == 0 {
		if q != "" {
			return fmt.Sprintf("No tool on MCP server %s matches %q; call %s to see all of them.", g.server, in.Query, mcp.ToolName(g.server, mcp.GatewayListTool))
		}
		return fmt.Sprintf("MCP server %s lists no tools.", g.server)
	}
	return tools.TruncateMiddle(sb.String(), mcpMaxResultChars)
}

// invoke calls one of the server's tools by name through the same path a
// directly mounted tool takes, so long output, saved files and images work
// the same way. Unknown names and bad arguments come back as text the model
// can correct.
func (g *mcpGatewayTool) invoke(ctx context.Context, args string) any {
	var in struct {
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal([]byte(args), &in); err != nil {
		return fmt.Sprintf("Error: pass an object like {\"tool\":\"<name>\",\"arguments\":{...}}: %v", err)
	}
	name := strings.TrimSpace(in.Tool)
	if name == "" {
		return fmt.Sprintf("Error: pass the tool to call as {\"tool\":\"<name>\",\"arguments\":{...}}; list the tools with %s.",
			mcp.ToolName(g.server, mcp.GatewayListTool))
	}
	for _, t := range g.tools {
		if t.Name != name {
			continue
		}
		raw := strings.TrimSpace(string(in.Arguments))
		if raw == "" || raw == "null" {
			raw = "{}"
		}
		// The model sometimes passes the arguments as a JSON string; unwrap
		// it so the tool still receives an object.
		var str string
		if json.Unmarshal([]byte(raw), &str) == nil && json.Valid([]byte(str)) {
			raw = strings.TrimSpace(str)
		}
		if !json.Valid([]byte(raw)) {
			return "Error: arguments is not valid JSON; pass it as an object matching the tool's schema."
		}
		if !strings.HasPrefix(raw, "{") {
			return "Error: arguments must be a JSON object matching the tool's schema."
		}
		inner := &mcpTool{client: g.client, server: g.server, tool: t, saveOutput: g.saveOutput, shots: g.shots}
		out, err := inner.Call(ctx, raw)
		if err != nil {
			return "Error: " + err.Error()
		}
		return out
	}
	return fmt.Sprintf("Error: MCP server %s has no tool named %q; call %s to see its tools.",
		g.server, name, mcp.ToolName(g.server, mcp.GatewayListTool))
}
