package app

import (
	"context"
	"strings"
	"sync"
	"testing"

	"yy/internal/mcp"
	"yy/internal/resilience"
)

// fakeCompTool is a compensating tool the test scripts: it records every
// call's arguments and answers with its name, or a failure when fail is set.
type fakeCompTool struct {
	name string
	fail string
	mu   sync.Mutex
	args []string
}

func (f *fakeCompTool) Call(_ context.Context, args string) (any, error) {
	f.mu.Lock()
	f.args = append(f.args, args)
	f.mu.Unlock()
	if f.fail != "" {
		return "Error: " + f.fail, nil
	}
	return f.name + " ok", nil
}

func (f *fakeCompTool) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.args...)
}

// TestCompensationRunsInReverseOnLaterFailure checks a declared compensating
// tool undoes earlier successful calls newest first when a later
// side-effecting call fails, rendering the arguments from the original call
// and leaving a harness note; the stack is cleared so a second failure does
// not undo again.
func TestCompensationRunsInReverseOnLaterFailure(t *testing.T) {
	cancel := &fakeCompTool{name: "cancel_order"}
	release := &fakeCompTool{name: "release_stock"}
	tools := map[string]compCaller{"cancel_order": cancel, "release_stock": release}
	a := &app{
		cfg: config{Compensations: map[string]compensationSpec{
			"create_order":  {Tool: "cancel_order", Args: `{"order_id":"{{id}}","note":"{{note}}"}`},
			"reserve_stock": {Tool: "release_stock"},
		}},
		compTool: func(name string) compCaller { return tools[name] },
	}
	ctx := withCompensations(context.Background(), newCompState())
	ok := func(context.Context) (any, error) { return "done", nil }
	fail := func(context.Context) (any, error) { return "Error: card declined", nil }

	if res := callThroughResilience(t, a, nil, ctx, "c1", "create_order", `{"id":42,"note":"rush \"now\""}`, ok); res != "done" {
		t.Fatalf("create_order = %v, want done", res)
	}
	if res := callThroughResilience(t, a, nil, ctx, "c2", "reserve_stock", `{"sku":"A1"}`, ok); res != "done" {
		t.Fatalf("reserve_stock = %v, want done", res)
	}
	res := callThroughResilience(t, a, nil, ctx, "c3", "charge_card", `{"amount":10}`, fail)
	text, _ := res.(string)
	if !strings.Contains(text, "rolled back earlier action(s) in reverse order with: release_stock, cancel_order") {
		t.Fatalf("failed call result = %q, want the rollback note", text)
	}
	if got := release.calls(); len(got) != 1 || got[0] != `{"sku":"A1"}` {
		t.Fatalf("release_stock args = %v, want the original arguments", got)
	}
	if got := cancel.calls(); len(got) != 1 || got[0] != `{"order_id":"42","note":"rush \"now\""}` {
		t.Fatalf("cancel_order args = %v, want the rendered template", got)
	}

	// A second failure has nothing left to undo.
	callThroughResilience(t, a, nil, ctx, "c4", "charge_card", `{"amount":11}`, fail)
	if got := len(release.calls()); got != 1 {
		t.Fatalf("release_stock called %d times after a second failure, want 1", got)
	}
	if got := len(cancel.calls()); got != 1 {
		t.Fatalf("cancel_order called %d times after a second failure, want 1", got)
	}
}

// TestCompensationOnlyDeclaredToolsAndReportsFailures checks a tool without
// a declared compensation is never undone, and a compensating tool that fails
// is named in the harness note.
func TestCompensationOnlyDeclaredToolsAndReportsFailures(t *testing.T) {
	undo := &fakeCompTool{name: "undo", fail: "boom"}
	tools := map[string]compCaller{"undo": undo}
	a := &app{
		cfg:      config{Compensations: map[string]compensationSpec{"create": {Tool: "undo"}}},
		compTool: func(name string) compCaller { return tools[name] },
	}
	ctx := withCompensations(context.Background(), newCompState())
	ok := func(context.Context) (any, error) { return "done", nil }
	fail := func(context.Context) (any, error) { return "Error: nope", nil }

	// An undeclared tool succeeding then failing: nothing to undo.
	callThroughResilience(t, a, nil, ctx, "u1", "other_tool", `{"x":1}`, ok)
	res := callThroughResilience(t, a, nil, ctx, "u2", "other_tool", `{"x":2}`, fail)
	if text, _ := res.(string); text != "Error: nope" {
		t.Fatalf("failed undeclared call = %q, want the plain failure", text)
	}
	if len(undo.calls()) != 0 {
		t.Fatalf("undo called %d times with no declaration, want 0", len(undo.calls()))
	}

	// A declared tool whose undo fails is named in the note.
	callThroughResilience(t, a, nil, ctx, "u3", "create", `{"id":7}`, ok)
	res = callThroughResilience(t, a, nil, ctx, "u4", "other_tool", `{"x":3}`, fail)
	text, _ := res.(string)
	if !strings.Contains(text, "compensation failed for: undo: Error: boom") {
		t.Fatalf("failed call result = %q, want the failed compensation named", text)
	}
	if got := undo.calls(); len(got) != 1 || got[0] != `{"id":7}` {
		t.Fatalf("undo args = %v, want the original arguments", got)
	}
}

