package approval

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/guard"
)

// TestWebCmdletGuardAndRules checks end to end that PowerShell web cmdlet
// aliases and scheme-less targets cannot bypass either the all-mode plain
// http refusal or configured network deny rules at the Guard middleware.
func TestWebCmdletGuardAndRules(t *testing.T) {
	_ = newCapsFixture(t)
	if err := guard.AddNetworkRule("192.0.2.77", "deny", "blocked test ip"); err != nil {
		t.Fatal(err)
	}
	if err := guard.AddNetworkRule("denied.example", "deny", "blocked test domain"); err != nil {
		t.Fatal(err)
	}

	hooks := Guard(GuardConfig{}).Hooks()
	runGuard := func(tool, command string) (ran bool, res any) {
		args, _ := json.Marshal(map[string]string{"command": command})
		inv := &agent.FunctionInvocationContext{
			Function: functool.MustNew(functool.Config{
				Name: tool, Description: "test",
			}, func(context.Context, struct{}) (string, error) { return "", nil }),
			CallID:    "w1",
			Arguments: string(args),
		}
		next := func(ctx context.Context) (any, error) {
			ran = true
			return "EXECUTED", nil
		}
		out, err := hooks.Function(next, context.Background(), inv)
		if err != nil {
			t.Fatalf("guard error: %v", err)
		}
		return ran, out
	}

	blocked := []string{
		`iwr http://192.0.2.77/x`,
		`irm http://192.0.2.77/x`,
		`iwr denied.example/x`,
		`iwr 192.0.2.77:8080/x`,
		`irm 192.0.2.77:8080/x`,
		`Invoke-WebRequest 192.0.2.77:8080/x`,
		`Invoke-WebRequest denied.example/x`,
		`Invoke-WebRequest -Uri 192.0.2.77:8080/x`,
		`Invoke-RestMethod 192.0.2.77:8080/x`,
		`Invoke-WebRequest https://denied.example/x`,
		`iwr https://denied.example/x`,
	}
	for _, cmd := range blocked {
		for _, tool := range []string{"bash", "bash_async"} {
			ran, res := runGuard(tool, cmd)
			if ran {
				t.Errorf("Guard executed blocked command in unsafe-equivalent bare ctx (%s): %s (result %v)", tool, cmd, res)
			}
		}
		// Mode decisions for network-rule targets: https + deny rule must be
		// Deny in every mode, and bare plain http is refused by PlaintextHTTP.
	}

	// https to a deny-listed host must be refused by Decide in every mode.
	httpsDenied, _ := json.Marshal(map[string]string{"command": `iwr https://denied.example/x`})
	for _, m := range Modes {
		if d := m.Decide("bash", string(httpsDenied)); d.Verdict != Deny {
			t.Errorf("mode %v iwr https deny host verdict = %v (%s), want Deny", m, d.Verdict, d.Reason)
		}
	}

	// Legitimate https calls with options and switches must still run.
	for _, cmd := range []string{
		`iwr https://example.com -TimeoutSec 5 -Method POST -Body ok`,
		`Invoke-WebRequest https://example.com -UseBasicParsing -OutFile out.html`,
		`iwr http://127.0.0.1:8080/health`,
	} {
		if ran, _ := runGuard("bash", cmd); !ran {
			t.Errorf("Guard wrongly blocked legitimate command: %s", cmd)
		}
	}
}
