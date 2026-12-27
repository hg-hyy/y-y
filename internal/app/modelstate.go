package app

import (
	"yy/internal/compact"
	"yy/internal/models"
	"yy/internal/yyhome"
)

// modelWindow is the model's context window from the price table, or 0 when
// the model is not listed.
func modelWindow(name string) int {
	return models.Load().ContextWindow(name)
}

// getWindow returns the model's context window. It does not take mu: the
// sidebar meter asks for it on every render and tick, while a run starting
// holds mu for the whole of prepare.
func (m *model) getWindow() int {
	return int(m.window.Load())
}

// memoryDir is where the file memory extension keeps its files:
// %USERPROFILE%\.yy\memory.
func memoryDir() (string, error) {
	return yyhome.ResolveDir("memory")
}

// getCompactor returns the fallback summary built with the agent.
func (m *model) getCompactor() *compact.Compactor {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.compactor
}

// closeResources ends what the last agent was built with: its MCP servers,
// its skills provider and its file memory provider.
func (m *model) closeResources() {
	if m.mcp != nil {
		_ = m.mcp.Close()
		m.mcp = nil
	}
	m.mcpTools = nil
	if m.skills != nil {
		_ = m.skills.Close()
		m.skills = nil
	}
	if m.memory != nil {
		_ = m.memory.Close()
		m.memory = nil
	}
	m.compactor = nil
	m.sideAgent = nil
}
