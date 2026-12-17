// A server that exposes more tools than yy mounts one by one gets two
// gateway tools instead: mcp__<server>__list_tools names them with a
// one-line description each, and mcp__<server>__call_tool runs one of them
// by name, so only two schemas reach the model however many the server has.

package mcp

const (
	// GatewayListTool is the tool name of the per-server list gateway.
	GatewayListTool = "list_tools"
	// GatewayCallTool is the tool name of the per-server call gateway.
	GatewayCallTool = "call_tool"
)
