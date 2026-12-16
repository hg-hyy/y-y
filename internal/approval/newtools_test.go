package approval

import (
	"strings"
	"testing"
)

// TestNewToolsApproval checks how the added tools are gated: web_search and
// ssh need approval like fetch_url, now never does, and network mode asks
// before web_search and ssh.
func TestNewToolsApproval(t *testing.T) {
	for _, name := range []string{"web_search", "ssh"} {
		if !RequiresApproval(name) {
			t.Errorf("RequiresApproval(%q) = false, want true", name)
		}
	}
	if RequiresApproval("now") {
		t.Error(`RequiresApproval("now") = true, want false`)
	}
	search := `{"query":"yy"}`
	remote := `{"host":"alice@example.com","command":"uptime"}`
	cases := []struct {
		mode Mode
		name string
		args string
		want Verdict
	}{
		{Auto, "web_search", search, Allow},
		{Network, "web_search", search, Ask},
		{Always, "web_search", search, Ask},
		{Unsafe, "web_search", search, Allow},
		{Auto, "ssh", remote, Allow},
		{Network, "ssh", remote, Ask},
		{Always, "ssh", remote, Ask},
		{Auto, "now", `{}`, Allow},
		{Always, "now", `{}`, Allow},
		// A red line still wins in every mode, unsafe included.
		{Unsafe, "ssh", `{"host":"alice@example.com","command":"rm -rf /"}`, Deny},
		{Unsafe, "ssh", `{"host":"alice@example.com","command":"shutdown -h now"}`, Deny},
	}
	for _, tc := range cases {
		if got := tc.mode.Decide(tc.name, tc.args).Verdict; got != tc.want {
			t.Errorf("%s %s in %s = %v, want %v", tc.mode, tc.name, tc.args, got, tc.want)
		}
	}
}

// TestNewToolLabels checks the approval dialog names the search query and the
// remote host and command instead of raw JSON.
func TestNewToolLabels(t *testing.T) {
	call := Call{Name: "web_search", Arguments: `{"query":"go 1.27 release"}`}
	if got := call.Label(); got != "web_search go 1.27 release" {
		t.Errorf("web_search Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "go 1.27 release") {
		t.Errorf("web_search Detail = %q, want the query", got)
	}
	call = Call{Name: "ssh", Arguments: `{"host":"alice@db.example","command":"uptime"}`}
	if got := call.Label(); got != "ssh alice@db.example uptime" {
		t.Errorf("ssh Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "alice@db.example") || !strings.Contains(got, "over SSH") {
		t.Errorf("ssh Detail = %q, want the host and SSH", got)
	}
	call = Call{Name: "now", Arguments: `{}`}
	if got := call.Label(); got != "now {}" && got != "now" {
		t.Errorf("now Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "date and time") {
		t.Errorf("now Detail = %q", got)
	}
}
