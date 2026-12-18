package approval

import (
	"strings"
	"testing"

	"yy/internal/guard"
)

// TestNetworkRulesAndPlaintext checks domain rules (allow, ask, deny) across
// the modes and that plain http to a non-loopback host is refused in every
// mode, while https and loopback http pass.
func TestNetworkRulesAndPlaintext(t *testing.T) {
	f := newCapsFixture(t)
	if err := guard.AddNetworkRule("*.example.com", "deny", ""); err != nil {
		t.Fatal(err)
	}
	if err := guard.AddNetworkRule("ask.test", "ask", ""); err != nil {
		t.Fatal(err)
	}
	if err := guard.AddNetworkRule("allowed.test", "allow", ""); err != nil {
		t.Fatal(err)
	}
	denied := `{"url":"https://sub.example.com/x"}`
	for _, m := range Modes {
		d := DecideCall(m, "fetch_url", denied, f.ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "network rule") {
			t.Errorf("mode %v network deny = %v (%s), want deny by network rule", m, d.Verdict, d.Reason)
		}
		if d := m.Decide("fetch_url", denied); d.Verdict != Deny {
			t.Errorf("mode %v Decide network deny = %v (%s), want deny", m, d.Verdict, d.Reason)
		}
	}
	ask := `{"url":"https://ask.test/x"}`
	for _, m := range Modes {
		d := DecideCall(m, "fetch_url", ask, f.ws)
		if m == Unsafe {
			if d.Verdict != Allow {
				t.Errorf("unsafe network ask = %v (%s), want allow", d.Verdict, d.Reason)
			}
			continue
		}
		if d.Verdict != Ask || !strings.Contains(d.Reason, "network rule") {
			t.Errorf("mode %v network ask = %v (%s), want ask by network rule", m, d.Verdict, d.Reason)
		}
	}
	allowed := `{"url":"https://allowed.test/x"}`
	for _, m := range Modes {
		if d := DecideCall(m, "fetch_url", allowed, f.ws); d.Verdict != Allow {
			t.Errorf("mode %v network allow = %v (%s), want allow", m, d.Verdict, d.Reason)
		}
	}
	// Plain http to a non-loopback host is refused in every mode.
	plain := `{"url":"http://plain.test/x"}`
	for _, m := range Modes {
		d := DecideCall(m, "fetch_url", plain, f.ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "plain http") {
			t.Errorf("mode %v plain http = %v (%s), want deny by plaintext policy", m, d.Verdict, d.Reason)
		}
		if d := m.Decide("fetch_url", plain); d.Verdict != Deny {
			t.Errorf("mode %v Decide plain http = %v (%s), want deny", m, d.Verdict, d.Reason)
		}
	}
	// A plain http command that reaches the network is refused too, even
	// when a command rule would allow the command.
	if err := guard.AddCommandRule("curl *", "allow", ""); err != nil {
		t.Fatal(err)
	}
	if d := DecideCall(Auto, "bash", `{"command":"curl http://plain.test/x"}`, f.ws); d.Verdict != Deny {
		t.Errorf("curl plain http with allow rule = %v (%s), want deny", d.Verdict, d.Reason)
	}
	// https and loopback http pass.
	if d := DecideCall(Unsafe, "fetch_url", `{"url":"https://ok.test/x"}`, f.ws); d.Verdict != Allow {
		t.Errorf("https = %v (%s), want allow", d.Verdict, d.Reason)
	}
	if d := DecideCall(Unsafe, "fetch_url", `{"url":"http://127.0.0.1:8080/x"}`, f.ws); d.Verdict != Allow {
		t.Errorf("loopback http = %v (%s), want allow", d.Verdict, d.Reason)
	}
}
