// MCP tools mounted as function tools: one per server tool, named
// mcp__<server>__<tool>, or two gateway tools for a server with more tools
// than the threshold. They are wrapped as approval-required, so the approval
// middleware decides from the mode whether a tool runs on its own or asks.

package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/mcp"
	"yy/internal/tools"
)

// OutputSaver keeps a tool answer longer than the model's cap under the
// chat's outputs folder and returns its path and a note; nil in tests that
// build a tool on its own.
type OutputSaver func(ctx context.Context, kind, content string) (path, note string)

// ShotSink holds the pictures a tool's answer carries until the model's next
// step sees them as images; nil in tests that build a tool on its own.
type ShotSink interface {
	PutImage(ctx context.Context, callID string, data []byte, mediaType, name, note string)
}

// shotCallKey is the context key under which the function hook passes a tool
// call's ID to the tool, so the tool can leave its picture for the provider
// middleware.
type shotCallKey struct{}

// WithShotCallID carries a tool call's ID through the context to the tool.
func WithShotCallID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, shotCallKey{}, id)
}

// ShotCallID returns the ID of the function call the context runs for, or ""
// outside a tool call.
func ShotCallID(ctx context.Context) string {
	id, _ := ctx.Value(shotCallKey{}).(string)
	return id
}

// MCPTool is one MCP server's tool mounted as a function tool, named
// mcp__<server>__<tool>.
type MCPTool struct {
	Client     *mcp.Client
	Server     string
	Tool       mcp.Tool
	SaveOutput OutputSaver
	Shots      ShotSink
}

// Name is the function name the model calls.
func (t *MCPTool) Name() string { return mcp.ToolName(t.Server, t.Tool.Name) }

// Description is what the server said the tool does.
func (t *MCPTool) Description() string {
	if d := strings.TrimSpace(t.Tool.Description); d != "" {
		return d
	}
	return "The " + t.Tool.Name + " tool on MCP server " + t.Server + "."
}

