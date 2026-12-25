package approval

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/tool/functool"
)

// TestConsumeApprovedReportsExplicitApproval pins the difference between a
// call the person explicitly approved in the dialog and one that never went
// through it: only an approved grant reports true, and every refused state
// reports false with its reason.
func TestConsumeApprovedReportsExplicitApproval(t *testing.T) {
	g := NewGrants()
	auto := Call{CallID: "auto-1", Name: "write_file", Arguments: `{"path":"a.txt","content":"x"}`}
	if explicit, err := g.ConsumeApproved(auto); explicit || err != nil {
		t.Fatalf("call without an entry = (%v, %v), want (false, nil)", explicit, err)
	}
	var nilGrants *Grants
	if explicit, err := nilGrants.ConsumeApproved(auto); explicit || err != nil {
		t.Fatalf("nil grants = (%v, %v), want (false, nil)", explicit, err)
	}

	approved := Call{CallID: "c1", Name: "write_file", Arguments: `{"path":"a.txt","content":"x"}`}
	g.Begin(approved)
	if explicit, err := g.ConsumeApproved(approved); explicit || !errors.Is(err, ErrGrantPending) {
		t.Fatalf("pending call = (%v, %v), want (false, pending)", explicit, err)
	}
	if !g.Approve(approved) {
		t.Fatal("Approve returned false")
	}
	if explicit, err := g.ConsumeApproved(approved); !explicit || err != nil {
		t.Fatalf("approved call = (%v, %v), want (true, nil)", explicit, err)
	}
	if explicit, err := g.ConsumeApproved(approved); explicit || !errors.Is(err, ErrGrantUsed) {
		t.Fatalf("replayed call = (%v, %v), want (false, used)", explicit, err)
	}

	denied := Call{CallID: "c2", Name: "write_file", Arguments: `{"path":"b.txt","content":"x"}`}
	g.Begin(denied)
	g.Release(denied)
	if explicit, err := g.ConsumeApproved(denied); explicit || !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("denied call = (%v, %v), want (false, denied)", explicit, err)
	}

	now := time.Unix(1_700_000_000, 0)
	clocked := &Grants{entries: map[string]*grantEntry{}, now: func() time.Time { return now }}
	expired := Call{CallID: "c3", Name: "write_file", Arguments: `{"path":"c.txt","content":"x"}`}
	clocked.Begin(expired)
	if !clocked.Approve(expired) {
		t.Fatal("Approve returned false")
	}
	now = now.Add(GrantTTL + time.Second)
	if explicit, err := clocked.ConsumeApproved(expired); explicit || !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("expired call = (%v, %v), want (false, expired)", explicit, err)
	}

	mismatched := Call{CallID: "c4", Name: "write_file", Arguments: `{"path":"d.txt","content":"x"}`}
	g.Begin(mismatched)
	if !g.Approve(mismatched) {
		t.Fatal("Approve returned false")
	}
	changed := Call{CallID: "c4", Name: "write_file", Arguments: `{"path":"d.txt","content":"y"}`}
	if explicit, err := g.ConsumeApproved(changed); explicit || !errors.Is(err, ErrGrantMismatch) {
		t.Fatalf("changed arguments = (%v, %v), want (false, mismatch)", explicit, err)
	}
}

// TestGuardInjectsPersonApproval checks the guard marks a call the person
// approved in the dialog on the context the tool runs with, and does not
// mark calls the mode or a rule allowed on its own.
func TestGuardInjectsPersonApproval(t *testing.T) {
	g := NewGrants()
	approved := Call{CallID: "c1", Name: "write_file", Arguments: `{"path":"a.txt","content":"x"}`}
	g.Begin(approved)
	if !g.Approve(approved) {
		t.Fatal("Approve returned false")
	}
	hooks := Guard(GuardConfig{}).Hooks()
	inv := func(id, args string) *agent.FunctionInvocationContext {
		return &agent.FunctionInvocationContext{
			Function: functool.MustNew(functool.Config{Name: "write_file", Description: "test"}, func(context.Context, struct{}) (string, error) {
				return "", nil
			}),
			CallID:    id,
			Arguments: args,
		}
	}
	run := func(id, args string) (ran, explicit bool) {
		next := func(ctx context.Context) (any, error) {
			return "ok", nil
		}
		observed := false
		nextObserved := func(ctx context.Context) (any, error) {
			ran = true
			observed = PersonApproved(ctx)
			return next(ctx)
		}
		if _, err := hooks.Function(nextObserved, WithGrants(context.Background(), g), inv(id, args)); err != nil {
			t.Fatalf("guard: %v", err)
		}
		return ran, observed
	}
	if ran, explicit := run("c1", `{"path":"a.txt","content":"x"}`); !ran || !explicit {
		t.Fatalf("dialog-approved call: ran=%v explicit=%v, want true,true", ran, explicit)
	}
	if ran, explicit := run("auto-1", `{"path":"b.txt","content":"x"}`); !ran || explicit {
		t.Fatalf("auto-allowed call: ran=%v explicit=%v, want true,false", ran, explicit)
	}
	// A call with a grant that is not approved never reaches the tool.
	denied := Call{CallID: "c2", Name: "write_file", Arguments: `{"path":"c.txt","content":"x"}`}
	g.Begin(denied)
	g.Release(denied)
	if ran, _ := run("c2", `{"path":"c.txt","content":"x"}`); ran {
		t.Fatal("a denied call ran")
	}
}

// TestPersonApprovalContext checks the marker defaults to false and follows
// the value set on the context.
func TestPersonApprovalContext(t *testing.T) {
	if PersonApproved(context.Background()) {
		t.Fatal("a bare context reported a person approval")
	}
	if !PersonApproved(WithPersonApproval(context.Background(), true)) {
		t.Fatal("WithPersonApproval(true) did not report true")
	}
	if PersonApproved(WithPersonApproval(context.Background(), false)) {
		t.Fatal("WithPersonApproval(false) reported true")
	}
}
