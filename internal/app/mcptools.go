package app

import (
	"context"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/mcp"
	"yy/internal/runtime"
)

// mcpGroup is one MCP server's tools as a group: the unit the model requests
// with request_tools.
type mcpGroup = runtime.MCPGroup

// mcpMaxResultChars bounds what an MCP tool's answer can put into the
// context; the middle is cut with a marker when a server returns more.
const mcpMaxResultChars = runtime.MCPMaxResultChars

// shotSink hands the pictures an MCP tool's answer carries to the shot store,
// with their pixel size read from the image header.
type shotSink struct{ s *shotStore }

// PutImage keeps one picture under the call that took it.
func (k shotSink) PutImage(_ context.Context, callID string, data []byte, mediaType, name, note string) {
	if k.s == nil {
		return
	}
	w, h := imageSize(data)
	k.s.put(callID, &shot{Data: data, MediaType: mediaType, Name: name, W: w, H: h, Note: note})
}

// mcpGroups lists every configured server's tools as groups. The tools
// themselves live in the runtime kernel; the app supplies the gateway
// threshold, the chat's outputs folder and the shot store.
func (a *app) mcpGroups(client *mcp.Client) []mcpGroup {
	return runtime.MCPGroups(client, a.cfgCopy().MCP.gatewayThreshold(), a.saveOutputFile, shotSink{a.shots})
}

// mcpTools lists every configured server's tools flattened, without the
// request_tools grouping; tests use it to check what a server exposes.
func (a *app) mcpTools(client *mcp.Client) []tool.Tool {
	var list []tool.Tool
	for _, g := range a.mcpGroups(client) {
		list = append(list, g.Tools...)
	}
	return list
}

// hasGatewayNameClash reports whether a server already has a tool named like
// one of the gateway tools.
func hasGatewayNameClash(ts []mcp.Tool) bool {
	return runtime.HasGatewayNameClash(ts)
}

// enabledMCPServers returns the configured servers that are switched on: a
// server without an enabled field counts as on. Only these are mounted.
func enabledMCPServers(servers map[string]mcp.Server) map[string]mcp.Server {
	if len(servers) == 0 {
		return nil
	}
	on := make(map[string]mcp.Server, len(servers))
	for name, srv := range servers {
		if srv.EnabledOn() {
			on[name] = srv
		}
	}
	return on
}
