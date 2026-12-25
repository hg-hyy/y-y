package approval

import (
	"yy/internal/guard"
	"yy/internal/policy"
)

// guardListDecision applies the built-in and person's guard lists to a call:
// plain http to a non-loopback host is refused in every mode, then the first
// matching command rule and network rule decide. A deny wins over an ask, an
// ask wins over an allow; an ask is skipped in unsafe mode, which never
// prompts; an allow lets the call run without the capability checks.
func guardListDecision(m Mode, name, argsJSON string) (Decision, bool) {
	if host := policy.PlaintextHTTP(name, argsJSON); host != "" {
		return Decision{Verdict: Deny, Reason: plaintextReason(host)}, true
	}
	cmdVerdict, cmdID, cmdOK := guard.DecideCommand(name, argsJSON)
	netVerdict, netID, netOK := guard.DecideNetwork(name, argsJSON)
	if !cmdOK && !netOK {
		return Decision{}, false
	}
	if cmdOK && cmdVerdict == "deny" {
		return Decision{Verdict: Deny, Reason: commandRuleReason(cmdID)}, true
	}
	if netOK && netVerdict == "deny" {
		return Decision{Verdict: Deny, Reason: networkRuleReason(netID)}, true
	}
	if cmdOK && cmdVerdict == "ask" {
		if m == Unsafe {
			return Decision{Verdict: Allow}, true
		}
		return Decision{Verdict: Ask, Reason: commandRuleReason(cmdID), Basis: BasisRule}, true
	}
	if netOK && netVerdict == "ask" {
		if m == Unsafe {
			return Decision{Verdict: Allow}, true
		}
		return Decision{Verdict: Ask, Reason: networkRuleReason(netID), Basis: BasisRule}, true
	}
	return Decision{Verdict: Allow}, true
}

// commandRuleReason is the refusal or ask reason for a command rule.
func commandRuleReason(id string) string {
	return "command rule " + id
}

// networkRuleReason is the refusal or ask reason for a network rule.
func networkRuleReason(id string) string {
	return "network rule " + id
}

// plaintextReason is the refusal for a plain http address that is not
// loopback.
func plaintextReason(host string) string {
	return "plain http is not allowed for " + host + "; use https"
}
