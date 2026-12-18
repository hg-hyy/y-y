// The user's own path rules in ~/.yy/sandbox_rules.json: loading them for the
// ruleset, and the save/confirm/add/remove calls the settings page and the
// approval dialog use. The file is signed with yy's seal key, so a rule
// written by a shell (or by the agent itself) is ignored until the person
// confirms it; the floor layer still runs first either way.
package sandbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/seal"
	"yy/internal/yyhome"
)

// UserRule is one rule in ~/.yy/sandbox_rules.json: a path pattern and what
// reading, writing and deleting a matching path may do. An empty action leaves
// that operation to the next rule. The old single-operation form (op and
// verdict) is still read and folded into the matching action.
type UserRule struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Read     string `json:"read,omitempty"`
	Write    string `json:"write,omitempty"`
	Delete   string `json:"delete,omitempty"`
	Op       string `json:"op,omitempty"`
	Verdict  string `json:"verdict,omitempty"`
	Note     string `json:"note,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// VerdictFor returns the verdict the rule sets for op and whether it sets one.
func (r UserRule) VerdictFor(op Op) (Verdict, bool) {
	var s string
	switch op {
	case OpRead:
		s = r.Read
	case OpWrite:
		s = r.Write
	case OpDelete:
		s = r.Delete
	}
	if s == "" {
		return Allow, false
	}
	v, ok := parseVerdict(s)
	return v, ok
}

// normalizeUserRule trims and checks one rule, folding the old op and verdict
// fields into the matching action.
func normalizeUserRule(r UserRule) (UserRule, error) {
	u := UserRule{
		ID:       strings.TrimSpace(r.ID),
		Path:     strings.TrimSpace(r.Path),
		Read:     strings.ToLower(strings.TrimSpace(r.Read)),
		Write:    strings.ToLower(strings.TrimSpace(r.Write)),
		Delete:   strings.ToLower(strings.TrimSpace(r.Delete)),
		Note:     strings.TrimSpace(r.Note),
		Disabled: r.Disabled,
	}
	op := strings.ToLower(strings.TrimSpace(r.Op))
	verdict := strings.ToLower(strings.TrimSpace(r.Verdict))
	if op != "" || verdict != "" {
		o, ok := parseOp(op)
		if !ok {
			return u, fmt.Errorf("unknown operation %q", r.Op)
		}
		v, ok := parseVerdict(verdict)
		if !ok {
			return u, fmt.Errorf("unknown verdict %q", r.Verdict)
		}
		switch o {
		case OpRead:
			if u.Read == "" {
				u.Read = v.String()
			}
		case OpWrite:
			if u.Write == "" {
				u.Write = v.String()
			}
		case OpDelete:
			if u.Delete == "" {
				u.Delete = v.String()
			}
		}
	}
	for _, f := range []struct{ name, value string }{{"read", u.Read}, {"write", u.Write}, {"delete", u.Delete}} {
		if f.value == "" {
			continue
		}
		if _, ok := parseVerdict(f.value); !ok {
			return u, fmt.Errorf("unknown verdict %q for %s", f.value, f.name)
		}
	}
	return u, nil
}

// errUnsignedRules is returned when sandbox_rules.json was written outside yy.
var errUnsignedRules = errors.New("sandbox_rules.json was changed outside yy; confirm it in Settings > Security first")

// userRuleFile is the shape of ~/.yy/sandbox_rules.json. User rules can make
// a path stricter or allow a path outside the workspace; they can never
// override a floor rule.
type userRuleFile struct {
	Rules []UserRule `json:"rules"`
}

// UserRulesPath returns the path of ~/.yy/sandbox_rules.json.
func UserRulesPath() (string, error) {
	dir, err := yyhome.Dir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("the yy folder is unavailable")
	}
	return filepath.Join(dir, "sandbox_rules.json"), nil
}

// parseUserRuleFile reads the rules, skipping entries with an unknown
// operation or verdict or an empty path.
func parseUserRuleFile(data []byte) ([]UserRule, error) {
	var f userRuleFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	var out []UserRule
	for i, r := range f.Rules {
		u, err := normalizeUserRule(r)
		if err != nil || u.Path == "" {
			continue
		}
		if u.Read == "" && u.Write == "" && u.Delete == "" {
			continue
		}
		if u.ID == "" {
			u.ID = fmt.Sprintf("user-%d", i+1)
		}
		out = append(out, u)
	}
	return out, nil
}

// UserRules returns the rules saved in ~/.yy/sandbox_rules.json and whether
// yy's signature on the file verified. A missing file is no rules and
// signed; rules in a file yy did not sign are returned for the settings page
// to show but are not applied.
func UserRules() (rules []UserRule, signed bool, err error) {
	path, err := UserRulesPath()
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	signed = seal.VerifyFile(path, data)
	rules, perr := parseUserRuleFile(data)
	if perr != nil {
		return nil, signed, fmt.Errorf("sandbox_rules.json is not valid: %w", perr)
	}
	return rules, signed, nil
}

// loadUserRules is the layer the ruleset compiles: only a signed file counts.
// Each rule becomes one row per action it sets, in file order, so the first
// matching rule wins.
func loadUserRules() []Rule {
	rules, signed, err := UserRules()
	if err != nil || !signed {
		return nil
	}
	out := make([]Rule, 0, len(rules)*3)
	for _, r := range rules {
		if r.Disabled {
			continue
		}
		for _, op := range []Op{OpRead, OpWrite, OpDelete} {
			v, ok := r.VerdictFor(op)
			if !ok {
				continue
			}
			out = append(out, Rule{ID: r.ID, Path: r.Path, Op: op, Verdict: v, Source: "user", Note: r.Note})
		}
	}
	return out
}

// SaveUserRules validates the rules, writes ~/.yy/sandbox_rules.json and
// signs it. Empty ids are filled in and duplicate ids get a numeric suffix.
func SaveUserRules(rules []UserRule) error {
	path, err := UserRulesPath()
	if err != nil {
		return err
	}
	f := userRuleFile{Rules: make([]UserRule, 0, len(rules))}
	used := map[string]bool{}
	for _, r := range rules {
		if id := strings.TrimSpace(r.ID); id != "" {
			used[id] = true
		}
	}
	next := 1
	seen := map[string]int{}
	for i, r := range rules {
		u, err := normalizeUserRule(r)
		if err != nil {
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
		if u.Path == "" {
			return fmt.Errorf("rule %d has no path", i+1)
		}
		if u.ID == "" {
			for used[fmt.Sprintf("user-%d", next)] {
				next++
			}
			u.ID = fmt.Sprintf("user-%d", next)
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
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}

// ConfirmUserRules signs a sandbox_rules.json that yy did not sign (the
// person saw its rules in the settings page), so the rules take effect.
func ConfirmUserRules() error {
	path, err := UserRulesPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	rules, err := parseUserRuleFile(data)
	if err != nil {
		return fmt.Errorf("sandbox_rules.json is not valid: %w", err)
	}
	return SaveUserRules(rules)
}

// AddUserRule puts a new rule at the top of the file, where the first match
// wins. A rule with the same path is updated, switched on and moved to the
// top instead of being listed twice. An unsigned file must be confirmed
// first, so adding a rule never quietly replaces what a shell wrote.
func AddUserRule(r UserRule) error {
	rules, signed, err := UserRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedRules
	}
	u, err := normalizeUserRule(r)
	if err != nil {
		return err
	}
	if u.Path == "" {
		return errors.New("the rule has no path")
	}
	kept := make([]UserRule, 0, len(rules)+1)
	for _, existing := range rules {
		if !strings.EqualFold(existing.Path, u.Path) {
			kept = append(kept, existing)
			continue
		}
		u.ID = existing.ID
		if u.Read == "" {
			u.Read = existing.Read
		}
		if u.Write == "" {
			u.Write = existing.Write
		}
		if u.Delete == "" {
			u.Delete = existing.Delete
		}
		u.Disabled = false
		if u.Note == "" {
			u.Note = existing.Note
		}
	}
	return SaveUserRules(append([]UserRule{u}, kept...))
}

// UpdateUserRule replaces the path, actions and note of the rule with r.ID
// and saves the file. A disabled rule stays disabled and the order is kept.
func UpdateUserRule(r UserRule) error {
	rules, signed, err := UserRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedRules
	}
	u, err := normalizeUserRule(r)
	if err != nil {
		return err
	}
	if u.Path == "" {
		return errors.New("the rule has no path")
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
		return fmt.Errorf("no rule with id %q", r.ID)
	}
	return SaveUserRules(rules)
}

// MoveUserRule moves the rule with id by delta places (negative is up) and
// saves the file; a move past either end does nothing.
func MoveUserRule(id string, delta int) error {
	rules, signed, err := UserRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedRules
	}
	idx := -1
	for i := range rules {
		if rules[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("no rule with id %q", id)
	}
	next := idx + delta
	if delta == 0 || next < 0 || next >= len(rules) {
		return nil
	}
	rules[idx], rules[next] = rules[next], rules[idx]
	return SaveUserRules(rules)
}

// SetUserRuleDisabled switches the rule with id on or off and saves the
// file; a disabled rule is kept in the file but no longer applies.
func SetUserRuleDisabled(id string, disabled bool) error {
	rules, signed, err := UserRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedRules
	}
	found := false
	for i := range rules {
		if rules[i].ID == id {
			rules[i].Disabled = disabled
			found = true
		}
	}
	if !found {
		return fmt.Errorf("no rule with id %q", id)
	}
	return SaveUserRules(rules)
}

// RemoveUserRule removes the rule with id and saves the file.
func RemoveUserRule(id string) error {
	rules, _, err := UserRules()
	if err != nil {
		return err
	}
	kept := make([]UserRule, 0, len(rules))
	for _, r := range rules {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	return SaveUserRules(kept)
}

// ClearUserRules removes ~/.yy/sandbox_rules.json and its signature.
func ClearUserRules() error {
	path, err := UserRulesPath()
	if err != nil {
		return err
	}
	return seal.RemoveFile(path)
}

// EffectiveRules lists every rule for root in evaluation order: the floor,
// the user's signed rules and the presets. The patterns are as written.
func EffectiveRules(root string) []Rule {
	out := floorRules(root)
	out = append(out, loadUserRules()...)
	out = append(out, presetRules(root)...)
	return out
}

// SystemRules lists the built-in rules for root in evaluation order: the
// floor rules and the preset rules. They are read-only and the person's own
// rules are listed separately.
func SystemRules(root string) []Rule {
	out := floorRules(root)
	return append(out, presetRules(root)...)
}