// Schema is the tool's input schema, always an object.
func (t *MCPTool) Schema() any {
	if m, ok := t.Tool.InputSchema.(map[string]any); ok && m != nil {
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
func (t *MCPTool) ReturnSchema() any { return nil }

// MCPMaxResultChars bounds what an MCP tool's answer can put into the
// context; the middle is cut with a marker when a server returns more.
const MCPMaxResultChars = 20000

// Call runs the tool on its server and returns what it answered as text. A
// failure is text too, so the model sees why the call did not work. An answer
// longer than the model's cap is cut in the middle, and the whole answer is
// saved under the chat's outputs folder with its path in the result.
func (t *MCPTool) Call(ctx context.Context, args string) (any, error) {
	res, err := t.Client.Call(ctx, t.Server, t.Tool.Name, json.RawMessage(args))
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
	out := tools.TruncateMiddle(res.Text, MCPMaxResultChars)
	if len([]rune(res.Text)) > MCPMaxResultChars && t.SaveOutput != nil {
		kind := "mcp-" + outputKind(t.Server+"-"+t.Tool.Name)
		if path, note := t.SaveOutput(ctx, kind, res.Text); path != "" {
			out += fmt.Sprintf("\n[full output saved to %s]%s", path, note)
		}
	}
	if len(res.Images) > 0 && t.Shots != nil {
		if id := ShotCallID(ctx); id != "" {
			for i, img := range res.Images {
				t.Shots.PutImage(ctx, id, img.Data, img.MediaType,
					fmt.Sprintf("mcp-%s-%s-%d.png", t.Server, t.Tool.Name, i+1),
					fmt.Sprintf("Image %d returned by the MCP tool %s on server %s.", i+1, t.Tool.Name, t.Server))
			}
		}
	}
	return prefix + out, nil
}

// MCPGroup is one MCP server's tools as a group: the unit the model requests
// with request_tools. Count is how many tools the server really has, which
// differs from len(Tools) when the server is behind its list/call gateway.
type MCPGroup struct {
	Name    string
	Tools   []tool.Tool
	Count   int
	Gateway bool
}

// MCPGroups lists every configured server's tools as groups. A server with
// more tools than the gateway threshold gets its two gateway tools instead
// of one function tool per schema, so a large server does not crowd the
// request with tool schemas. A server that cannot be listed is skipped: one
// broken server must not keep the others, or yy's own tools, from the model.
func MCPGroups(client *mcp.Client, threshold int, save OutputSaver, shots ShotSink) []MCPGroup {
	var groups []MCPGroup
	for _, name := range client.ServerNames() {
		ts, err := client.ListTools(context.Background(), name)
		if err != nil {
			continue
		}
		g := MCPGroup{Name: name, Count: len(ts)}
		if threshold > 0 && len(ts) > threshold && !HasGatewayNameClash(ts) {
			g.Gateway = true
			for _, call := range []bool{false, true} {
				g.Tools = append(g.Tools, tool.ApprovalRequiredFunc(&GatewayTool{
					Client:      client,
					Server:      name,
					Tools:       ts,
					CallGateway: call,
					SaveOutput:  save,
					Shots:       shots,
				}))
			}
		} else {
			for _, t := range ts {
				g.Tools = append(g.Tools, tool.ApprovalRequiredFunc(&MCPTool{
					Client:     client,
					Server:     name,
					Tool:       t,
					SaveOutput: save,
					Shots:      shots,
				}))
			}
		}
		groups = append(groups, g)
	}
	return groups
}

// HasGatewayNameClash reports whether a server already has a tool named like
// one of the gateway tools; such a server keeps its tools mounted one by one,
// so a real tool is never hidden behind a gateway of the same name.
func HasGatewayNameClash(ts []mcp.Tool) bool {
	for _, t := range ts {
		if t.Name == mcp.GatewayListTool || t.Name == mcp.GatewayCallTool {
			return true
		}
	}
	return false
}

// GatewayTool is the per-server stand-in mounted for a server with too many
// tools to mount one by one: mcp__<server>__list_tools names its tools with a
// one-line description each, and mcp__<server>__call_tool runs one of them by
// name with the same result handling as a directly mounted tool.
type GatewayTool struct {
	Client *mcp.Client
	Server string
	Tools  []mcp.Tool
	// CallGateway is true for the call gateway and false for the list gateway.
	CallGateway bool
	SaveOutput  OutputSaver
	Shots       ShotSink
}

// Name is the function name the model calls.
func (g *GatewayTool) Name() string {
	if g.CallGateway {
		return mcp.ToolName(g.Server, mcp.GatewayCallTool)
	}
	return mcp.ToolName(g.Server, mcp.GatewayListTool)
}

// Description tells the model what the gateway does and how the two halves
// work together.
func (g *GatewayTool) Description() string {
	if g.CallGateway {
		return fmt.Sprintf("Call one tool on MCP server %s: pass tool (its name) and arguments (an object matching that tool's schema). List the tools with %s first.",
			g.Server, mcp.ToolName(g.Server, mcp.GatewayListTool))
	}
	return fmt.Sprintf("List the tools on MCP server %s, one line each with its name and what it does. Run one with %s.",
		g.Server, mcp.ToolName(g.Server, mcp.GatewayCallTool))
}

// Schema is the gateway's input schema: an optional filter for the list
// gateway, a tool name and arguments object for the call gateway.
func (g *GatewayTool) Schema() any {
	if g.CallGateway {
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
func (g *GatewayTool) ReturnSchema() any { return nil }

// Call runs the list or call half of the gateway.
func (g *GatewayTool) Call(ctx context.Context, args string) (any, error) {
	if g.CallGateway {
		return g.invoke(ctx, args), nil
	}
	return g.list(args), nil
}

// list names the server's tools with a one-line description each, optionally
// filtered by a query, capped like any other tool answer.
func (g *GatewayTool) list(args string) string {
	var in struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	q := strings.ToLower(strings.TrimSpace(in.Query))
	var sb strings.Builder
	shown := 0
	for _, t := range g.Tools {
		desc := brief(t.Description)
		if q != "" && !strings.Contains(strings.ToLower(t.Name+" "+desc), q) {
			continue
		}
		if shown == 0 {
			fmt.Fprintf(&sb, "Tools on MCP server %s (%d):", g.Server, len(g.Tools))
		}
		sb.WriteString("\n- " + t.Name)
		if desc != "" {
			sb.WriteString(": " + desc)
		}
		shown++
	}
	if shown == 0 {
		if q != "" {
			return fmt.Sprintf("No tool on MCP server %s matches %q; call %s to see all of them.", g.Server, in.Query, mcp.ToolName(g.Server, mcp.GatewayListTool))
		}
		return fmt.Sprintf("MCP server %s lists no tools.", g.Server)
	}
	return tools.TruncateMiddle(sb.String(), MCPMaxResultChars)
}

// invoke calls one of the server's tools by name through the same path a
// directly mounted tool takes, so long output, saved files and images work
// the same way. Unknown names and bad arguments come back as text the model
// can correct.
func (g *GatewayTool) invoke(ctx context.Context, args string) any {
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
			mcp.ToolName(g.Server, mcp.GatewayListTool))
	}
	for _, t := range g.Tools {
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
		inner := &MCPTool{Client: g.Client, Server: g.Server, Tool: t, SaveOutput: g.SaveOutput, Shots: g.Shots}
		out, err := inner.Call(ctx, raw)
		if err != nil {
			return "Error: " + err.Error()
		}
		return out
	}
	return fmt.Sprintf("Error: MCP server %s has no tool named %q; call %s to see its tools.",
		g.Server, name, mcp.ToolName(g.Server, mcp.GatewayListTool))
}

// brief is the first line of a description, cut to 160 characters.
func brief(text string) string {
	line := strings.TrimSpace(text)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if r := []rune(line); len(r) > 160 {
		line = string(r[:160]) + "…"
	}
	return line
}

// outputKind makes a tool or server name safe for an output file name.
func outputKind(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "mcp"
	}
	return out
}
