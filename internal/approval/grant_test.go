package approval

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/tool/functool"
)

// TestArgsHashBindsToolAndArguments pins the binding key: the same tool and
// arguments hash the same however the JSON is formatted, while a different
// tool, a different argument value or malformed JSON hash differently.
func TestArgsHashBindsToolAndArguments(t *testing.T) {
	a := ArgsHash("bash", `{"command":"echo hi","timeout":5}`)
	b := ArgsHash("bash", `{ "timeout": 5, "command": "echo hi" }`)
	if a == "" || a != b {
		t.Fatalf("formatting changed the hash: %q vs %q", a, b)
	}
	if got := ArgsHash("bash", `{"command":"echo bye","timeout":5}`); got == a {
		t.Error("a different argument value hashed the same")
	}
	if got := ArgsHash("write_file", `{"command":"echo hi","timeout":5}`); got == a {
		t.Error("a different tool name hashed the same")
	}
	if got := ArgsHash("bash", `{"command":"echo hi","timeout":5} trailing`); got == a {
		t.Error("malformed JSON hashed like valid JSON")
	}
	if got := ArgsHash("bash", `not json`); got != ArgsHash("bash", `not json`) {
		t.Error("non-JSON arguments did not hash deterministically")
	}
}

// TestGrantsOneTimeApproval checks an approval runs the exact call once: the
// first Consume succeeds and the second is refused as used.
func TestGrantsOneTimeApproval(t *testing.T) {
	g := NewGrants()
	call := Call{CallID: "c1", Name: "bash", Arguments: `{"command":"echo hi"}`}
	g.Begin(call)
	if err := g.Consume(call); !errors.Is(err, ErrGrantPending) {
		t.Fatalf("Consume before the answer = %v, want pending", err)
	}
	if !g.Approve(call) {
		t.Fatal("Approve on a pending call returned false")
	}
	if err := g.Consume(call); err != nil {
		t.Fatalf("first Consume = %v, want nil", err)
	}
	if err := g.Consume(call); !errors.Is(err, ErrGrantUsed) {
		t.Fatalf("second Consume = %v, want used", err)
	}
	// A call that never went through the dialog has no entry and passes.
	if err := g.Consume(Call{CallID: "auto-1", Name: "bash", Arguments: `{"command":"ls"}`}); err != nil {
		t.Fatalf("auto call Consume = %v, want nil", err)
	}
}

// TestGrantsMismatchBurnsApproval checks an approval for one argument set
// does not run a call with different arguments, and the mismatch burns the
// entry so the approved call cannot be replayed after a probe.
func TestGrantsMismatchBurnsApproval(t *testing.T) {
	g := NewGrants()
	approved := Call{CallID: "c1", Name: "bash", Arguments: `{"command":"echo hi"}`}
	g.Begin(approved)
	if !g.Approve(approved) {
		t.Fatal("Approve returned false")
	}
	changed := Call{CallID: "c1", Name: "bash", Arguments: `{"command":"echo bye"}`}
	if err := g.Consume(changed); !errors.Is(err, ErrGrantMismatch) {
		t.Fatalf("Consume with changed arguments = %v, want mismatch", err)
	}
	if err := g.Consume(approved); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("Consume after a mismatch = %v, want the entry burned", err)
	}
	if g.Approve(changed) {
		t.Fatal("Approve accepted arguments the dialog never showed")
	}
}

// TestGrantsExpiry checks an approval is only valid for its window.
func TestGrantsExpiry(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	g := &Grants{entries: map[string]*grantEntry{}, now: func() time.Time { return now }}
	call := Call{CallID: "c1", Name: "fetch_url", Arguments: `{"url":"https://example.com"}`}
	g.Begin(call)
	if !g.Approve(call) {
		t.Fatal("Approve returned false")
	}
	now = now.Add(GrantTTL + time.Second)
	if err := g.Consume(call); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("Consume after the window = %v, want expired", err)
	}
	// The tombstone keeps reporting expired rather than letting the call
	// through as if it had never been surfaced.
	if err := g.Consume(call); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("second Consume after expiry = %v, want expired", err)
	}
}

