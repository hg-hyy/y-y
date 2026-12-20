// The network rules in ~/.yy/network_rules.json: ordered host patterns with a
// verdict of allow, ask or deny. The first matching rule wins. A deny rule
// refuses in every mode; an ask rule opens the approval dialog (except in
// unsafe mode); an allow rule lets the matching call skip the capability
// checks. The file is signed with yy's seal key like the program blacklist.
package guard

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"yy/internal/policy"
)

// networksFile is the network rules' file in the person's yy folder.
const networksFile = "network_rules.json"

// NetworkRule is one entry of the network rules: a host pattern such as
// example.com or *.example.com and its verdict.
type NetworkRule struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Verdict  string `json:"verdict"`
	Note     string `json:"note,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

type networkFile struct {
	Rules []NetworkRule `json:"rules"`
}

var errUnsignedNetworks = errors.New("network_rules.json was changed outside yy; confirm it in Settings > Security first")

// normalizeHostPattern folds a host pattern to lower case, dropping a scheme
// and path when the person pasted a whole address.
func normalizeHostPattern(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = u.Hostname()
		}
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, ".")
	return strings.TrimSpace(s)
}

// normalizeNetworkRule trims and checks one network rule.
func normalizeNetworkRule(r NetworkRule) (NetworkRule, error) {
	host := normalizeHostPattern(r.Host)
	if host == "" {
		return NetworkRule{}, errors.New("the host is empty")
	}
	v := strings.ToLower(strings.TrimSpace(r.Verdict))
	switch v {
	case "allow", "ask", "deny":
	default:
		return NetworkRule{}, fmt.Errorf("unknown verdict %q", r.Verdict)
	}
	return NetworkRule{
		ID:       strings.TrimSpace(r.ID),
		Host:     host,
		Verdict:  v,
		Note:     strings.TrimSpace(r.Note),
		Disabled: r.Disabled,
	}, nil
}

// NetworkRules returns the saved network rules in evaluation order and
// whether yy's signature on the file verified. A missing file is no rules
// and signed; rules in a file yy did not sign are returned for the settings
// page to show but are not applied.
func NetworkRules() (rules []NetworkRule, signed bool, err error) {
	f, signed, err := loadFile[networkFile](networksFile)
	if err != nil {
		return nil, signed, err
	}
	out := make([]NetworkRule, 0, len(f.Rules))
	for i, r := range f.Rules {
		u, err := normalizeNetworkRule(r)
		if err != nil {
			continue
		}
		if u.ID == "" {
			u.ID = fmt.Sprintf("net-%d", i+1)
		}
		out = append(out, u)
	}
	return out, signed, nil
}

// SaveNetworkRules validates and writes the rules and signs the file. Empty
// ids are filled in and duplicate ids get a numeric suffix.
func SaveNetworkRules(rules []NetworkRule) error {
	f := networkFile{Rules: make([]NetworkRule, 0, len(rules))}
	used := map[string]bool{}
	for _, r := range rules {
		if id := strings.TrimSpace(r.ID); id != "" {
			used[id] = true
		}
	}
	next := 1
	seen := map[string]int{}
	for i, r := range rules {
		u, err := normalizeNetworkRule(r)
		if err != nil {
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
		if u.ID == "" {
			for used[fmt.Sprintf("net-%d", next)] {
				next++
			}
			u.ID = fmt.Sprintf("net-%d", next)
			used[u.ID] = true
			next++
		}
		if n := seen[u.ID]; n > 0 {
			seen[u.ID] = n + 1
			u.ID = fmt.Sprintf("%s-%d", u.ID, n+1)
		} else {
			seen[u.ID] = 1
		}
		f.Rules = append(f.Rules, u)
	}
	return saveFile(networksFile, f)
}

// AddNetworkRule puts a new rule at the top of the list, where the first
// match wins. A rule with the same host pattern is updated, switched on and
// moved to the top instead of being listed twice. An unsigned file must be
// confirmed first.
func AddNetworkRule(host, verdict, note string) error {
	rules, signed, err := NetworkRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedNetworks
	}
	u, err := normalizeNetworkRule(NetworkRule{Host: host, Verdict: verdict, Note: note})
	if err != nil {
		return err
	}
	kept := make([]NetworkRule, 0, len(rules)+1)
	for _, existing := range rules {
		if existing.Host != u.Host {
			kept = append(kept, existing)
			continue
		}
		u.ID = existing.ID
		if u.Note == "" {
			u.Note = existing.Note
		}
	}
	return SaveNetworkRules(append([]NetworkRule{u}, kept...))
}

// UpdateNetworkRule replaces the host, verdict and note of the rule with
// r.ID and saves the file. A disabled rule stays disabled and the order is
// kept.
func UpdateNetworkRule(r NetworkRule) error {
	rules, signed, err := NetworkRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedNetworks
	}
	u, err := normalizeNetworkRule(r)
	if err != nil {
		return err
	}
	found := false
	for i := range rules {
		if rules[i].ID != r.ID {
			continue
		}
		u.ID = rules[i].ID
		u.Disabled = rules[i].Disabled
		rules[i] = u
		found = true
	}
	if !found {
		return fmt.Errorf("no network rule with id %q", r.ID)
	}
	return SaveNetworkRules(rules)
}

// MoveNetworkRule moves the rule with id by delta places (negative is up)
// and saves the file; a move past either end does nothing.
func MoveNetworkRule(id string, delta int) error {
	rules, signed, err := NetworkRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedNetworks
	}
	idx := -1
	for i := range rules {
		if rules[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("no network rule with id %q", id)
	}
	next := idx + delta
	if delta == 0 || next < 0 || next >= len(rules) {
		return nil
	}
	rules[idx], rules[next] = rules[next], rules[idx]
	return SaveNetworkRules(rules)
}

// SetNetworkRuleDisabled switches the rule with id on or off and saves the
// file; a disabled rule is kept in the file but no longer applies.
func SetNetworkRuleDisabled(id string, disabled bool) error {
	rules, signed, err := NetworkRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedNetworks
	}
	found := false
	for i := range rules {
		if rules[i].ID == id {
			rules[i].Disabled = disabled
			found = true
		}
	}
	if !found {
		return fmt.Errorf("no network rule with id %q", id)
	}
	return SaveNetworkRules(rules)
}

// RemoveNetworkRule removes the rule with id and saves the file.
func RemoveNetworkRule(id string) error {
	rules, _, err := NetworkRules()
	if err != nil {
		return err
	}
	kept := make([]NetworkRule, 0, len(rules))
	for _, r := range rules {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	return SaveNetworkRules(kept)
}

// ClearNetworkRules removes network_rules.json and its signature.
func ClearNetworkRules() error { return clearFile(networksFile) }

// ConfirmNetworkRules signs a network_rules.json that yy did not sign.
func ConfirmNetworkRules() error { return confirmFile(networksFile) }

// HostMatches reports whether a host pattern covers a host name: a plain
// pattern matches exactly, a pattern with * or ? matches as a glob where *
// spans any run of characters (so *.example.com covers subdomains).
func HostMatches(pattern, host string) bool {
	pattern = normalizeHostPattern(pattern)
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if pattern == "" || host == "" {
		return false
	}
	if strings.ContainsAny(pattern, "*?") {
		return globMatch(pattern, host)
	}
	return pattern == host
}

// DecideHost returns the verdict and id of the first signed, enabled network
// rule that matches host. It is used for redirect hops, where the host is not
// in the tool arguments the call was approved for.
func DecideHost(host string) (verdict, ruleID string, ok bool) {
	rules, signed, err := NetworkRules()
	if err != nil || !signed {
		return "", "", false
	}
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" {
		return "", "", false
	}
	for _, r := range rules {
		if r.Disabled {
			continue
		}
		if HostMatches(r.Host, host) {
			return r.Verdict, r.ID, true
		}
	}
	return "", "", false
}

// DecideNetwork returns the verdict and id of the first signed, enabled
// network rule that matches one of the hosts a call reaches.
func DecideNetwork(toolName, argsJSON string) (verdict, ruleID string, ok bool) {
	rules, signed, err := NetworkRules()
	if err != nil || !signed {
		return "", "", false
	}
	hosts := policy.NetworkHosts(toolName, argsJSON)
	if len(hosts) == 0 {
		return "", "", false
	}
	for _, r := range rules {
		if r.Disabled {
			continue
		}
		for _, h := range hosts {
			if HostMatches(r.Host, h) {
				return r.Verdict, r.ID, true
			}
		}
	}
	return "", "", false
}
