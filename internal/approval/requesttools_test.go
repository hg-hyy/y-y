package approval

import (
	"strings"
	"testing"
)

// TestRequestToolsPolicy locks the MCP tool outlet: it asks in every mode
// but unsafe, carries no capability of its own (the group's tools ask when
// called), and is never remembered so a remembered call cannot unlock any
// group without asking again.
func TestRequestToolsPolicy(t *testing.T) {
	if !RequiresApproval("request_tools") {
		t.Error(`RequiresApproval("request_tools") = false, want true`)
	}
	if caps := ToolCaps("request_tools", `{"group":"big"}`); caps != 0 {
		t.Errorf("ToolCaps(request_tools) = %v, want 0", caps)
	}
	if Rememberable("request_tools") {
		t.Error(`Rememberable("request_tools") = true, want false`)
	}
	if key := RememberKey("request_tools", `{"group":"big"}`); key != "" {
		t.Errorf("RememberKey(request_tools) = %q, want empty", key)
	}
	for _, tc := range []struct {
		mode Mode
		want Verdict
	}{
		{Auto, Ask},
		{Network, Ask},
		{Always, Ask},
		{Unsafe, Allow},
	} {
		if got := tc.mode.Decide("request_tools", `{"group":"big"}`).Verdict; got != tc.want {
			t.Errorf("request_tools in %s = %v, want %v", tc.mode, got, tc.want)
		}
	}
}

// TestRequestToolsLabels checks the approval dialog names the group to unlock
// and says the group's tools still ask on their own.
func TestRequestToolsLabels(t *testing.T) {
	call := Call{Name: "request_tools", Arguments: `{"group":"big"}`}
	if got := call.Label(); got != "request_tools big" {
		t.Errorf("Label() = %q, want request_tools big", got)
	}
	if got := call.Detail(); !strings.Contains(got, "Unlocks the MCP server group big") || !strings.Contains(got, "still asks") {
		t.Errorf("Detail() = %q", got)
	}
	list := Call{Name: "request_tools", Arguments: `{}`}
	if got := list.Label(); got != "request_tools" {
		t.Errorf("listing Label() = %q, want request_tools", got)
	}
	if got := list.Detail(); !strings.Contains(got, "Lists the configured MCP tool groups") {
		t.Errorf("listing Detail() = %q", got)
	}
}