// TestRenderCompensationArgs checks template rendering: empty template passes
// the original arguments, placeholders take top-level fields (strings
// JSON-escaped, numbers kept as written), and a missing field becomes empty.
func TestRenderCompensationArgs(t *testing.T) {
	cases := []struct {
		name, tmpl, orig, want string
	}{
		{"empty template", "", ` {"id":1} `, `{"id":1}`},
		{"empty everything", "", "", "{}"},
		{"fields", `{"id":"{{id}}","name":"{{name}}","ok":{{ok}},"big":{{big}}}`, `{"id":42,"name":"a\"b","ok":true,"big":9007199254740993}`, `{"id":"42","name":"a\"b","ok":true,"big":9007199254740993}`},
		{"missing field", `{"id":"{{id}}","gone":"{{nope}}"}`, `{"id":1}`, `{"id":"1","gone":""}`},
		{"object field", `{"meta":{{meta}}}`, `{"meta":{"a":1}}`, `{"meta":{"a":1}}`},
	}
	for _, c := range cases {
		if got := renderCompensationArgs(c.tmpl, c.orig); got != c.want {
			t.Errorf("%s: renderCompensationArgs = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestSideEffectCallCarriesIdempotencyKey checks the resilience middleware
// derives the idempotency key from the call id and puts it in the tool call's
// context: the same call id sends the same key on every attempt, and another
// call id sends another key.
func TestSideEffectCallCarriesIdempotencyKey(t *testing.T) {
	a := &app{}
	var keys []string
	next := func(ctx context.Context) (any, error) {
		keys = append(keys, mcp.IdempotencyKeyFrom(ctx))
		return "ok", nil
	}
	ctx := context.Background()
	callThroughResilience(t, a, nil, ctx, "call_abc", "create_order", `{"id":1}`, next)
	callThroughResilience(t, a, nil, ctx, "call_abc", "create_order", `{"id":1}`, next)
	callThroughResilience(t, a, nil, ctx, "call_other", "create_order", `{"id":2}`, next)
	want := resilience.IdempotencyKey("call_abc")
	if len(keys) != 3 || keys[0] != want || keys[1] != want {
		t.Fatalf("keys = %v, want the same key %q on both attempts of call_abc", keys, want)
	}
	if keys[2] == want || keys[2] == "" {
		t.Fatalf("key for call_other = %q, want a different non-empty key", keys[2])
	}
}

// TestLoadConfigReadsCompensations checks the signed config's compensations
// are loaded, trimmed and cleaned of entries without a compensating tool.
func TestLoadConfigReadsCompensations(t *testing.T) {
	isolateProfile(t)
	path := mustConfigPath(t)
	writeSignedConfig(t, path, `{
  "model": "m",
  "approval": "auto",
  "compensations": {
    " create_order ": {"tool": " cancel_order ", "args": " {\"id\":\"{{id}}\"} "},
    "broken": {"tool": "  "}
  }
}`)
	cfg := loadConfig()
	if len(cfg.Compensations) != 1 {
		t.Fatalf("compensations = %+v, want only create_order", cfg.Compensations)
	}
	spec, ok := cfg.Compensations["create_order"]
	if !ok || spec.Tool != "cancel_order" || spec.Args != `{"id":"{{id}}"}` {
		t.Fatalf("create_order spec = %+v (present %v), want trimmed tool and args", spec, ok)
	}
}
