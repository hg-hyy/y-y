package app

// mcpConfig is how MCP servers are offered to the model: by name in the
// first message only, or also mounted as function tools.
type mcpConfig struct {
	// MountTools mounts every MCP server's tools as function tools named
	// mcp__<server>__<tool>, each marked approval-required. Unset means off.
	MountTools *bool `json:"mount_tools,omitempty"`
	// GatewayThreshold is how many tools one server may expose and still
	// have each one mounted on its own; a server with more tools is mounted
	// as its two gateway tools (mcp__<server>__list_tools and
	// mcp__<server>__call_tool) instead, so its schemas do not crowd the
	// request. Unset means DefaultMCPGatewayThreshold; zero or less mounts
	// every tool individually.
	GatewayThreshold *int `json:"gateway_threshold,omitempty"`
}

// mountTools reports whether MCP tools are mounted as function tools.
func (m mcpConfig) mountTools() bool { return m.MountTools != nil && *m.MountTools }

// gatewayThreshold is how many tools one server may expose and still have
// each one mounted on its own; zero or less means no limit.
func (m mcpConfig) gatewayThreshold() int {
	if m.GatewayThreshold == nil {
		return DefaultMCPGatewayThreshold
	}
	return *m.GatewayThreshold
}
