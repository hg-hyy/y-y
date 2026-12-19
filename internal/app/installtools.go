package app

import (
	"yy/internal/runtime"
	"yy/internal/tools"
)

// skillInstall is the skill_install tool: it writes a pasted SKILL.md into
// the person's skills folder. The logic lives in the runtime kernel.
func (a *app) skillInstall(in tools.SkillInstallInput) (string, error) {
	return runtime.SkillInstall(in)
}

// mcpAdd is the mcp_add tool: it adds or replaces a server under mcp_servers
// in the person's config.json. The logic lives in the runtime kernel.
func (a *app) mcpAdd(in tools.MCPAddInput) (string, error) {
	return runtime.MCPAdd(in)
}