// TestGrantsDeniedCallIsRefused checks a call the person did not allow is
// refused by the guard instead of looking like a call that needed no approval.
func TestGrantsDeniedCallIsRefused(t *testing.T) {
	g := NewGrants()
	call := Call{CallID: "c1", Name: "bash", Arguments: `{"command":"echo hi"}`}
	g.Begin(call)
	g.Release(call)
	if err := g.Consume(call); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("Consume of a denied call = %v, want denied", err)
	}
}

// TestGuardEnforcesApprovedGrant runs the guard middleware with grants on the
// context: an approval for one call does not run a call whose arguments
// changed, and the refusal reaches the model as the tool result.
func TestGuardEnforcesApprovedGrant(t *testing.T) {
	g := NewGrants()
	approved := Call{CallID: "c1", Name: "bash", Arguments: `{"command":"echo hi"}`}
	g.Begin(approved)
	if !g.Approve(approved) {
		t.Fatal("Approve returned false")
	}
	var refused []string
	hooks := Guard(GuardConfig{
		OnRuleRefusal: func(_ context.Context, _ Call, reason string) { refused = append(refused, reason) },
	}).Hooks()
	ran := false
	next := func(context.Context) (any, error) { ran = true; return "ran", nil }
	inv := &agent.FunctionInvocationContext{
		Function: functool.MustNew(functool.Config{Name: "bash", Description: "test"}, func(context.Context, struct{}) (string, error) {
			return "", nil
		}),
		CallID:    "c1",
		Arguments: `{"command":"echo bye"}`,
	}
	res, err := hooks.Function(next, WithGrants(context.Background(), g), inv)
	if err != nil {
		t.Fatalf("guard: %v", err)
	}
	if ran {
		t.Fatal("the tool ran on an approval given for different arguments")
	}
	text, _ := res.(string)
	if !strings.Contains(text, "approval refused") || !strings.Contains(text, ErrGrantMismatch.Error()) {
		t.Fatalf("refusal = %q, want the mismatch reason", text)
	}
	if len(refused) != 1 {
		t.Fatalf("rule refusals = %v, want one audit entry", refused)
	}
}

// TestBridgeBindsAnswersToCalls checks the bridge records a surfaced call
// before asking, approves it only on Allow, and releases it on any other
// answer.
func TestBridgeBindsAnswersToCalls(t *testing.T) {
	req := func() *message.ToolApprovalRequestContent {
		return &message.ToolApprovalRequestContent{
			RequestID: "req-1",
			ToolCall:  &message.FunctionCallContent{CallID: "c1", Name: "bash", Arguments: `{"command":"echo hi"}`},
		}
	}
	call := Call{CallID: "c1", Name: "bash", Arguments: `{"command":"echo hi"}`}

	allowed := NewGrants()
	allowBridge := &Bridge{
		Mode:   func() Mode { return AskAll },
		Ask:    func(context.Context, Call) Reply { return Reply{Answer: AnswerAllow, Scope: ScopeOnce} },
		Grants: allowed,
	}
	resp := allowBridge.Respond(context.Background(), req())
	if resp == nil || !resp.Approved {
		t.Fatalf("Allow response = %+v, want approved", resp)
	}
	if err := allowed.Consume(call); err != nil {
		t.Fatalf("approved call Consume = %v, want nil", err)
	}
	if err := allowed.Consume(call); !errors.Is(err, ErrGrantUsed) {
		t.Fatalf("replayed call Consume = %v, want used", err)
	}

	denied := NewGrants()
	denyBridge := &Bridge{
		Mode:   func() Mode { return AskAll },
		Ask:    func(context.Context, Call) Reply { return Reply{Answer: AnswerDeny} },
		Grants: denied,
	}
	resp = denyBridge.Respond(context.Background(), req())
	if resp == nil || resp.Approved {
		t.Fatalf("Deny response = %+v, want refused", resp)
	}
	if err := denied.Consume(call); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("denied call Consume = %v, want denied", err)
	}
}
