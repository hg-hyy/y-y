package approval

import (
	"strings"
	"testing"
)

// TestExternalToolsAskInEveryModeButUnsafe locks how mounted MCP tools and
// skill scripts are treated: they run code yy's sandbox does not cover, so
// every mode but unsafe asks before running them.
func TestExternalToolsAskInEveryModeButUnsafe(t *testing.T) {
	cases := []struct {
		name string
		mode Mode
		want Verdict
	}{
		{"mcp__fake__echo", Auto, Ask},
		{"mcp__fake__echo", Network, Ask},
		{"mcp__fake__echo", Always, Ask},
		{"mcp__fake__echo", Unsafe, Allow},
		{"run_skill_script", Auto, Ask},
		{"run_skill_script", Network, Ask},
		{"run_skill_script", Always, Ask},
		{"run_skill_script", Unsafe, Allow},
		{"load_skill", Auto, Allow},
		{"read_skill_resource", Auto, Allow},
		{"load_skill", Always, Allow},
	}
	for _, tc := range cases {
		if got := tc.mode.Decide(tc.name, `{}`).Verdict; got != tc.want {
			t.Errorf("%s in %s = %v, want %v", tc.name, tc.mode, got, tc.want)
		}
	}
}

func TestRequiresApprovalForExternalTools(t *testing.T) {
	for _, name := range []string{"mcp__fake__echo", "MCP__Fake__Echo", "run_skill_script", " run_skill_script "} {
		if !RequiresApproval(name) {
			t.Errorf("RequiresApproval(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"load_skill", "read_skill_resource", "read_file", "calculate"} {
		if RequiresApproval(name) {
			t.Errorf("RequiresApproval(%q) = true, want false", name)
		}
	}
}

// TestLabelsForExternalTools checks the approval dialog names the MCP server
// and tool, or the skill script, instead of dumping the raw JSON.
func TestLabelsForExternalTools(t *testing.T) {
	cases := []struct {
		name       string
		call       Call
		wantLabel  string
		wantDetail string
	}{
		{
			name:       "mcp call with arguments",
			call:       Call{Name: "mcp__fake__echo", Arguments: `{"text":"hi"}`},
			wantLabel:  `mcp fake echo {"text":"hi"}`,
			wantDetail: "Calls the MCP tool echo on server fake.",
		},
		{
			name:       "mcp call without arguments",
			call:       Call{Name: "mcp__web__search", Arguments: `{}`},
			wantLabel:  "mcp web search",
			wantDetail: "Calls the MCP tool search on server web.",
		},
		{
			name:       "skill script",
			call:       Call{Name: "run_skill_script", Arguments: `{"skillName":"calc","scriptName":"scripts/add.py","arguments":["1","2"]}`},
			wantLabel:  "run_skill_script calc scripts/add.py",
			wantDetail: "Runs the skill's script scripts/add.py on this computer.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.call.Label(); got != tc.wantLabel {
				t.Errorf("Label() = %q, want %q", got, tc.wantLabel)
			}
			if got := tc.call.Detail(); got != tc.wantDetail {
				t.Errorf("Detail() = %q, want %q", got, tc.wantDetail)
			}
		})
	}
	// A malformed mcp name still reads as a tool name, not as a panic.
	call := Call{Name: "mcp__only", Arguments: `{}`}
	if label := call.Label(); !strings.HasPrefix(label, "mcp__only") {
		t.Errorf("malformed label = %q", label)
	}
}
