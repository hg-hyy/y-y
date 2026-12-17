package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

// TestUserRulesSigned checks a rules file yy did not sign is ignored, saving
// signs it and the rules then apply, and confirming an unsigned file signs it
// as written.
func TestUserRulesSigned(t *testing.T) {
	f := newRulesFixture(t)
	extra := filepath.Join(f.home, "data")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	path, err := UserRulesPath()
	if err != nil {
		t.Fatal(err)
	}
	// An unsigned file is ignored by the ruleset.
	raw := []byte(`{"rules":[{"id":"user-unsigned","path":"` + filepath.ToSlash(extra) + `/**","op":"write","verdict":"allow"}]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rs := NewRuleset(f.root)
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(extra, "a.txt")); d.Verdict != Deny {
		t.Errorf("unsigned user rule applied: %s (%s)", d.Verdict, d.RuleID)
	}
	rules, signed, err := UserRules()
	if err != nil {
		t.Fatal(err)
	}
	if signed {
		t.Fatal("an unsigned file reports signed")
	}
	if len(rules) != 1 || rules[0].ID != "user-unsigned" {
		t.Fatalf("unsigned rules = %+v, want the one rule for confirmation", rules)
	}
	if err := AddUserRule(UserRule{Path: "x/**", Op: "read", Verdict: "allow"}); err == nil {
		t.Fatal("AddUserRule over an unsigned file was allowed")
	}
	// Confirming signs the file as written and the rule takes effect.
	if err := ConfirmUserRules(); err != nil {
		t.Fatal(err)
	}
	rules, signed, err = UserRules()
	if err != nil || !signed || len(rules) != 1 {
		t.Fatalf("after confirm: rules=%+v signed=%v err=%v", rules, signed, err)
	}
	rs = NewRuleset(f.root)
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(extra, "a.txt")); d.Verdict != Allow || d.RuleID != "user-unsigned" {
		t.Errorf("confirmed rule = %s (%s), want allow user-unsigned", d.Verdict, d.RuleID)
	}
}

// TestUserRuleEditing checks Save/Add/Remove/Clear and the validation errors.
func TestUserRuleEditing(t *testing.T) {
	f := newRulesFixture(t)
	if err := SaveUserRules([]UserRule{
		{Path: "~/notes/**", Op: "read", Verdict: "allow", Note: "notes"},
		{ID: "mine", Path: "~/notes/secret.txt", Op: "delete", Verdict: "deny"},
	}); err != nil {
		t.Fatal(err)
	}
	rules, signed, err := UserRules()
	if err != nil || !signed || len(rules) != 2 {
		t.Fatalf("saved rules = %+v signed=%v err=%v", rules, signed, err)
	}
	if rules[0].ID == "" || rules[1].ID != "mine" {
		t.Errorf("ids = %q, %q; want a generated id then mine", rules[0].ID, rules[1].ID)
	}
	// The same rule twice is not added again; a different verdict is.
	if err := AddUserRule(UserRule{Path: "~/notes/**", Op: "read", Verdict: "allow"}); err != nil {
		t.Fatal(err)
	}
	if err := AddUserRule(UserRule{Path: "~/notes/**", Op: "delete", Verdict: "allow"}); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = UserRules()
	if len(rules) != 3 {
		t.Fatalf("rules after adds = %+v, want 3", rules)
	}
	if err := RemoveUserRule(rules[0].ID); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = UserRules()
	if len(rules) != 2 {
		t.Fatalf("rules after remove = %+v, want 2", rules)
	}
	// Invalid entries are refused and leave the file as it was.
	for _, bad := range []UserRule{
		{Path: "", Op: "read", Verdict: "allow"},
		{Path: "x/**", Op: "execute", Verdict: "allow"},
		{Path: "x/**", Op: "read", Verdict: "maybe"},
	} {
		if err := AddUserRule(bad); err == nil {
			t.Errorf("AddUserRule(%+v) was allowed", bad)
		}
	}
	if err := SaveUserRules([]UserRule{{ID: "a", Path: "a/**", Op: "read", Verdict: "allow"}, {ID: "a", Path: "b/**", Op: "read", Verdict: "allow"}}); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = UserRules()
	if len(rules) != 2 || rules[0].ID == rules[1].ID {
		t.Fatalf("duplicate ids were not made unique: %+v", rules)
	}
	// Clearing removes the file and the signature; the floor still holds.
	if err := ClearUserRules(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".yy", "sandbox_rules.json")); err == nil {
		t.Fatal("ClearUserRules left sandbox_rules.json")
	}
	if _, err := os.Stat(filepath.Join(f.home, ".yy", "sandbox_rules.json.sig")); err == nil {
		t.Fatal("ClearUserRules left the signature")
	}
	rules, signed, err = UserRules()
	if err != nil || !signed || len(rules) != 0 {
		t.Fatalf("after clear: rules=%+v signed=%v err=%v", rules, signed, err)
	}
}

// TestEffectiveRules checks the listing order and the source labels.
func TestEffectiveRules(t *testing.T) {
	f := newRulesFixture(t)
	if err := SaveUserRules([]UserRule{{ID: "user-a", Path: "~/a/**", Op: "read", Verdict: "allow"}}); err != nil {
		t.Fatal(err)
	}
	all := EffectiveRules(f.root)
	seenUser, seenFloor, seenPreset := -1, -1, -1
	for i, r := range all {
		switch r.Source {
		case "floor":
			if seenFloor < 0 {
				seenFloor = i
			}
		case "user":
			if r.ID == "user-a" {
				seenUser = i
			}
		case "preset":
			if seenPreset < 0 {
				seenPreset = i
			}
		}
	}
	if seenFloor < 0 || seenUser < 0 || seenPreset < 0 {
		t.Fatalf("missing a layer: floor=%d user=%d preset=%d", seenFloor, seenUser, seenPreset)
	}
	if !(seenFloor < seenUser && seenUser < seenPreset) {
		t.Errorf("layer order floor=%d user=%d preset=%d, want floor then user then preset", seenFloor, seenUser, seenPreset)
	}
}
