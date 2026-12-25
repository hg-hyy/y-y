package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/sandbox"
)

// standingCallContext is one function call for the approval rule.
func standingCallContext(name, args string) *toolapproval.ToolAutoApprovalRuleContext {
	return &toolapproval.ToolAutoApprovalRuleContext{
		FunctionCall: &message.FunctionCallContent{CallID: "c1", Name: name, Arguments: args},
	}
}

// recentAudit is the newest audit entries.
func recentAudit() []audit.Entry { return audit.Recent(100) }

var _ = context.Background

// TestAlwaysAllowAddsPathRule checks the always-allow button on a file call:
// it allows the write, adds a signed user rule for that path, and the rule
// then decides the same call in later sessions without the dialog.
func TestAlwaysAllowAddsPathRule(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hi"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "write a.txt")
	waitDialog(t, tt, a)
	if _, ok := tt.Find("More approval options"); !ok {
		t.Fatalf("the dialog has no options menu for the always-allow choice: %q", tt.Texts())
	}
	if err := tt.Click("More approval options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Always allow calls like this") {
		t.Fatalf("the options menu lacks the always-allow item: %q", tt.Texts())
	}
	if !tt.HasText("Adds a path rule for writing") || !tt.HasText("in Settings > Security.") {
		t.Fatalf("the dialog does not say a path rule is added: %q", tt.Texts())
	}
	if err := tt.Click("Always allow calls like this"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatalf("the always-allowed write did not create a.txt: %v", err)
	}
	if joined := strings.Join(fm.lastToolResults(), "\n"); strings.Contains(joined, approval.ReasonDenied) {
		t.Fatalf("the call was denied: %q", joined)
	}
	rules, signed, err := sandbox.UserRules()
	if err != nil || !signed {
		t.Fatalf("user rules = %+v signed=%v err=%v", rules, signed, err)
	}
	found := false
	for _, r := range rules {
		if r.Write == "allow" && strings.HasSuffix(strings.ToLower(r.Path), "a.txt") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no write allow rule for a.txt in %+v", rules)
	}
	ws := sandbox.WorkspaceInfo{Root: dir, Mode: sandbox.WorkspaceWrite}
	if d := approval.DecideCall(approval.AskAll, "write_file", string(args), ws); d.Verdict != approval.Allow {
		t.Fatalf("DecideCall after always allow = %v (%s), want allow", d.Verdict, d.Reason)
	}
	if !hasAudit("rule", "always", "path rule") {
		t.Fatalf("no audit record of the always allow: %+v", recentAudit())
	}
}

// TestAlwaysAllowAddsStandingKey checks the always-allow button on a bash
// call saves the call-level key to standing_rules.json, and a fresh approval
// rule then allows that exact command line without the session map.
func TestAlwaysAllowAddsStandingKey(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "run echo")
	waitDialog(t, tt, a)
	if err := tt.Click("More approval options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Keeps this exact call allowed in later sessions: bash echo hi") {
		t.Fatalf("the dialog does not describe the standing allow: %q", tt.Texts())
	}
	if err := tt.Click("Always allow calls like this"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, "hi") {
		t.Fatalf("the always-allowed command did not run: %q", joined)
	}
	keys, signed, err := approval.StandingKeys()
	if err != nil || !signed {
		t.Fatalf("standing keys=%v signed=%v err=%v", keys, signed, err)
	}
	if len(keys) != 1 || keys[0] != "bash echo hi" {
		t.Fatalf("standing keys = %v, want [bash echo hi]", keys)
	}
	rule := approval.ToolAllowedRule(func(name, args string) bool { return false })
	if ok, _ := rule(context.Background(), standingCallContext("bash", string(args))); !ok {
		t.Fatal("a fresh session was not allowed by the standing key")
	}
	if !hasAudit("rule", "always", "standing bash echo hi") {
		t.Fatalf("no audit record of the standing allow: %+v", recentAudit())
	}
}

