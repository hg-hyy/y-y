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

// UserRule is one rule in ~/.yy/sandbox_rules.json, as the file spells it.
type UserRule struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Op       string `json:"op"`
	Verdict  string `json:"verdict"`
	Note     string `json:"note,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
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
		u := UserRule{
			ID:       strings.TrimSpace(r.ID),
			Path:     strings.TrimSpace(r.Path),
			Op:       strings.ToLower(strings.TrimSpace(r.Op)),
			Verdict:  strings.ToLower(strings.TrimSpace(r.Verdict)),
			Note:     strings.TrimSpace(r.Note),
			Disabled: r.Disabled,
		}
		if u.Path == "" {
			continue
		}
		if _, ok := parseOp(u.Op); !ok {
			continue
		}
		if _, ok := parseVerdict(u.Verdict); !ok {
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
func loadUserRules() []Rule {
	rules, signed, err := UserRules()
	if err != nil || !signed {
		return nil
	}
	out := make([]Rule, 0, len(rules))
	for _, r := range rules {
		if r.Disabled {
			continue
		}
		op, ok := parseOp(r.Op)
		if !ok {
			continue
		}
		v, ok := parseVerdict(r.Verdict)
		if !ok {
			continue
		}
		out = append(out, Rule{ID: r.ID, Path: r.Path, Op: op, Verdict: v, Source: "user", Note: r.Note})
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
	seen := map[string]int{}
	for i, r := range rules {
		u := UserRule{
			ID:       strings.TrimSpace(r.ID),
			Path:     strings.TrimSpace(r.Path),
			Op:       strings.ToLower(strings.TrimSpace(r.Op)),
			Verdict:  strings.ToLower(strings.TrimSpace(r.Verdict)),
			Note:     strings.TrimSpace(r.Note),
			Disabled: r.Disabled,
		}
		if u.Path == "" {
			return fmt.Errorf("rule %d has no path", i+1)
		}
		if _, ok := parseOp(u.Op); !ok {
			return fmt.Errorf("rule %d has an unknown operation %q", i+1, r.Op)
		}
		if _, ok := parseVerdict(u.Verdict); !ok {
			return fmt.Errorf("rule %d has an unknown verdict %q", i+1, r.Verdict)
		}
		if u.ID == "" {
			u.ID = fmt.Sprintf("user-%d", i+1)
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

// AddUserRule appends a rule and saves the file. The same path, operation
// and verdict twice is not added again. An unsigned file must be confirmed
// first, so adding a rule never quietly replaces what a shell wrote.
func AddUserRule(r UserRule) error {
	rules, signed, err := UserRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedRules
	}
	op := strings.ToLower(strings.TrimSpace(r.Op))
	v := strings.ToLower(strings.TrimSpace(r.Verdict))
	for i, existing := range rules {
		if strings.EqualFold(existing.Path, strings.TrimSpace(r.Path)) && existing.Op == op && existing.Verdict == v {
			if !existing.Disabled {
				return nil
			}
			rules[i].Disabled = false
			return SaveUserRules(rules)
		}
	}
	rules = append(rules, r)
	return SaveUserRules(rules)
}

// UpdateUserRule replaces the path, operation, verdict and note of the rule
// with r.ID and saves the file. A disabled rule stays disabled.
func UpdateUserRule(r UserRule) error {
	rules, signed, err := UserRules()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedRules
	}
	found := false
	for i := range rules {
		if rules[i].ID != r.ID {
			continue
		}
		rules[i].Path = strings.TrimSpace(r.Path)
		rules[i].Op = strings.ToLower(strings.TrimSpace(r.Op))
		rules[i].Verdict = strings.ToLower(strings.TrimSpace(r.Verdict))
		rules[i].Note = strings.TrimSpace(r.Note)
		found = true
	}
	if !found {
		return fmt.Errorf("no rule with id %q", r.ID)
	}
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
