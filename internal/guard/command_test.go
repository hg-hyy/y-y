package guard

import (
	"os"
	"path/filepath"
	"testing"

	"yy/internal/yyhome"
)

// TestCommandRules checks adding, ordering, matching, switching, editing,
// removing and confirming command rules, and that the first match wins.
func TestCommandRules(t *testing.T) {
	guardFixture(t)
	if v, id, ok := DecideCommand("bash", `{"command":"git status"}`); ok {
		t.Fatalf("empty command rules matched %s %s", v, id)
	}
	if err := AddCommandRule("git status*", "allow", ""); err != nil {
		t.Fatal(err)
	}
	if err := AddCommandRule("git *", "ask", "git commands"); err != nil {
		t.Fatal(err)
	}
	rules, signed, err := CommandRules()
	if err != nil || !signed || len(rules) != 2 {
		t.Fatalf("after AddCommandRule: %+v signed=%v err=%v", rules, signed, err)
	}
	// New rules go to the top: the newer git * rule matches before git status*.
	if rules[0].Pattern != "git *" || rules[0].Verdict != "ask" || rules[1].Pattern != "git status*" {
		t.Fatalf("order after adds: %+v", rules)
	}
	if v, _, ok := DecideCommand("bash", `{"command":"git status -s"}`); !ok || v != "ask" {
		t.Fatalf("first match = %q ok=%v, want ask", v, ok)
	}
	// Moving the allow rule above the ask rule changes the first match.
	if err := MoveCommandRule(rules[1].ID, -1); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideCommand("bash", `{"command":"git status -s"}`); !ok || v != "allow" {
		t.Fatalf("after move = %q ok=%v, want allow", v, ok)
	}
	// A deny rule matches commands nested in a wrapper and refuses them.
	if err := AddCommandRule("rm -rf *", "deny", "no recursive delete"); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideCommand("bash", `{"command":"echo hi && rm -rf build"}`); !ok || v != "deny" {
		t.Fatalf("rm rule = %q ok=%v, want deny", v, ok)
	}
	if v, _, ok := DecideCommand("bash", `{"command":"powershell -Command \"rm -rf build\""}`); !ok || v != "deny" {
		t.Fatalf("nested rm rule = %q ok=%v, want deny", v, ok)
	}
	// A disabled rule is skipped; an unsigned file is not applied.
	rules, _, _ = CommandRules()
	if err := SetCommandRuleDisabled(rules[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideCommand("bash", `{"command":"rm -rf build"}`); ok {
		t.Fatalf("disabled rule still matched %q", v)
	}
	// Editing keeps the order and the disabled flag.
	rules, _, _ = CommandRules()
	edited := rules[0]
	edited.Verdict = "ask"
	edited.Pattern = "rm *"
	if err := UpdateCommandRule(edited); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = CommandRules()
	if rules[0].Pattern != "rm *" || rules[0].Verdict != "ask" || !rules[0].Disabled {
		t.Fatalf("after UpdateCommandRule: %+v", rules[0])
	}
	// Re-adding the same pattern updates it and moves it to the top.
	if err := AddCommandRule("rm *", "deny", ""); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = CommandRules()
	if len(rules) != 3 || rules[0].Pattern != "rm *" || rules[0].Disabled || rules[0].Verdict != "deny" {
		t.Fatalf("after re-add: %+v", rules)
	}
	// Unsigned file: shown but not applied; confirm signs it.
	dir, _ := yyhome.Dir()
	path := filepath.Join(dir, commandsFile)
	raw := []byte(`{"rules":[{"pattern":"curl *","verdict":"deny"}]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	list, signed, err := CommandRules()
	if err != nil || signed || len(list) != 1 || list[0].Pattern != "curl *" || list[0].ID == "" {
		t.Fatalf("unsigned file: %+v signed=%v err=%v", list, signed, err)
	}
	if _, _, ok := DecideCommand("bash", `{"command":"curl https://x"}`); ok {
		t.Fatal("an unsigned command_rules.json was applied")
	}
	if err := ConfirmCommandRules(); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideCommand("bash", `{"command":"curl https://x"}`); !ok || v != "deny" {
		t.Fatalf("after ConfirmCommandRules = %q ok=%v, want deny", v, ok)
	}
	// Removing and clearing.
	list, _, _ = CommandRules()
	if err := RemoveCommandRule(list[0].ID); err != nil {
		t.Fatal(err)
	}
	list, _, _ = CommandRules()
	if len(list) != 0 {
		t.Fatalf("after RemoveCommandRule: %+v", list)
	}
	if err := ClearCommandRules(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("ClearCommandRules left the file: %v", err)
	}
}
