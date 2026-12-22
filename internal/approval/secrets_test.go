package approval

import (
	"strings"
	"testing"

	"yy/internal/guard"
	"yy/internal/sandbox"
)

// TestFetchURLSecretsAskInAuto checks a fetch_url whose URL mentions a
// credential asks in every mode but unsafe, even when a network allow rule
// names its host, and that it can never be remembered or always allowed.
func TestFetchURLSecretsAskInAuto(t *testing.T) {
	f := newCapsFixture(t)
	if err := guard.AddNetworkRule("allowed.test", "allow", ""); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		`{"url":"https://api.example.com/v1?token=abc"}`,
		`{"url":"https://api.example.com/?password=hunter2"}`,
		`{"url":"https://allowed.test/.env"}`,
		`{"url":"https://allowed.test/keys/id_rsa"}`,
	}
	for _, args := range cases {
		for _, m := range Modes {
			d := DecideCall(m, "fetch_url", args, f.ws)
			if m == Unsafe {
				if d.Verdict != Allow {
					t.Errorf("unsafe %s = %v, want allow", args, d.Verdict)
				}
				continue
			}
			if d.Verdict != Ask || !strings.Contains(d.Reason, "credential") {
				t.Errorf("mode %v %s = %v (%s), want ask mentioning the credential", m, args, d.Verdict, d.Reason)
			}
			if dd := m.Decide("fetch_url", args); dd.Verdict != Ask {
				t.Errorf("mode %v Decide %s = %v, want ask", m, args, dd.Verdict)
			}
		}
		if k := RememberKey("fetch_url", args); k != "" {
			t.Errorf("RememberKey(%s) = %q, want empty", args, k)
		}
		if CanAlwaysAllow("fetch_url", args, f.root) {
			t.Errorf("CanAlwaysAllow(%s) = true, want false", args)
		}
	}
	if d := DecideCall(Auto, "fetch_url", `{"url":"https://allowed.test/docs?q=go"}`, f.ws); d.Verdict != Allow {
		t.Errorf("plain allowed fetch = %v (%s), want allow", d.Verdict, d.Reason)
	}
}

// TestEmptyRootPathRulesFailClosed checks the path rules still run when the
// workspace root is empty: the floor rules refuse writing the Windows hosts
// file instead of falling through to the capability default.
func TestEmptyRootPathRulesFailClosed(t *testing.T) {
	ws := sandbox.WorkspaceInfo{Root: "", Mode: sandbox.WorkspaceWrite}
	hosts := `{"path":"C:\\Windows\\System32\\drivers\\etc\\hosts"}`
	for _, m := range []Mode{Auto, AskAll, Unsafe} {
		d := DecideCall(m, "write_file", hosts, ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "floor-windows") {
			t.Errorf("mode %v empty-root hosts write = %v (%s), want deny by floor-windows", m, d.Verdict, d.Reason)
		}
	}
}
