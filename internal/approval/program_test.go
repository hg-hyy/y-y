package approval

import (
	"strings"
	"testing"

	"yy/internal/guard"
)

// TestProgramBlacklistRefusesEveryMode checks a blocked program is refused in
// every approval mode, unsafe included, through both the workspace decision
// and the mode-only decision.
func TestProgramBlacklistRefusesEveryMode(t *testing.T) {
	f := newCapsFixture(t)
	if err := guard.AddProgram("curl", ""); err != nil {
		t.Fatal(err)
	}
	args := `{"command":"curl https://example.com"}`
	for _, m := range Modes {
		d := DecideCall(m, "bash", args, f.ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "program blacklist") {
			t.Errorf("mode %v DecideCall = %v (%s), want deny by program blacklist", m, d.Verdict, d.Reason)
		}
		if d := m.Decide("bash", args); d.Verdict != Deny || !strings.Contains(d.Reason, "program blacklist") {
			t.Errorf("mode %v Decide = %v (%s), want deny by program blacklist", m, d.Verdict, d.Reason)
		}
	}
	if d := DecideCall(Unsafe, "bash", `{"command":"echo hi"}`, f.ws); d.Verdict != Allow {
		t.Errorf("an unblocked program = %v (%s), want allow in unsafe", d.Verdict, d.Reason)
	}
	if d := DecideCall(Auto, "fetch_url", `{"url":"https://example.com"}`, f.ws); d.Verdict == Deny {
		t.Errorf("fetch_url was refused by the program blacklist: %s", d.Reason)
	}
}
