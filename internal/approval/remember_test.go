package approval

import (
	"context"
	"testing"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/guard"
)

// TestRememberableRules checks "remember this tool for this session" applies
// to fixed tools but never to dynamic execution surfaces: MCP tools, skill
// scripts, browser_eval and the installers ask every time.
func TestRememberableRules(t *testing.T) {
	yes := []string{"bash", "write_file", "fetch_url", "browser_open", "ssh"}
	no := []string{"", "mcp__srv__tool", "run_skill_script", "browser_eval", "skill_install", "mcp_add",
		"request_tools", "research", "fanout", "library_add", "library_index",
		"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard",
		"desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs"}
	for _, name := range yes {
		if !Rememberable(name) {
			t.Errorf("Rememberable(%q) = false, want true", name)
		}
	}
	for _, name := range no {
		if Rememberable(name) {
			t.Errorf("Rememberable(%q) = true, want false", name)
		}
	}
}

// TestResearchNeverRemembered pins the G1 fix: research is a network-capable
// subagent, so it must have no remember key and must never be offered
// "always allow" (the dialog derives both from RememberKey/CanAlwaysAllow).
func TestResearchNeverRemembered(t *testing.T) {
	if Rememberable("research") {
		t.Fatal(`Rememberable("research") = true, want false`)
	}
	args := `{"question":"latest Go release notes"}`
	if key := RememberKey("research", args); key != "" {
		t.Errorf("RememberKey(research) = %q, want empty", key)
	}
	if CanAlwaysAllow("research", args, "/work") {
		t.Error("CanAlwaysAllow(research) = true, want false")
	}
	// Case/space variants must not slip past the lowercase switch.
	for _, name := range []string{"Research", " RESEARCH "} {
		if Rememberable(name) {
			t.Errorf("Rememberable(%q) = true, want false", name)
		}
	}
}

// TestToolAllowedRuleSkipsDynamicTools checks a remembered name cannot
// auto-approve a dynamic tool even if the map says so, and that a dangerous
// call is never approved by a remembered key.
func TestToolAllowedRuleSkipsDynamicTools(t *testing.T) {
	rule := ToolAllowedRule(func(name, args string) bool { return true })
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		args string
		want bool
	}{
		{"bash", `{"command":"ls -la"}`, true},
		{"bash", `{"command":"rm -rf /"}`, false},
		{"write_file", `{"path":"a.txt","content":"hi"}`, true},
		{"write_file", `{}`, false},
		{"mcp__srv__tool", `{}`, false},
		{"run_skill_script", `{"scriptName":"x"}`, false},
		{"run_script", `{"script":"return 1"}`, false},
		{"browser_eval", `{"script":"1"}`, false},
		{"skill_install", `{"name":"x"}`, false},
		{"mcp_add", `{"name":"x"}`, false},
		{"desktop_mouse", `{}`, false},
		{"desktop_keyboard", `{}`, false},
	} {
		c := &toolapproval.ToolAutoApprovalRuleContext{
			FunctionCall: &message.FunctionCallContent{CallID: "1", Name: tc.name, Arguments: tc.args},
		}
		got, err := rule(ctx, c)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("rule(%q, %s) = %v, want %v", tc.name, tc.args, got, tc.want)
		}
	}
}

// TestRememberedKeyDoesNotSkipAskRule checks a remembered or standing key
// does not auto-approve a call the person's command rule asks about.
func TestRememberedKeyDoesNotSkipAskRule(t *testing.T) {
	newCapsFixture(t)
	if err := guard.SaveCommandRules([]guard.CommandRule{{Pattern: "echo *", Verdict: "ask"}}); err != nil {
		t.Fatal(err)
	}
	rule := ToolAllowedRule(func(name, args string) bool { return true })
	ok, err := rule(context.Background(), standingCall("bash", `{"command":"echo hi"}`))
	if err != nil || ok {
		t.Fatalf("remembered key skipped an ask command rule: ok=%v err=%v", ok, err)
	}
}
