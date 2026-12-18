package approval

import "yy/internal/guard"

// commandRuleDecision applies the first matching command rule to a call. A
// deny rule refuses in every mode; an ask rule asks except in unsafe, which
// never prompts and lets the call run; an allow rule lets the matching
// command run without the capability checks.
func commandRuleDecision(m Mode, name, argsJSON string) (Decision, bool) {
	verdict, id, ok := guard.DecideCommand(name, argsJSON)
	if !ok {
		return Decision{}, false
	}
	switch verdict {
	case "deny":
		return Decision{Verdict: Deny, Reason: commandRuleReason(id)}, true
	case "ask":
		if m == Unsafe {
			return Decision{Verdict: Allow}, true
		}
		return Decision{Verdict: Ask, Reason: commandRuleReason(id)}, true
	case "allow":
		return Decision{Verdict: Allow}, true
	}
	return Decision{}, false
}

// commandRuleReason is the refusal or ask reason for a command rule.
func commandRuleReason(id string) string {
	return "command rule " + id
}
