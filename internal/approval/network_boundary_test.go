package approval

import (
	"strings"
	"testing"

	"yy/internal/guard"
)

func TestPlaintextGitAndShellSSHNetworkRuleDecisions(t *testing.T) {
	f := newCapsFixture(t)
	if err := guard.AddNetworkRule("denied.example", "deny", ""); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []Mode{Unsafe, Auto, AskAll} {
		d := DecideCall(mode, "bash", `{"command":"git clone http://192.0.2.77/repo.git"}`, f.ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "plain http") {
			t.Errorf("mode %v git plain http = %v (%s), want plaintext deny", mode, d.Verdict, d.Reason)
		}
		d = DecideCall(mode, "bash", `{"command":"ssh denied.example uptime"}`, f.ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "network rule") {
			t.Errorf("mode %v shell ssh deny host = %v (%s), want network rule deny", mode, d.Verdict, d.Reason)
		}
		d = DecideCall(mode, "bash", `{"command":"curl -s https://ok.example -x http://192.0.2.99:8080"}`, f.ws)
		if d.Verdict == Deny && strings.Contains(d.Reason, "plain http") {
			t.Errorf("mode %v https via http proxy wrongly refused as plaintext: %s", mode, d.Reason)
		}
	}
}
