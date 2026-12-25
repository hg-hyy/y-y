package approval

import (
	"testing"

	"yy/internal/policy"
	"yy/internal/toolsurface"
)

// skillsProviderTools are the tools the skills provider mounts dynamically;
// they are real tool names in the approval tables but are not in toolsurface.
var skillsProviderTools = map[string]bool{
	"load_skill":          true,
	"read_skill_resource": true,
	"run_skill_script":    true,
}

// zeroCapTools are the registry tools that intentionally declare no
// capability: they neither read or write files, execute, reach the network,
// take screen pictures nor touch credentials or yy metadata. A new registry
// tool that falls through ToolCaps to zero capabilities fails this gate until
// its capability is declared here or in caps.go.
var zeroCapTools = map[string]bool{
	"calculate":     true,
	"now":           true,
	"ask_user":      true,
	"request_tools": true,
	"open_artifact": true,
	"search_chats":  true,
	"task_status":   true,
	"task_stop":     true,
}

// TestToolSurfaceApprovalTables pins the approval tables to the tool registry
// (toolsurface): every registered tool declares a capability or is listed as
// zero-capability, every never-remembered name is a real tool, and desktop
// tools are never rememberable.
func TestToolSurfaceApprovalTables(t *testing.T) {
	names := toolsurface.Names()
	if len(names) == 0 {
		t.Fatal("toolsurface.Names() is empty")
	}
	registered := make(map[string]bool, len(names))
	for _, n := range names {
		registered[n] = true
		caps := ToolCaps(n, "{}")
		if caps == 0 && !zeroCapTools[n] {
			t.Errorf("tool %q declares no capability in ToolCaps and is not in the zeroCapTools allowlist; declare its capability or record why it has none", n)
		}
		if zeroCapTools[n] && caps != 0 {
			t.Errorf("tool %q is in the zeroCapTools allowlist but ToolCaps returns %s; remove it from the allowlist", n, caps)
		}
	}
	for n := range zeroCapTools {
		if !registered[n] {
			t.Errorf("zeroCapTools names %q, which is not in the tool registry (toolsurface)", n)
		}
	}
	for n := range neverRemember {
		if !registered[n] && !skillsProviderTools[n] {
			t.Errorf("neverRemember names %q, which is neither in the tool registry nor a skills-provider tool; a renamed or removed tool leaves a stale safety entry", n)
		}
		if Rememberable(n) {
			t.Errorf("Rememberable(%q) = true, want false (listed in neverRemember)", n)
		}
	}
	for n := range skillsProviderTools {
		if !registered[n] {
			continue
		}
		t.Errorf("skills-provider tool %q is also in the tool registry (toolsurface); the two lists must not overlap", n)
	}
	for _, n := range names {
		if policy.IsDesktopTool(n) && Rememberable(n) {
			t.Errorf("Rememberable(%q) = true for a desktop tool; desktop calls must always ask", n)
		}
	}
}
