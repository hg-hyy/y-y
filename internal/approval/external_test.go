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
		{"mcp__fake__echo", AskAll, Ask},
		{"mcp__fake__echo", AskAll, Ask},
		{"mcp__fake__echo", Unsafe, Allow},
		{"run_skill_script", Auto, Ask},
		{"run_skill_script", AskAll, Ask},
		{"run_skill_script", AskAll, Ask},
		{"run_skill_script", Unsafe, Allow},
		{"load_skill", Auto, Allow},
		{"read_skill_resource", Auto, Allow},
		{"load_skill", AskAll, Allow},
	}
	for _, tc := range cases {
		if got := tc.mode.Decide(tc.name, `{}`).Verdict; got != tc.want {
			t.Errorf("%s in %s = %v, want %v", tc.name, tc.mode, got, tc.want)
		}
	}
}

func TestRequiresApprovalForExternalTools(t *testing.T) {
	for _, name := range []string{"mcp__fake__echo", "MCP__Fake__Echo", "run_skill_script", " run_skill_script ", "research", "fanout"} {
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

// TestResearchToolPolicy checks the research tool's capabilities and how the
// modes decide it: auto allows it on its own, network and always ask once for
// the whole call, unsafe allows it, and its dialog label names the question.
func TestResearchToolPolicy(t *testing.T) {
	if caps := ToolCaps("research", `{"question":"where is x"}`); caps != CapFSRead|CapNet {
		t.Errorf("ToolCaps(research) = %v, want fs.read|net", caps)
	}
	for _, tc := range []struct {
		mode Mode
		want Verdict
	}{
		{Auto, Allow},
		{AskAll, Ask},
		{AskAll, Ask},
		{Unsafe, Allow},
	} {
		if got := tc.mode.Decide("research", `{"question":"where is x"}`).Verdict; got != tc.want {
			t.Errorf("research in %s = %v, want %v", tc.mode, got, tc.want)
		}
	}
	call := Call{Name: "research", Arguments: `{"question":"where is the config loader?"}`}
	if got := call.Label(); got != "research" {
		t.Errorf("Label() = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "read-only research subagent") || !strings.Contains(got, "cannot write files") || !strings.Contains(got, "where is the config loader?") {
		t.Errorf("Detail() = %q", got)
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
			wantLabel:  "mcp fake echo",
			wantDetail: "Calls the MCP tool echo on server fake.",
		},
		{
			name:       "mcp call without arguments",
			call:       Call{Name: "mcp__web__search", Arguments: `{}`},
			wantLabel:  "mcp web search",
			wantDetail: "Calls the MCP tool search on server web.",
		},
		{
			name:       "mcp call gateway names the real tool",
			call:       Call{Name: "mcp__big__call_tool", Arguments: `{"tool":"tool07","arguments":{"text":"hi"}}`},
			wantLabel:  "mcp big call_tool",
			wantDetail: "Calls the MCP tool tool07 on server big.",
		},
		{
			name:       "mcp call gateway without a tool name",
			call:       Call{Name: "mcp__big__call_tool", Arguments: `{}`},
			wantLabel:  "mcp big call_tool",
			wantDetail: "Calls the MCP tool call_tool on server big.",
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
	// Arguments never reach the label, the audit trail or approvals.json.
	secret := Call{Name: "mcp__agent-desktop__desktop_type", Arguments: `{"text":"hunter2-password"}`}
	if label := secret.Label(); strings.Contains(label, "hunter2") {
		t.Errorf("MCP label leaks arguments: %q", label)
	}
}

// TestFanoutToolPolicy checks the fanout tool matches research: read-only
// subagents that may reach the network, so it asks once for the whole call in
// ask mode, allows itself in auto and unsafe, can never be remembered, and
// its dialog label shows only the tool name while the detail names the
// questions and how many subagents run in parallel.
func TestFanoutToolPolicy(t *testing.T) {
	args := `{"questions":["where is the config loader?","where are the tests?"]}`
	if caps := ToolCaps("fanout", args); caps != CapFSRead|CapNet {
		t.Errorf("ToolCaps(fanout) = %v, want fs.read|net", caps)
	}
	for _, tc := range []struct {
		mode Mode
		want Verdict
	}{
		{Auto, Allow},
		{AskAll, Ask},
		{Unsafe, Allow},
	} {
		if got := tc.mode.Decide("fanout", args).Verdict; got != tc.want {
			t.Errorf("fanout in %s = %v, want %v", tc.mode, got, tc.want)
		}
	}
	if Rememberable("fanout") || CanAlwaysAllow("fanout", args, "/work") {
		t.Error("fanout must never be rememberable or always-allowed")
	}
	call := Call{Name: "fanout", Arguments: args}
	if got := call.Label(); got != "fanout" {
		t.Errorf("Label() = %q, want fanout", got)
	}
	got := call.Detail()
	for _, want := range []string{"2 read-only research subagents in parallel", "where is the config loader?", "cannot write files"} {
		if !strings.Contains(got, want) {
			t.Errorf("Detail() = %q, want it to contain %q", got, want)
		}
	}
	if single := (Call{Name: "fanout", Arguments: `{"questions":["where is x?"]}`}).Detail(); !strings.Contains(single, "where is x?") {
		t.Errorf("single-question Detail() = %q", single)
	}
}
