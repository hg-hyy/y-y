package sandbox

import (
	"os"
	"path/filepath"
	"strings"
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
		{Path: "~/notes/**", Read: "allow", Write: "ask", Delete: "ask", Note: "notes"},
		{ID: "mine", Path: "~/notes/secret.txt", Read: "deny", Write: "deny", Delete: "deny"},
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
	// A new rule goes to the top; adding the same path again updates it in
	// place instead of listing it twice.
	if err := AddUserRule(UserRule{Path: "~/other/**", Read: "allow", Write: "ask", Delete: "ask"}); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = UserRules()
	if len(rules) != 3 || rules[0].Path != "~/other/**" {
		t.Fatalf("rules after add = %+v, want the new rule first", rules)
	}
	if err := AddUserRule(UserRule{Path: "~/other/**", Op: "write", Verdict: "deny"}); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = UserRules()
	if len(rules) != 3 || rules[0].Read != "allow" || rules[0].Write != "deny" || rules[0].Delete != "ask" {
		t.Fatalf("adding the same path again = %+v, want write deny kept with the other actions", rules[0])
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
		{Path: "x/**", Read: "maybe"},
	} {
		if err := AddUserRule(bad); err == nil {
			t.Errorf("AddUserRule(%+v) was allowed", bad)
		}
	}
	if err := SaveUserRules([]UserRule{{ID: "a", Path: "a/**", Read: "allow"}, {ID: "a", Path: "b/**", Read: "allow"}}); err != nil {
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

// TestUserRuleThreeActionsAndOrder checks that one rule decides read, write
// and delete separately, the first matching rule wins, and moving a rule
// changes the decision.
func TestUserRuleThreeActionsAndOrder(t *testing.T) {
	f := newRulesFixture(t)
	dir := filepath.Join(f.home, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "a.txt")
	pat := filepath.ToSlash(dir) + "/**"
	if err := SaveUserRules([]UserRule{
		{ID: "top", Path: pat, Read: "deny", Write: "ask", Delete: "deny"},
		{ID: "below", Path: pat, Read: "allow", Write: "allow", Delete: "allow"},
	}); err != nil {
		t.Fatal(err)
	}
	check := func(want map[Op]Verdict, wantID string) {
		t.Helper()
		rs := NewRuleset(f.root)
		for op, verdict := range want {
			d := rs.DecideForMode(WorkspaceWrite, op, target)
			if d.Verdict != verdict || d.RuleID != wantID {
				t.Errorf("%s: got %s by %s, want %s by %s", op, d.Verdict, d.RuleID, verdict, wantID)
			}
		}
	}
	check(map[Op]Verdict{OpRead: Deny, OpWrite: Ask, OpDelete: Deny}, "top")
	// Moving the lower rule above the top one lets it decide every action.
	if err := MoveUserRule("below", -1); err != nil {
		t.Fatal(err)
	}
	rules, _, _ := UserRules()
	if len(rules) != 2 || rules[0].ID != "below" {
		t.Fatalf("after move: %+v", rules)
	}
	check(map[Op]Verdict{OpRead: Allow, OpWrite: Allow, OpDelete: Allow}, "below")
	// An action a rule leaves unset falls through to the next rule and the
	// default: only the read verdict is set here.
	if err := SaveUserRules([]UserRule{{ID: "read-only", Path: pat, Read: "deny"}}); err != nil {
		t.Fatal(err)
	}
	rs := NewRuleset(f.root)
	if d := rs.DecideForMode(WorkspaceWrite, OpRead, target); d.Verdict != Deny || d.RuleID != "read-only" {
		t.Errorf("read = %s by %s, want deny by read-only", d.Verdict, d.RuleID)
	}
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, target); d.RuleID != "default-write" {
		t.Errorf("write = %s by %s, want the default rule", d.Verdict, d.RuleID)
	}
}

// TestUserRuleLegacyFile checks a rules file in the old op and verdict form is
// read as the matching action and rewritten in the new form when saved.
func TestUserRuleLegacyFile(t *testing.T) {
	f := newRulesFixture(t)
	dir := filepath.Join(f.home, "legacy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path, err := UserRulesPath()
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"rules":[{"id":"old","path":"` + filepath.ToSlash(dir) + `/**","op":"write","verdict":"allow"}]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rules, _, err := UserRules()
	if err != nil || len(rules) != 1 {
		t.Fatalf("legacy rules = %+v err=%v", rules, err)
	}
	if rules[0].Write != "allow" || rules[0].Read != "" || rules[0].Delete != "" {
		t.Fatalf("legacy rule = %+v, want write allow only", rules[0])
	}
	if err := ConfirmUserRules(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"op"`) || !strings.Contains(string(data), `"write": "allow"`) {
		t.Fatalf("saved file was not rewritten: %s", data)
	}
}

// TestEffectiveRules checks the listing order and the source labels.
func TestEffectiveRules(t *testing.T) {
	f := newRulesFixture(t)
	if err := SaveUserRules([]UserRule{{ID: "user-a", Path: "~/a/**", Read: "allow"}}); err != nil {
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