// TestSecurityPageRulesSection checks the sandbox rules section of the
// security page: adding, checking, listing and deleting rules, the effective
// rules list, and the standing allows list.
func TestSecurityPageRulesSection(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if !tt.HasText("Standing allows") {
		t.Fatalf("the security approval group has no standing allows card: %q", tt.Texts())
	}
	if err := tt.Click("Sandbox"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Sandbox rules") {
		t.Fatalf("the security sandbox group has no sandbox rules card: %q", tt.Texts())
	}
	if !tt.HasText("No rules of your own yet.") {
		t.Fatalf("the empty rules state is missing: %q", tt.Texts())
	}
	a.rules.path.Set(filepath.ToSlash(filepath.Join(dir, "data")) + "/**")
	a.rules.read.Set("allow")
	a.rules.write.Set("allow")
	a.rules.del.Set("ask")
	tt.Frame()
	clickInSettings(t, tt, "Add rule")
	tt.Frame()
	rules, signed, err := sandbox.UserRules()
	if err != nil || !signed || len(rules) != 1 {
		t.Fatalf("after Add rule: rules=%+v signed=%v err=%v", rules, signed, err)
	}
	if rules[0].Read != "allow" || rules[0].Write != "allow" || rules[0].Delete != "ask" {
		t.Fatalf("the added rule does not hold its three actions: %+v", rules[0])
	}
	if !tt.HasText("write allow") || !tt.HasText("data/**") {
		t.Fatalf("the added rule is not listed: %q", tt.Texts())
	}
	// A single rule still shows both move buttons; moving past the end does nothing.
	texts := tt.Texts()
	if !slices.Contains(texts, "Up") || !slices.Contains(texts, "Down") {
		t.Fatalf("a rule card is missing Up/Down: %q", texts)
	}
	clickInSettings(t, tt, "Up")
	clickInSettings(t, tt, "Down")
	// Check path runs the rule table for the mode on show.
	a.rules.path.Set(filepath.Join(dir, "data", "a.txt"))
	tt.Frame()
	if err := tt.Click("Check path"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.rules.check.Peek(); !strings.Contains(got, "allow") || !strings.Contains(got, rules[0].ID) {
		t.Fatalf("Check path = %q, want allow by %s", got, rules[0].ID)
	}
	// Edit loads the rule into the form and Save changes stores it.
	ruleID := rules[0].ID
	clickInSettings(t, tt, "Edit")
	if a.rules.edit.Peek() != rules[0].ID || a.rules.path.Peek() != rules[0].Path {
		t.Fatalf("Edit did not fill the form: edit=%q path=%q", a.rules.edit.Peek(), a.rules.path.Peek())
	}
	a.rules.write.Set("ask")
	tt.Frame()
	clickInSettings(t, tt, "Save changes")
	rules, _, _ = sandbox.UserRules()
	if len(rules) != 1 || rules[0].Write != "ask" || rules[0].ID != ruleID {
		t.Fatalf("Save changes left rules=%+v", rules)
	}
	// Disable keeps the rule in the file but drops it from the rule table.
	clickInSettings(t, tt, "Disable")
	rules, _, _ = sandbox.UserRules()
	if len(rules) != 1 || !rules[0].Disabled {
		t.Fatalf("Disable left rules=%+v", rules)
	}
	for _, r := range sandbox.EffectiveRules(dir) {
		if r.ID == rules[0].ID {
			t.Fatalf("a disabled rule is still effective: %+v", r)
		}
	}
	clickInSettings(t, tt, "Enable")
	rules, _, _ = sandbox.UserRules()
	if len(rules) != 1 || rules[0].Disabled {
		t.Fatalf("Enable left rules=%+v", rules)
	}
	// System rules fold open onto the built-in layers; the person's rule is
	// not among them.
	for _, r := range sandbox.SystemRules(dir) {
		if r.ID == ruleID {
			t.Fatalf("a custom rule is listed as a system rule: %+v", r)
		}
	}
	clickInSettings(t, tt, "System rules")
	tt.Frame()
	if !tt.HasText("[floor]") || !tt.HasText("floor-ssh-key") {
		t.Fatalf("the system rules list is missing: %q", tt.Texts())
	}
	clickInSettings(t, tt, "System rules")
	// A standing key is listed on the approval group and can be removed.
	if err := approval.AddStanding("bash echo hi"); err != nil {
		t.Fatal(err)
	}
	a.rulesChanged()
	if err := tt.Click("Approval"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("bash echo hi") {
		t.Fatalf("the standing allow is not listed: %q", tt.Texts())
	}
	if err := tt.Click("Sandbox"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// A new rule goes to the top; Down moves it below the next one.
	if err := sandbox.AddUserRule(sandbox.UserRule{Path: "~/second/**", Read: "allow", Write: "allow", Delete: "allow"}); err != nil {
		t.Fatal(err)
	}
	a.rulesChanged()
	tt.Frame()
	rules, _, _ = sandbox.UserRules()
	if len(rules) != 2 || rules[0].Path != "~/second/**" {
		t.Fatalf("a new rule did not go to the top: %+v", rules)
	}
	clickInSettings(t, tt, "Down")
	rules, _, _ = sandbox.UserRules()
	if len(rules) != 2 || rules[0].ID != ruleID {
		t.Fatalf("Down did not move the rule below: %+v", rules)
	}
	if err := sandbox.RemoveUserRule(rules[1].ID); err != nil {
		t.Fatal(err)
	}
	a.rulesChanged()
	tt.Frame()
	// Delete the user rule from the page.
	clickInSettings(t, tt, "Delete")
	tt.Frame()
	rules, _, _ = sandbox.UserRules()
	if len(rules) != 0 {
		t.Fatalf("Delete left rules: %+v", rules)
	}
	if !tt.HasText("No rules of your own yet.") {
		t.Fatalf("the empty rules state did not come back: %q", tt.Texts())
	}
	// An unsigned rules file is shown as ignored and can be confirmed.
	path, err := sandbox.UserRulesPath()
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"rules":[{"id":"user-ext","path":"~/notes/**","op":"read","verdict":"allow"}]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	a.rulesChanged()
	tt.Frame()
	if !tt.HasText("changed outside yy") || !tt.HasText("Confirm rules") {
		t.Fatalf("an unsigned rules file is not flagged: %q", tt.Texts())
	}
	if err := tt.Click("Confirm rules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, signed, _ := sandbox.UserRules(); !signed {
		t.Fatal("Confirm rules did not sign the file")
	}
	if !tt.HasText("user-ext") {
		t.Fatalf("the confirmed rule is not listed: %q", tt.Texts())
	}
}
