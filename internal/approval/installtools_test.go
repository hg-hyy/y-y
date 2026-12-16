package approval

import (
	"strings"
	"testing"
)

// TestInstallToolsApproval checks how skill_install and mcp_add are gated:
// both write into the person's .yy folder outside the file sandbox, so auto,
// network and always ask first, and only unsafe lets them run.
func TestInstallToolsApproval(t *testing.T) {
	for _, name := range []string{"skill_install", "mcp_add"} {
		if !RequiresApproval(name) {
			t.Errorf("RequiresApproval(%q) = false, want true", name)
		}
	}
	cases := []struct {
		mode Mode
		name string
		args string
		want Verdict
	}{
		{Auto, "skill_install", `{"name":"demo","content":"---\nname: demo\ndescription: d\n---\n"}`, Ask},
		{Network, "skill_install", `{"name":"demo","content":"x"}`, Ask},
		{Always, "skill_install", `{"name":"demo","content":"x"}`, Ask},
		{Unsafe, "skill_install", `{"name":"demo","content":"x"}`, Allow},
		{Auto, "mcp_add", `{"name":"demo","command":"npx","args":["-y","srv"]}`, Ask},
		{Network, "mcp_add", `{"name":"demo","url":"https://example.com/mcp"}`, Ask},
		{Always, "mcp_add", `{"name":"demo","url":"https://example.com/mcp"}`, Ask},
		{Unsafe, "mcp_add", `{"name":"demo","url":"https://example.com/mcp"}`, Allow},
	}
	for _, tc := range cases {
		if got := tc.mode.Decide(tc.name, tc.args).Verdict; got != tc.want {
			t.Errorf("%s %s in %s = %v, want %v", tc.mode, tc.name, tc.args, got, tc.want)
		}
	}
}

// TestInstallToolLabels checks the dialog names the skill and the server
// command or address instead of raw JSON.
func TestInstallToolLabels(t *testing.T) {
	call := Call{Name: "skill_install", Arguments: `{"name":"demo","content":"---\nname: demo\n---\n"}`}
	if got := call.Label(); got != "skill_install demo" {
		t.Errorf("skill_install Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "demo") || !strings.Contains(got, "skills folder") {
		t.Errorf("skill_install Detail = %q, want the name and skills folder", got)
	}
	call = Call{Name: "skill_install", Arguments: `{"content":"x"}`}
	if got := call.Label(); got != "skill_install" {
		t.Errorf("skill_install unnamed Label = %q", got)
	}

	call = Call{Name: "mcp_add", Arguments: `{"name":"files","command":"npx","args":["-y","srv"]}`}
	if got := call.Label(); got != "mcp_add files npx" {
		t.Errorf("mcp_add Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "files") || !strings.Contains(got, "npx") {
		t.Errorf("mcp_add Detail = %q, want the name and command", got)
	}
	call = Call{Name: "mcp_add", Arguments: `{"name":"remote","url":"https://example.com/mcp"}`}
	if got := call.Label(); got != "mcp_add remote https://example.com/mcp" {
		t.Errorf("mcp_add http Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "https://example.com/mcp") {
		t.Errorf("mcp_add http Detail = %q", got)
	}
}
