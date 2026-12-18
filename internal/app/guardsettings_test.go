package app

import (
	"os"
	"path/filepath"
	"testing"

	"yy/internal/guard"
	"yy/internal/yyhome"
)

// TestSecurityPageProgramBlacklist checks the program blacklist card of the
// security page: adding a program, switching it off and on, deleting it,
// clearing the list and confirming an unsigned file.
func TestSecurityPageProgramBlacklist(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if err := tt.Click("Sandbox & rules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Program blacklist") || !tt.HasText("No blocked programs yet.") {
		t.Fatalf("the program blacklist card is missing: %q", tt.Texts())
	}
	a.guard.program.Set("C:\\Windows\\System32\\curl.exe")
	tt.Frame()
	clickInSettings(t, tt, "Block program")
	tt.Frame()
	list, signed, err := guard.Programs()
	if err != nil || !signed || len(list) != 1 || list[0].Name != "curl" {
		t.Fatalf("after Block program: %+v signed=%v err=%v", list, signed, err)
	}
	if !tt.HasText("curl") {
		t.Fatalf("the blocked program is not listed: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Disable")
	list, _, _ = guard.Programs()
	if len(list) != 1 || !list[0].Disabled {
		t.Fatalf("Disable left %+v", list)
	}
	clickInSettings(t, tt, "Enable")
	list, _, _ = guard.Programs()
	if len(list) != 1 || list[0].Disabled {
		t.Fatalf("Enable left %+v", list)
	}
	clickInSettings(t, tt, "Delete")
	tt.Frame()
	list, _, _ = guard.Programs()
	if len(list) != 0 || !tt.HasText("No blocked programs yet.") {
		t.Fatalf("Delete left %+v, texts %q", list, tt.Texts())
	}
	// An unsigned file is flagged and can be confirmed.
	home, _ := yyhome.Dir()
	if err := os.WriteFile(filepath.Join(home, "program_blacklist.json"),
		[]byte(`{"programs":[{"name":"wget"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.guardChanged()
	tt.Frame()
	if !tt.HasText("changed outside yy") || !tt.HasText("Confirm blacklist") {
		t.Fatalf("an unsigned blacklist is not flagged: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Confirm blacklist")
	tt.Frame()
	if _, signed, _ := guard.Programs(); !signed {
		t.Fatal("Confirm blacklist did not sign the file")
	}
}

// TestSecurityPageCommandRules checks the command rules card of the security
// page: adding a rule, editing it, switching it off and on, deleting it and
// confirming an unsigned file.
func TestSecurityPageCommandRules(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if err := tt.Click("Sandbox & rules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Command rules") || !tt.HasText("No command rules yet.") {
		t.Fatalf("the command rules card is missing: %q", tt.Texts())
	}
	a.guard.command.Set("git status*")
	a.guard.cmdVerdict.Set("allow")
	tt.Frame()
	clickInSettings(t, tt, "Add command rule")
	tt.Frame()
	rules, signed, err := guard.CommandRules()
	if err != nil || !signed || len(rules) != 1 || rules[0].Pattern != "git status*" || rules[0].Verdict != "allow" {
		t.Fatalf("after Add command rule: %+v signed=%v err=%v", rules, signed, err)
	}
	if !tt.HasText("git status*") {
		t.Fatalf("the command rule is not listed: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Disable")
	rules, _, _ = guard.CommandRules()
	if len(rules) != 1 || !rules[0].Disabled {
		t.Fatalf("Disable left %+v", rules)
	}
	clickInSettings(t, tt, "Enable")
	rules, _, _ = guard.CommandRules()
	if len(rules) != 1 || rules[0].Disabled {
		t.Fatalf("Enable left %+v", rules)
	}
	// Editing changes the pattern and verdict in place.
	clickInSettings(t, tt, "Edit")
	tt.Frame()
	a.guard.command.Set("git *")
	a.guard.cmdVerdict.Set("ask")
	tt.Frame()
	clickInSettings(t, tt, "Save changes")
	tt.Frame()
	rules, _, _ = guard.CommandRules()
	if len(rules) != 1 || rules[0].Pattern != "git *" || rules[0].Verdict != "ask" {
		t.Fatalf("after Save changes: %+v", rules)
	}
	clickInSettings(t, tt, "Delete")
	tt.Frame()
	rules, _, _ = guard.CommandRules()
	if len(rules) != 0 || !tt.HasText("No command rules yet.") {
		t.Fatalf("Delete left %+v, texts %q", rules, tt.Texts())
	}
	// An unsigned file is flagged and can be confirmed.
	home, _ := yyhome.Dir()
	if err := os.WriteFile(filepath.Join(home, "command_rules.json"),
		[]byte(`{"rules":[{"pattern":"curl *","verdict":"deny"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.guardChanged()
	tt.Frame()
	if !tt.HasText("changed outside yy") || !tt.HasText("Confirm command rules") {
		t.Fatalf("an unsigned command rules file is not flagged: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Confirm command rules")
	tt.Frame()
	if _, signed, _ := guard.CommandRules(); !signed {
		t.Fatal("Confirm command rules did not sign the file")
	}
}

// TestSecurityPageNetworkRules checks the network rules card of the security
// page: adding a rule, editing it, switching it off and on, deleting it and
// confirming an unsigned file.
func TestSecurityPageNetworkRules(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	a.openSettingsOn(settingsSecurityTab)
	tt.Frame()
	if err := tt.Click("Sandbox & rules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Network rules") || !tt.HasText("No network rules yet.") {
		t.Fatalf("the network rules card is missing: %q", tt.Texts())
	}
	a.guard.host.Set("https://Example.com/path")
	a.guard.hostVerdict.Set("deny")
	tt.Frame()
	clickInSettings(t, tt, "Add network rule")
	tt.Frame()
	rules, signed, err := guard.NetworkRules()
	if err != nil || !signed || len(rules) != 1 || rules[0].Host != "example.com" || rules[0].Verdict != "deny" {
		t.Fatalf("after Add network rule: %+v signed=%v err=%v", rules, signed, err)
	}
	if !tt.HasText("example.com") {
		t.Fatalf("the network rule is not listed: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Disable")
	rules, _, _ = guard.NetworkRules()
	if len(rules) != 1 || !rules[0].Disabled {
		t.Fatalf("Disable left %+v", rules)
	}
	clickInSettings(t, tt, "Enable")
	rules, _, _ = guard.NetworkRules()
	if len(rules) != 1 || rules[0].Disabled {
		t.Fatalf("Enable left %+v", rules)
	}
	clickInSettings(t, tt, "Edit")
	tt.Frame()
	a.guard.host.Set("*.example.com")
	a.guard.hostVerdict.Set("ask")
	tt.Frame()
	clickInSettings(t, tt, "Save changes")
	tt.Frame()
	rules, _, _ = guard.NetworkRules()
	if len(rules) != 1 || rules[0].Host != "*.example.com" || rules[0].Verdict != "ask" {
		t.Fatalf("after Save changes: %+v", rules)
	}
	clickInSettings(t, tt, "Delete")
	tt.Frame()
	rules, _, _ = guard.NetworkRules()
	if len(rules) != 0 || !tt.HasText("No network rules yet.") {
		t.Fatalf("Delete left %+v, texts %q", rules, tt.Texts())
	}
	// An unsigned file is flagged and can be confirmed.
	home, _ := yyhome.Dir()
	if err := os.WriteFile(filepath.Join(home, "network_rules.json"),
		[]byte(`{"rules":[{"host":"blocked.test","verdict":"deny"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.guardChanged()
	tt.Frame()
	if !tt.HasText("changed outside yy") || !tt.HasText("Confirm network rules") {
		t.Fatalf("an unsigned network rules file is not flagged: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Confirm network rules")
	tt.Frame()
	if _, signed, _ := guard.NetworkRules(); !signed {
		t.Fatal("Confirm network rules did not sign the file")
	}
}
