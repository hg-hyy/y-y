package guard

import (
	"os"
	"path/filepath"
	"testing"

	"yy/internal/yyhome"
)

// TestNetworkRules checks adding, ordering, host matching, switching, editing,
// removing and confirming network rules, and that the first match wins.
func TestNetworkRules(t *testing.T) {
	guardFixture(t)
	if v, id, ok := DecideNetwork("fetch_url", `{"url":"https://example.com/x"}`); ok {
		t.Fatalf("empty network rules matched %s %s", v, id)
	}
	if err := AddNetworkRule("*.example.com", "deny", "no subdomains"); err != nil {
		t.Fatal(err)
	}
	if err := AddNetworkRule("https://Example.com/path", "allow", ""); err != nil {
		t.Fatal(err)
	}
	rules, signed, err := NetworkRules()
	if err != nil || !signed || len(rules) != 2 {
		t.Fatalf("after AddNetworkRule: %+v signed=%v err=%v", rules, signed, err)
	}
	// The pasted address folds to its host and goes to the top.
	if rules[0].Host != "example.com" || rules[0].Verdict != "allow" || rules[1].Host != "*.example.com" {
		t.Fatalf("after adds: %+v", rules)
	}
	// The apex matches the exact rule first; a subdomain matches the glob.
	if v, _, ok := DecideNetwork("fetch_url", `{"url":"https://example.com/x"}`); !ok || v != "allow" {
		t.Fatalf("apex = %q ok=%v, want allow", v, ok)
	}
	if v, _, ok := DecideNetwork("browser_open", `{"url":"https://a.example.com/x"}`); !ok || v != "deny" {
		t.Fatalf("subdomain = %q ok=%v, want deny", v, ok)
	}
	// A shell command's URL is judged too.
	if v, _, ok := DecideNetwork("bash", `{"command":"curl https://a.example.com/x"}`); !ok || v != "deny" {
		t.Fatalf("bash curl = %q ok=%v, want deny", v, ok)
	}
	if _, _, ok := DecideNetwork("read_file", `{"path":"https://example.com"}`); ok {
		t.Fatal("a non-network tool matched a network rule")
	}
	// Moving changes the first match: a more specific allow rule added on
	// top wins, and moving the glob deny rule above it flips the result.
	if err := AddNetworkRule("a.example.com", "allow", ""); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideNetwork("fetch_url", `{"url":"https://a.example.com/x"}`); !ok || v != "allow" {
		t.Fatalf("specific allow = %q ok=%v, want allow", v, ok)
	}
	rules, _, _ = NetworkRules()
	if err := MoveNetworkRule(rules[2].ID, -2); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideNetwork("fetch_url", `{"url":"https://a.example.com/x"}`); !ok || v != "deny" {
		t.Fatalf("after move = %q ok=%v, want deny", v, ok)
	}
	// Disabling and editing keep order and the disabled flag.
	rules, _, _ = NetworkRules()
	if err := SetNetworkRuleDisabled(rules[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := DecideNetwork("fetch_url", `{"url":"https://a.example.com/x"}`); !ok {
		t.Fatal("the second rule should still match after disabling the first")
	}
	rules, _, _ = NetworkRules()
	edited := rules[0]
	edited.Verdict = "ask"
	edited.Host = "*.evil.com"
	if err := UpdateNetworkRule(edited); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = NetworkRules()
	if rules[0].Host != "*.evil.com" || rules[0].Verdict != "ask" || !rules[0].Disabled {
		t.Fatalf("after UpdateNetworkRule: %+v", rules[0])
	}
	// Re-adding the same host updates it and moves it to the top.
	if err := AddNetworkRule("*.evil.com", "deny", ""); err != nil {
		t.Fatal(err)
	}
	rules, _, _ = NetworkRules()
	if len(rules) != 3 || rules[0].Host != "*.evil.com" || rules[0].Disabled || rules[0].Verdict != "deny" {
		t.Fatalf("after re-add: %+v", rules)
	}
	// Unsigned file: shown but not applied; confirm signs it.
	dir, _ := yyhome.Dir()
	path := filepath.Join(dir, networksFile)
	raw := []byte(`{"rules":[{"host":"blocked.test","verdict":"deny"}]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	list, signed, err := NetworkRules()
	if err != nil || signed || len(list) != 1 || list[0].Host != "blocked.test" || list[0].ID == "" {
		t.Fatalf("unsigned file: %+v signed=%v err=%v", list, signed, err)
	}
	if _, _, ok := DecideNetwork("fetch_url", `{"url":"https://blocked.test/x"}`); ok {
		t.Fatal("an unsigned network_rules.json was applied")
	}
	if err := ConfirmNetworkRules(); err != nil {
		t.Fatal(err)
	}
	if v, _, ok := DecideNetwork("fetch_url", `{"url":"https://blocked.test/x"}`); !ok || v != "deny" {
		t.Fatalf("after ConfirmNetworkRules = %q ok=%v, want deny", v, ok)
	}
	// Removing and clearing.
	list, _, _ = NetworkRules()
	if err := RemoveNetworkRule(list[0].ID); err != nil {
		t.Fatal(err)
	}
	list, _, _ = NetworkRules()
	if len(list) != 0 {
		t.Fatalf("after RemoveNetworkRule: %+v", list)
	}
	if err := ClearNetworkRules(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("ClearNetworkRules left the file: %v", err)
	}
}
