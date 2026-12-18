// The command rules in ~/.yy/command_rules.json: ordered patterns over the
// command line of a shell call, each with a verdict of allow, ask or deny.
// The first matching rule wins. A deny rule refuses in every mode; an allow
// rule lets the matching command run without the capability checks; an ask
// rule opens the approval dialog (except in unsafe mode). The file is signed
// with yy's seal key like the program blacklist.
package guard

import (
	"errors"
	"fmt"
	"strings"

	"yy/internal/policy"
)

// commandsFile is the command rules' file in the person's yy folder.
const commandsFile = "command_rules.json"

// CommandRule is one entry of the command rules: a pattern over the command
// line ("git status*", "curl *", "rm -rf *") and its verdict.
type CommandRule struct {
	ID       string `json:"id"`
	Pattern  string `json:"pattern"`
	Verdict  string `json:"verdict"`
	Note     string `json:"note,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

type commandFile struct {
	Rules []CommandRule `json:"rules"`
}

var errUnsignedCommands = errors.New("command_rules.json was changed outside yy; confirm it in Settings > Security first")

// normalizeCommandPattern folds a pattern to lower case with single spaces.
func normalizeCommandPattern(p string) string {
	return strings.ToLower(strings.Join(strings.Fields(p), " "))
}

// normalizeCommandRule trims and checks one command rule.
func normalizeCommandRule(r CommandRule) (CommandRule, error) {
	pattern := normalizeCommandPattern(r.Pattern)
	if pattern == "" {
		return CommandRule{}, errors.New("the command pattern is empty")
	}
	v := strings.ToLower(strings.TrimSpace(r.Verdict))
	switch v {
	case "allow", "ask", "deny":
	default:
		return CommandRule{}, fmt.Errorf("unknown verdict %q", r.Verdict)
	}
	return CommandRule{
		ID:       strings.TrimSpace(r.ID),
		Pattern:  pattern,
		Verdict:  v,
		Note:     strings.TrimSpace(r.Note),
		Disabled: r.Disabled,
	}, nil
}

// CommandRules returns the saved command rules in evaluation order and
// whether yy's signature on the file verified. A missing file is no rules
// and signed; rules in a file yy did not sign are returned for the settings
// page to show but are not applied.
func CommandRules() (rules []CommandRule, signed bool, err error) {
	f, signed, err := loadFile[commandFile](commandsFile)
	if err != nil {
		return nil, signed, err
	}
	out := make([]CommandRule, 0, len(f.Rules))
	for i, r := range f.Rules {
		u, err := normalizeCommandRule(r)
		if err != nil {
			continue
		}
		if u.ID == "" {
			u.ID = fmt.Sprintf("cmd-%d", i+1)
		}
		out = append(out, u)
	}
	return out, signed, nil
}

// SaveCommandRules validates and writes the rules and signs the file. Empty
// ids are filled in and duplicate ids get a numeric suffix.
func SaveCommandRules(rules []CommandRule) error {
	f := commandFile{Rules: make([]CommandRule, 0, len(rules))}
	used := map[string]bool{}
	for _, r := range rules {
		if id := strings.TrimSpace(r.ID); id != "" {
			used[id] = true
		}
	}
	next := 1
	seen := map[string]int{}
	for i, r := range rules {
		u, err := normalizeCommandRule(r)
		if err != nil {
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
		if u.ID == "" {
			for used[fmt.Sprintf("cmd-%d", next)] {
				next++
			}
			u.ID = fmt.Sprintf("cmd-%d", next)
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
	return saveFile(commandsFile, f)
}

// AddCommandRule puts a new rule at the top of the list, where the first
// match wins. A rule with the same pattern is updated, switched on and moved
// to the top instead of being listed twice. An unsigned file must be
// confirmed first.
func AddCommandRule(pattern, verdict, note string) error {
	rules, signed, err := CommandRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedCommands
	}
	u, err := normalizeCommandRule(CommandRule{Pattern: pattern, Verdict: verdict, Note: note})
	if err != nil {
		return err
	}
	kept := make([]CommandRule, 0, len(rules)+1)
	for _, existing := range rules {
		if existing.Pattern != u.Pattern {
			kept = append(kept, existing)
			continue
		}
		u.ID = existing.ID
		if u.Note == "" {
			u.Note = existing.Note
		}
	}
	return SaveCommandRules(append([]CommandRule{u}, kept...))
}

// UpdateCommandRule replaces the pattern, verdict and note of the rule with
// r.ID and saves the file. A disabled rule stays disabled and the order is
// kept.
func UpdateCommandRule(r CommandRule) error {
	rules, signed, err := CommandRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedCommands
	}
	u, err := normalizeCommandRule(r)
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
		return fmt.Errorf("no command rule with id %q", r.ID)
	}
	return SaveCommandRules(rules)
}

// MoveCommandRule moves the rule with id by delta places (negative is up)
// and saves the file; a move past either end does nothing.
func MoveCommandRule(id string, delta int) error {
	rules, signed, err := CommandRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedCommands
	}
	idx := -1
	for i := range rules {
		if rules[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("no command rule with id %q", id)
	}
	next := idx + delta
	if delta == 0 || next < 0 || next >= len(rules) {
		return nil
	}
	rules[idx], rules[next] = rules[next], rules[idx]
	return SaveCommandRules(rules)
}

// SetCommandRuleDisabled switches the rule with id on or off and saves the
// file; a disabled rule is kept in the file but no longer applies.
func SetCommandRuleDisabled(id string, disabled bool) error {
	rules, signed, err := CommandRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedCommands
	}
	found := false
	for i := range rules {
		if rules[i].ID == id {
			rules[i].Disabled = disabled
			found = true
		}
	}
	if !found {
		return fmt.Errorf("no command rule with id %q", id)
	}
	return SaveCommandRules(rules)
}

// RemoveCommandRule removes the rule with id and saves the file.
func RemoveCommandRule(id string) error {
	rules, _, err := CommandRules()
	if err != nil {
		return err
	}
	kept := make([]CommandRule, 0, len(rules))
	for _, r := range rules {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	return SaveCommandRules(kept)
}

// ClearCommandRules removes command_rules.json and its signature.
func ClearCommandRules() error { return clearFile(commandsFile) }

// ConfirmCommandRules signs a command_rules.json that yy did not sign.
func ConfirmCommandRules() error { return confirmFile(commandsFile) }

// DecideCommand returns the verdict and id of the first signed, enabled
// command rule that matches one of the command's simple commands.
func DecideCommand(toolName, argsJSON string) (verdict, ruleID string, ok bool) {
	rules, signed, err := CommandRules()
	if err != nil || !signed {
		return "", "", false
	}
	segments := policy.CommandSegments(toolName, argsJSON)
	if len(segments) == 0 {
		return "", "", false
	}
	for _, r := range rules {
		if r.Disabled {
			continue
		}
		for _, seg := range segments {
			if globMatch(r.Pattern, seg) {
				return r.Verdict, r.ID, true
			}
		}
	}
	return "", "", false
}

// globMatch matches pattern against s ignoring case, where * stands for any
// run of characters (spaces and slashes included) and ? for one character.
func globMatch(pattern, s string) bool {
	pattern = strings.ToLower(pattern)
	s = strings.ToLower(s)
	p, i := 0, 0
	star, match := -1, 0
	for i < len(s) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == s[i]):
			p++
			i++
		case p < len(pattern) && pattern[p] == '*':
			star = p
			match = i
			p++
		case star >= 0:
			p = star + 1
			match++
			i = match
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}
