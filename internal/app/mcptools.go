package app

import (
	"context"
	"encoding/json"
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
// failure is text too, so the model sees why the call did not work.
func (t *mcpTool) Call(ctx context.Context, args string) (any, error) {
	res, err := t.client.Call(ctx, t.server, t.tool.Name, json.RawMessage(args))
	if err != nil {
		return "Error: " + err.Error(), nil
	}
	if res.IsError {
		if res.Text == "" {
			return "Error: the MCP tool reported a failure", nil
		}
		return "Error: " + tools.TruncateMiddle(res.Text, mcpMaxResultChars), nil
	}
	return tools.TruncateMiddle(res.Text, mcpMaxResultChars), nil
}

// mcpTools lists every configured server's tools and mounts them as function
// tools. A server that cannot be listed is skipped: one broken server must
// not keep the others, or yy's own tools, from the model.
func (a *app) mcpTools(client *mcp.Client) []tool.Tool {
	var list []tool.Tool
	for _, name := range client.ServerNames() {
		tools, err := client.ListTools(context.Background(), name)
		if err != nil {
			continue
		}
		for _, t := range tools {
			list = append(list, tool.ApprovalRequiredFunc(&mcpTool{
				client: client,
				server: name,
				tool:   t,
			}))
		}
	}
	return list
}
