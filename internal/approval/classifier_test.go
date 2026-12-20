package approval

import (
	"context"
	"testing"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"
)

func ruleCtx(name, args string) *toolapproval.ToolAutoApprovalRuleContext {
	return &toolapproval.ToolAutoApprovalRuleContext{
		FunctionCall: &message.FunctionCallContent{CallID: "c1", Name: name, Arguments: args},
	}
}

func TestClassifierRule(t *testing.T) {
	calls := 0
	classify := func(_ context.Context, name, args string) bool {
		calls++
		return name == "bash" && args == `{"command":"echo hi"}`
	}
	t.Run("auto mode asks the classifier", func(t *testing.T) {
		calls = 0
		rule := ClassifierRule(func() Mode { return Auto }, classify)
		ok, err := rule(context.Background(), ruleCtx("bash", `{"command":"echo hi"}`))
		if err != nil || !ok || calls != 1 {
			t.Fatalf("approved=%v err=%v calls=%d, want true, nil, 1", ok, err, calls)
		}
		ok, err = rule(context.Background(), ruleCtx("bash", `{"command":"echo no"}`))
		if err != nil || ok || calls != 2 {
			t.Fatalf("approved=%v err=%v calls=%d, want false, nil, 2", ok, err, calls)
		}
	})
	t.Run("red lines are never classified", func(t *testing.T) {
		calls = 0
		rule := ClassifierRule(func() Mode { return Auto }, classify)
		ok, err := rule(context.Background(), ruleCtx("bash", `{"command":"rm -rf /"}`))
		if err != nil || ok || calls != 0 {
			t.Fatalf("red line: approved=%v err=%v calls=%d, want false, nil, 0", ok, err, calls)
		}
	})
	t.Run("always mode skips the classifier", func(t *testing.T) {
		calls = 0
		rule := ClassifierRule(func() Mode { return AskAll }, classify)
		ok, err := rule(context.Background(), ruleCtx("bash", `{"command":"echo hi"}`))
		if err != nil || ok || calls != 0 {
			t.Fatalf("always mode: approved=%v err=%v calls=%d, want false, nil, 0", ok, err, calls)
		}
	})
	t.Run("nil classifier fails closed", func(t *testing.T) {
		rule := ClassifierRule(func() Mode { return Auto }, nil)
		if ok, err := rule(context.Background(), ruleCtx("bash", `{"command":"echo hi"}`)); err != nil || ok {
			t.Fatalf("nil classifier approved=%v err=%v, want false, nil", ok, err)
		}
	})
}
