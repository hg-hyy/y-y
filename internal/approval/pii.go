// PII egress approval: a call that would send high-confidence personal data
// (ID card number, bank card number, phone number) to a network target asks
// in every mode but unsafe, even in auto, and can never be remembered or
// always allowed. The detector itself lives in internal/policy (pii.go); this
// file wires it into the mode decision, the remember key, the always-allow
// gate and the risk tier.
package approval

import (
	"strings"
	"sync/atomic"

	"yy/internal/policy"
)

// piiGuardOff is set when config.json turns off the PII egress guard
// (pii_guard: false). Detection is on by default.
var piiGuardOff atomic.Bool

// SetPIIGuard turns deterministic PII egress detection on or off. It is on by
// default; config.json pii_guard:false turns it off.
func SetPIIGuard(on bool) { piiGuardOff.Store(!on) }

// PIIGuardEnabled reports whether deterministic PII egress detection is on.
func PIIGuardEnabled() bool { return !piiGuardOff.Load() }

// piiEgressAsk returns the Ask decision for a call that would send
// high-confidence personal data to a network target. Unsafe mode and a
// config that turned the guard off never ask here.
func piiEgressAsk(m Mode, name, argsJSON string) (Decision, bool) {
	if m == Unsafe || !PIIGuardEnabled() {
		return Decision{}, false
	}
	hits := policy.EgressPII(name, argsJSON)
	if len(hits) == 0 {
		return Decision{}, false
	}
	return Decision{Verdict: Ask, Reason: piiReason(hits), Basis: BasisRule}, true
}

// piiHits reports whether a call would send high-confidence personal data to
// a network target, for the remember and always-allow gates.
func piiHits(name, argsJSON string) bool {
	return PIIGuardEnabled() && len(policy.EgressPII(name, argsJSON)) > 0
}

// Label is the one-line call shown in the approval dialog, such as
// "bash rm -rf build" or "fetch_url example.com". High-confidence personal
// data is replaced by its category and a masked fragment, so the label written
// to the audit trail, approvals.json and remote requests never holds it.
func (c Call) Label() string { return policy.RedactPII(c.label()) }

// Detail is the sentence under the call in the approval dialog: what the tool
// is about to do; high-confidence personal data is masked like Label.
func (c Call) Detail() string { return policy.RedactPII(c.detail()) }

// piiReason names the data categories and masked fragments only, never the
// full values: the reason is shown in the dialog and can reach the audit
// trail, and the person confirms which categories are being sent.
func piiReason(hits []policy.PIIHit) string {
	seen := make(map[policy.PIIHit]bool, len(hits))
	parts := make([]string, 0, len(hits))
	for _, h := range hits {
		if seen[h] {
			continue
		}
		seen[h] = true
		parts = append(parts, h.String())
	}
	return "this call would send personal data to a network target (" + strings.Join(parts, ", ") +
		"); confirm the data categories before sending"
}
