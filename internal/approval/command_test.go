package approval

import (
	"strings"
	"testing"

	"yy/internal/guard"
)

// TestCommandRulesDecide checks allow, ask and deny command rules across the
// modes and both decision paths, and that red lines still win over an allow.
func TestCommandRulesDecide(t *testing.T) {
	f := newCapsFixture(t)
	if err := guard.AddCommandRule("git status*", "allow", ""); err != nil {
		t.Fatal(err)
	}
	if err := guard.AddCommandRule("npm publish*", "ask", ""); err != nil {
		t.Fatal(err)
	}
	if err := guard.AddCommandRule("rm -rf *", "deny", ""); err != nil {
		t.Fatal(err)
	}
	status := `{"command":"git status -s"}`
	for _, m := range Modes {
		if d := DecideCall(m, "bash", status, f.ws); d.Verdict != Allow {
			t.Errorf("mode %v allow rule = %v (%s), want allow", m, d.Verdict, d.Reason)
		}
		if d := m.Decide("bash", status); d.Verdict != Allow {
			t.Errorf("mode %v Decide allow rule = %v (%s), want allow", m, d.Verdict, d.Reason)
		}
	}
	publish := `{"command":"npm publish --access public"}`
	for _, m := range Modes {
		d := DecideCall(m, "bash", publish, f.ws)
		if m == Unsafe {
			if d.Verdict != Allow {
				t.Errorf("unsafe ask rule = %v (%s), want allow", d.Verdict, d.Reason)
			}
			continue
		}
		if d.Verdict != Ask || !strings.Contains(d.Reason, "command rule") {
			t.Errorf("mode %v ask rule = %v (%s), want ask by command rule", m, d.Verdict, d.Reason)
		}
	}
	remove := `{"command":"rm -rf build"}`
	for _, m := range Modes {
		d := DecideCall(m, "bash", remove, f.ws)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "command rule") {
			t.Errorf("mode %v deny rule = %v (%s), want deny by command rule", m, d.Verdict, d.Reason)
		}
		if d := m.Decide("bash", remove); d.Verdict != Deny {
			t.Errorf("mode %v Decide deny rule = %v (%s), want deny", m, d.Verdict, d.Reason)
		}
	}
	// A red line still wins over an allow rule.
	if err := guard.AddCommandRule("rm -rf /*", "allow", ""); err != nil {
		t.Fatal(err)
	}
	if d := DecideCall(Auto, "bash", `{"command":"rm -rf /"}`, f.ws); d.Verdict != Deny {
		t.Errorf("red line with allow rule = %v (%s), want deny", d.Verdict, d.Reason)
	}
	// A command rule does not touch tools that run no shell command.
	if err := guard.AddCommandRule("*", "deny", ""); err != nil {
		t.Fatal(err)
	}
	if d := DecideCall(Unsafe, "fetch_url", `{"url":"https://example.com"}`, f.ws); d.Verdict != Allow {
		t.Errorf("fetch_url = %v (%s), want allow", d.Verdict, d.Reason)
	}
}
