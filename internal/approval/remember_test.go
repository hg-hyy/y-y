package approval

import (
	"context"
	"testing"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"
)

// TestRememberableRules checks "remember this tool for this session" applies
// to fixed tools but never to dynamic execution surfaces: MCP tools, skill
// scripts, browser_eval and the installers ask every time.
func TestRememberableRules(t *testing.T) {
	yes := []string{"bash", "write_file", "fetch_url", "browser_open", "ssh", "skill_install"}
	no := []string{"", "mcp__srv__tool", "run_skill_script", "browser_eval", "skill_install", "mcp_add",
		"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard"}
	// skill_install is an installer: it must not be rememberable.
	yes = []string{"bash", "write_file", "fetch_url", "browser_open", "ssh"}
	for _, name := range yes {
		if !Rememberable(name) {
			t.Errorf("Rememberable(%q) = false, want true", name)
		}
	}
	for _, name := range no {
		if Rememberable(name) {
			t.Errorf("Rememberable(%q) = true, want false", name)
		}
	}
}

// TestToolAllowedRuleSkipsDynamicTools checks a remembered name cannot
// auto-approve a dynamic tool even if the map says so.
func TestToolAllowedRuleSkipsDynamicTools(t *testing.T) {
	rule := ToolAllowedRule(func(name string) bool { return true })
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"bash", true},
		{"write_file", true},
		{"mcp__srv__tool", false},
		{"run_skill_script", false},
		{"browser_eval", false},
		{"skill_install", false},
		{"mcp_add", false},
		{"desktop_mouse", false},
		{"desktop_keyboard", false},
	} {
		c := &toolapproval.ToolAutoApprovalRuleContext{
			FunctionCall: &message.FunctionCallContent{CallID: "1", Name: tc.name, Arguments: "{}"},
		}
		got, err := rule(ctx, c)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("rule(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
