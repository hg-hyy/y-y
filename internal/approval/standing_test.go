package approval

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/sandbox"
)

func standingCall(name, args string) *toolapproval.ToolAutoApprovalRuleContext {
	return &toolapproval.ToolAutoApprovalRuleContext{
		FunctionCall: &message.FunctionCallContent{CallID: "c1", Name: name, Arguments: args},
	}
}

// TestStandingAllows checks a standing key survives a new session (the
// session allowed func says no), is ignored when the file is unsigned, and
// never approves a dangerous call or a tool that is never remembered.
func TestStandingAllows(t *testing.T) {
	newCapsFixture(t)
	if err := AddStanding("bash echo hi"); err != nil {
		t.Fatal(err)
	}
	keys, signed, err := StandingKeys()
	if err != nil || !signed || len(keys) != 1 || keys[0] != "bash echo hi" {
		t.Fatalf("standing keys = %v signed=%v err=%v", keys, signed, err)
	}
	// A fresh session has nothing remembered, yet the standing key allows.
	rule := ToolAllowedRule(func(name, args string) bool { return false })
	ok, err := rule(context.Background(), standingCall("bash", `{"command":"echo hi"}`))
	if err != nil || !ok {
		t.Fatalf("standing allow = %v, %v; want true", ok, err)
	}
	if ok, _ := rule(context.Background(), standingCall("bash", `{"command":"echo bye"}`)); ok {
		t.Fatal("a different command was allowed by the standing key")
	}
	// A red line or dangerous call is never allowed, even with a key saved.
	if err := SaveStanding([]string{"bash rm -rf /", "write_file c:/x"}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := rule(context.Background(), standingCall("bash", `{"command":"rm -rf /"}`)); ok {
		t.Fatal("a dangerous command was allowed by a standing key")
	}
	// A file key saved directly (as if edited in) still requires the path to
	// match the call's key.
	if ok, _ := rule(context.Background(), standingCall("write_file", `{"path":"c:/x","content":"x"}`)); !ok {
		t.Fatal("a standing file key did not allow the same path")
	}
	if ok, _ := rule(context.Background(), standingCall("write_file", `{"path":"c:/y","content":"x"}`)); ok {
		t.Fatal("a standing file key allowed another path")
	}
	// An unsigned file is ignored.
	path, err := StandingPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"keys":["bash ls"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, _ := rule(context.Background(), standingCall("bash", `{"command":"ls"}`)); ok {
		t.Fatal("an unsigned standing file was applied")
	}
	// Remove and clear work and sign the file again.
	if err := SaveStanding([]string{"bash a", "bash b"}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveStanding("bash a"); err != nil {
		t.Fatal(err)
	}
	keys, signed, _ = StandingKeys()
	if !signed || len(keys) != 1 || keys[0] != "bash b" {
		t.Fatalf("after remove: keys=%v signed=%v", keys, signed)
	}
	if err := ClearStanding(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("ClearStanding left standing_rules.json")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "standing_rules.json.sig")); err == nil {
		t.Fatal("ClearStanding left the signature")
	}
}

// TestStandingIgnoresUnsignedAdd checks AddStanding refuses to overwrite a
// file a shell wrote.
func TestStandingIgnoresUnsignedAdd(t *testing.T) {
	newCapsFixture(t)
	path, err := StandingPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"keys":["bash ls"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AddStanding("bash pwd"); err == nil {
		t.Fatal("AddStanding over an unsigned file was allowed")
	}
	// The file still holds what the shell wrote.
	data, err := os.ReadFile(path)
	if err != nil || string(data) != `{"keys":["bash ls"]}` {
		t.Fatalf("file changed: %q (%v)", data, err)
	}
}

// TestPathRuleAndAlwaysAllow checks the dialog's always-allow decision: file
// tools offer a path rule, dangerous calls and tools without keys do not.
func TestPathRuleAndAlwaysAllow(t *testing.T) {
	op, p, ok := PathRule("write_file", `{"path":"notes/a.txt"}`, "/work")
	if !ok || op != sandbox.OpWrite || !filepath.IsAbs(p) {
		t.Fatalf("PathRule(write_file) = %v %q %v", op, p, ok)
	}
	if op, _, ok := PathRule("read_file", `{"path":"a.txt"}`, "/work"); !ok || op != sandbox.OpRead {
		t.Errorf("PathRule(read_file) = %v %v", op, ok)
	}
	if _, _, ok := PathRule("bash", `{"command":"echo hi"}`, "/work"); ok {
		t.Error("bash got a path rule")
	}
	if _, _, ok := PathRule("ssh_file", `{"path":"a.txt"}`, "/work"); ok {
		t.Error("ssh_file got a path rule")
	}
	if !CanAlwaysAllow("write_file", `{"path":"a.txt"}`, "/work") {
		t.Error("write_file should offer always allow")
	}
	if !CanAlwaysAllow("bash", `{"command":"echo hi"}`, "/work") {
		t.Error("bash should offer always allow")
	}
	for _, tc := range []struct{ name, args string }{
		{"bash", `{"command":"rm -rf /"}`},
		{"run_script", `{"script":"print(1)"}`},
		{"ssh_file", `{"op":"read","path":"a.txt"}`},
		{"desktop_mouse", `{"action":"click","x":1,"y":2}`},
		{"mcp__srv__tool", `{}`},
	} {
		if CanAlwaysAllow(tc.name, tc.args, "/work") {
			t.Errorf("CanAlwaysAllow(%s) = true, want false", tc.name)
		}
	}
}
