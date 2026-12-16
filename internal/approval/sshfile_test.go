package approval

import (
	"strings"
	"testing"

	"yy/internal/policy"
)

// TestSSHFileApproval checks ssh_file is gated like the other external tools:
// auto, network and always ask on every call, unsafe allows it, and it can
// never be remembered for the session.
func TestSSHFileApproval(t *testing.T) {
	if !RequiresApproval("ssh_file") {
		t.Error(`RequiresApproval("ssh_file") = false, want true`)
	}
	if Rememberable("ssh_file") {
		t.Error(`Rememberable("ssh_file") = true, want false`)
	}
	args := `{"host":"alice@example.com","op":"read","path":"/etc/hosts"}`
	for _, tc := range []struct {
		mode Mode
		want Verdict
	}{
		{Auto, Ask},
		{Network, Ask},
		{Always, Ask},
		{Unsafe, Allow},
	} {
		if got := tc.mode.Decide("ssh_file", args).Verdict; got != tc.want {
			t.Errorf("ssh_file in %s = %v, want %v", tc.mode, got, tc.want)
		}
	}
	if !policy.ReachesNetwork("ssh_file", args) {
		t.Error(`policy.ReachesNetwork("ssh_file") = false, want true`)
	}
}

// TestSSHFileLabels checks the approval dialog names the operation, host and
// path instead of raw JSON, and describes each operation in words.
func TestSSHFileLabels(t *testing.T) {
	cases := []struct {
		args       string
		wantLabel  string
		wantDetail []string
	}{
		{
			`{"host":"alice@db.example","op":"read","path":"/etc/hosts"}`,
			"ssh_file read alice@db.example /etc/hosts",
			[]string{"/etc/hosts", "alice@db.example", "SFTP"},
		},
		{
			`{"host":"alice@db.example","op":"write","path":"/srv/app.conf","content":"x"}`,
			"ssh_file write alice@db.example /srv/app.conf",
			[]string{"/srv/app.conf", "alice@db.example", "SFTP", "replacing"},
		},
		{
			`{"host":"alice@db.example","op":"list","path":"/var/log"}`,
			"ssh_file list alice@db.example /var/log",
			[]string{"folder", "/var/log", "alice@db.example"},
		},
	}
	for _, tc := range cases {
		call := Call{Name: "ssh_file", Arguments: tc.args}
		if got := call.Label(); got != tc.wantLabel {
			t.Errorf("Label = %q, want %q", got, tc.wantLabel)
		}
		detail := call.Detail()
		for _, want := range tc.wantDetail {
			if !strings.Contains(detail, want) {
				t.Errorf("Detail = %q, want it to contain %q", detail, want)
			}
		}
	}
	// A call with no host or path still names the tool.
	if got := (Call{Name: "ssh_file", Arguments: `{}`}).Label(); got != "ssh_file {}" && got != "ssh_file" {
		t.Errorf("empty ssh_file Label = %q", got)
	}
}
