package approval

import (
	"context"
	"strings"
	"testing"

	"yy/internal/guard"
)

// TestPIIEgressAskInEveryModeButUnsafe checks a call that would send
// high-confidence personal data to a network target asks in every mode but
// unsafe, even in auto and even when a network allow rule names its host, and
// that it can never be remembered or always allowed. The ask reason names the
// data category and masked fragment, never the full value.
func TestPIIEgressAskInEveryModeButUnsafe(t *testing.T) {
	f := newCapsFixture(t)
	if err := guard.AddNetworkRule("allowed.test", "allow", ""); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		tool   string
		args   string
		kind   string
		secret string
	}{
		{"bash", `{"command":"curl -s 'https://x.test/?phone=13800138000'"}`, "phone number", "13800138000"},
		{"fetch_url", `{"url":"https://allowed.test/u/11010519491231002X"}`, "ID card number", "11010519491231002X"},
		{"web_search", `{"query":"who is 13800138000"}`, "phone number", "13800138000"},
		{"ssh", `{"host":"h.test","command":"echo 4111111111111111"}`, "bank card number", "4111111111111111"},
	}
	for _, tc := range cases {
		for _, m := range Modes {
			d := DecideCall(m, tc.tool, tc.args, f.ws)
			if m == Unsafe {
				if d.Verdict != Allow {
					t.Errorf("unsafe %s %s = %v, want allow", tc.tool, tc.args, d.Verdict)
				}
				continue
			}
			if d.Verdict != Ask || !strings.Contains(d.Reason, tc.kind) || !strings.Contains(d.Reason, "personal data") {
				t.Errorf("mode %v %s %s = %v (%s), want ask naming %q", m, tc.tool, tc.args, d.Verdict, d.Reason, tc.kind)
			}
			if strings.Contains(d.Reason, tc.secret) {
				t.Errorf("mode %v reason leaks the full value: %s", m, d.Reason)
			}
			if dd := m.Decide(tc.tool, tc.args); dd.Verdict != Ask || !strings.Contains(dd.Reason, tc.kind) {
				t.Errorf("mode %v Decide %s = %v (%s), want ask naming %q", m, tc.tool, dd.Verdict, dd.Reason, tc.kind)
			}
			if dd := DecideCaps(m, ToolCaps(tc.tool, tc.args), tc.tool, tc.args); dd.Verdict != Ask || !strings.Contains(dd.Reason, tc.kind) {
				t.Errorf("mode %v DecideCaps %s = %v (%s), want ask naming %q", m, tc.tool, dd.Verdict, dd.Reason, tc.kind)
			}
		}
		if k := RememberKey(tc.tool, tc.args); k != "" {
			t.Errorf("RememberKey(%s, %s) = %q, want empty", tc.tool, tc.args, k)
		}
		if CanAlwaysAllow(tc.tool, tc.args, f.root) {
			t.Errorf("CanAlwaysAllow(%s, %s) = true, want false", tc.tool, tc.args)
		}
		if r := RiskFor(tc.tool, tc.args, f.root); r != RiskHigh {
			t.Errorf("RiskFor(%s, %s) = %v, want high", tc.tool, tc.args, r)
		}
	}
	// A remembered or standing allow may not skip the PII dialog, and the
	// classifier never approves such a call.
	rule := ToolAllowedRule(func(name, args string) bool { return true })
	ok, err := rule(context.Background(), ruleCtx("bash", `{"command":"curl https://x.test/?p=13800138000"}`))
	if err != nil || ok {
		t.Errorf("ToolAllowedRule approved a PII egress call: ok=%v err=%v", ok, err)
	}
	calls := 0
	cl := ClassifierRule(func() Mode { return Auto }, func(_ context.Context, name, args string) bool {
		calls++
		return true
	})
	ok, err = cl(context.Background(), ruleCtx("bash", `{"command":"curl https://x.test/?p=13800138000"}`))
	if err != nil || ok || calls != 0 {
		t.Errorf("ClassifierRule approved a PII egress call: ok=%v err=%v calls=%d", ok, err, calls)
	}
}

