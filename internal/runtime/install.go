// The install tools: skill_install and mcp_add write into the person's own
// folders and config. Both calls are approval-required, so the person sees
// what is written before it is.

package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"yy/internal/mcp"
	"yy/internal/policy"
	yyskills "yy/internal/skills"
	"yy/internal/tools"
)

// SkillInstall is the skill_install tool: it writes a pasted SKILL.md into
// the person's skills folder, which the file sandbox would otherwise keep the
// model out of. The call is approval-required (see approval.externalTool), so
// the person sees the skill name before it is written.
func SkillInstall(in tools.SkillInstallInput) (string, error) {
	name, path, replaced, err := yyskills.InstallText(in.Name, in.Content, in.Force)
	if err != nil {
		return "Error: " + err.Error(), nil
	}
	verb := "Installed"
	if replaced {
		verb = "Replaced"
	}
	return fmt.Sprintf("%s skill %q at %s.\nIt is listed in the next chat's skills index; /skills and /%s work now.",
		verb, name, path, name), nil
}

// MCPAdd is the mcp_add tool: it adds or replaces a server under mcp_servers
// in the person's config.json. The call is approval-required; a stdio server's
// command is also checked against the red lines so a prohibited command cannot
// be stored to run later.
func MCPAdd(in tools.MCPAddInput) (string, error) {
	srv := mcp.Server{
		Command: in.Command,
		Args:    in.Args,
		Env:     in.Env,
		URL:     in.URL,
		Headers: in.Headers,
	}
	if strings.TrimSpace(srv.Command) != "" {
		line := strings.Join(append([]string{srv.Command}, srv.Args...), " ")
		raw, _ := json.Marshal(map[string]string{"command": line})
		if p := policy.Explain("bash", string(raw)); p != nil {
			return "Error: " + p.Refusal(), nil
		}
	}
	name := strings.TrimSpace(in.Name)
	replaced, err := mcp.AddServer(name, srv)
	if err != nil {
		return "Error: " + err.Error(), nil
	}
	verb := "Added"
	if replaced {
		verb = "Updated"
	}
	if strings.TrimSpace(srv.URL) != "" {
		return fmt.Sprintf("%s MCP server %q (http: %s).\nRestart yy to use it: servers are loaded from config.json at startup.",
			verb, name, srv.URL), nil
	}
	line := strings.Join(append([]string{srv.Command}, srv.Args...), " ")
	return fmt.Sprintf("%s MCP server %q (stdio: %s).\nRestart yy to use it: servers are loaded from config.json at startup.",
		verb, name, line), nil
}