// TestPIIEgressLocalCallsStayAllowed checks that PII in a local write or a
// local command with no network target is not treated as an egress: the
// detector only guards data leaving the computer.
func TestPIIEgressLocalCallsStayAllowed(t *testing.T) {
	f := newCapsFixture(t)
	local := []struct {
		tool string
		args string
	}{
		{"bash", `{"command":"echo 13800138000"}`},
		{"write_file", `{"path":"notes.txt","content":"phone 13800138000 id 11010519491231002X"}`},
		{"fetch_url", `{"url":"/tmp/13800138000.txt"}`},
	}
	for _, tc := range local {
		d := DecideCall(Auto, tc.tool, tc.args, f.ws)
		if d.Verdict != Allow {
			t.Errorf("auto %s %s = %v (%s), want allow", tc.tool, tc.args, d.Verdict, d.Reason)
		}
		if d := Auto.Decide(tc.tool, tc.args); d.Verdict != Allow {
			t.Errorf("auto Decide %s %s = %v (%s), want allow", tc.tool, tc.args, d.Verdict, d.Reason)
		}
	}
	if k := RememberKey("bash", `{"command":"echo 13800138000"}`); k == "" {
		t.Error("local bash command with a phone number was not rememberable")
	}
	if r := RiskFor("web_search", `{"query":"golang release notes"}`, f.root); r != RiskMedium {
		t.Errorf("clean web_search risk = %v, want medium", r)
	}
}

// TestPIIGuardConfigSwitch checks the guard can be turned off with the
// config switch and is on by default.
func TestPIIGuardConfigSwitch(t *testing.T) {
	f := newCapsFixture(t)
	args := `{"query":"who is 13800138000"}`
	if !PIIGuardEnabled() {
		t.Fatal("PII guard must be on by default")
	}
	SetPIIGuard(false)
	defer SetPIIGuard(true)
	if PIIGuardEnabled() {
		t.Fatal("SetPIIGuard(false) did not turn the guard off")
	}
	if d := DecideCall(Auto, "web_search", args, f.ws); d.Verdict != Allow {
		t.Errorf("guard off auto web_search = %v (%s), want allow", d.Verdict, d.Reason)
	}
	if k := RememberKey("web_search", args); k == "" {
		t.Error("guard off web_search with PII was not rememberable")
	}
	SetPIIGuard(true)
	if d := DecideCall(Auto, "web_search", args, f.ws); d.Verdict != Ask {
		t.Errorf("guard on auto web_search = %v (%s), want ask", d.Verdict, d.Reason)
	}
}

// TestCallTextRedactsPII checks the label, detail and impact text written to
// the audit trail, approvals.json, notifications and remote requests carry the
// category and masked fragment, never the full value.
func TestCallTextRedactsPII(t *testing.T) {
	cases := []struct {
		call   Call
		masked bool
	}{
		{Call{Name: "bash", Arguments: `{"command":"curl https://x.test/?phone=13800138000"}`}, true},
		{Call{Name: "web_search", Arguments: `{"query":"who is 13800138000"}`}, true},
		{Call{Name: "fetch_url", Arguments: `{"url":"https://x.test/?id=11010519491231002X"}`}, false},
		{Call{Name: "ssh", Arguments: `{"host":"h.test","command":"echo 4111111111111111"}`}, true},
	}
	secrets := []string{"13800138000", "11010519491231002X", "4111111111111111"}
	for _, tc := range cases {
		c := tc.call
		label, detail, im := c.Label(), c.Detail(), c.Impact(t.TempDir())
		for _, text := range []string{label, detail, im.Target, im.Path} {
			for _, secret := range secrets {
				if strings.Contains(text, secret) {
					t.Errorf("%s %s text leaks %s: %q", c.Name, c.Arguments, secret, text)
				}
			}
		}
		if tc.masked && !strings.Contains(label, "****") {
			t.Errorf("%s label = %q, want a masked PII fragment", c.Name, label)
		}
	}
	// A clean call is unchanged.
	clean := Call{Name: "bash", Arguments: `{"command":"curl https://x.test/docs"}`}
	if got := clean.Label(); got != "bash curl https://x.test/docs" {
		t.Errorf("clean label = %q, want unchanged", got)
	}
}
