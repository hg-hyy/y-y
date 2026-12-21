package orchestrator

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTaskContractValidation(t *testing.T) {
	good := Task{ID: "q1", Objective: "where is the loader?", OutputSchema: "research/report", Budget: Budget{ToolCalls: 5, MaxChars: 100, TimeoutMS: 1000}, Retries: 1}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid task refused: %v", err)
	}
	bad := []struct {
		name string
		task Task
		want string
	}{
		{"blank id", Task{ID: " ", Objective: "x"}, "task id is empty"},
		{"space in id", Task{ID: "a b", Objective: "x"}, "has whitespace"},
		{"blank objective", Task{ID: "a", Objective: "  "}, "no objective"},
		{"negative retries", Task{ID: "a", Objective: "x", Retries: -1}, "negative retries"},
		{"negative budget", Task{ID: "a", Objective: "x", Budget: Budget{ToolCalls: -1}}, "negative budget"},
		{"unknown schema", Task{ID: "a", Objective: "x", OutputSchema: "json"}, "unknown output schema"},
		{"self dependency", Task{ID: "a", Objective: "x", DependsOn: []string{"a"}}, "depends on itself"},
	}
	for _, tc := range bad {
		err := tc.task.Validate()
		if err == nil || !errors.Is(err, ErrContract) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want ErrContract containing %q", tc.name, err, tc.want)
		}
	}
}

func TestPlanValidationDAGAndLayers(t *testing.T) {
	plan := Plan{Name: "gather", Tasks: []Task{
		{ID: "q1", Objective: "one"},
		{ID: "q2", Objective: "two"},
		{ID: "verify", Objective: "check", DependsOn: []string{"q1", "q2"}},
		{ID: "summary", Objective: "sum", DependsOn: []string{"verify"}},
	}}
	if err := plan.Validate(); err != nil {
		t.Fatalf("valid plan refused: %v", err)
	}
	layers, err := plan.Layers()
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 3 || strings.Join(layers[0], ",") != "q1,q2" || strings.Join(layers[1], ",") != "verify" || strings.Join(layers[2], ",") != "summary" {
		t.Fatalf("layers = %v, want [[q1 q2] [verify] [summary]]", layers)
	}
	if ready := plan.Ready(map[string]bool{}); strings.Join(ready, ",") != "q1,q2" {
		t.Errorf("ready at start = %v, want q1,q2", ready)
	}
	if ready := plan.Ready(map[string]bool{"q1": true}); strings.Join(ready, ",") != "q2" {
		t.Errorf("ready with q1 done = %v, want q2 only (verify still waits for q2)", ready)
	}
	if ready := plan.Ready(map[string]bool{"q1": true, "q2": true}); strings.Join(ready, ",") != "verify" {
		t.Errorf("ready with both research tasks done = %v, want verify", ready)
	}

	dup := Plan{Name: "p", Tasks: []Task{{ID: "a", Objective: "x"}, {ID: "a", Objective: "y"}}}
	if err := dup.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate task id a") {
		t.Errorf("duplicate id: err = %v", err)
	}
	unknown := Plan{Name: "p", Tasks: []Task{{ID: "a", Objective: "x", DependsOn: []string{"nope"}}}}
	if err := unknown.Validate(); err == nil || !strings.Contains(err.Error(), "unknown task nope") {
		t.Errorf("unknown dep: err = %v", err)
	}
	cycle := Plan{Name: "p", Tasks: []Task{
		{ID: "a", Objective: "x", DependsOn: []string{"b"}},
		{ID: "b", Objective: "y", DependsOn: []string{"a"}},
	}}
	if err := cycle.Validate(); err == nil || !strings.Contains(err.Error(), "dependency cycle") {
		t.Errorf("cycle: err = %v", err)
	}
	noName := Plan{Tasks: []Task{{ID: "a", Objective: "x"}}}
	if err := noName.Validate(); err == nil || !strings.Contains(err.Error(), "no name") {
		t.Errorf("unnamed plan: err = %v", err)
	}
}

func TestFixedFlows(t *testing.T) {
	spec := ResearchSpec{ID: "q1", Objective: "where?", AllowedTools: []string{"read_file", "rg"}, Budget: Budget{ToolCalls: 10}}
	single := PlanSingle("turn-1", spec)
	if err := single.Validate(); err != nil {
		t.Fatalf("single flow invalid: %v", err)
	}
	if len(single.Tasks) != 1 || single.Tasks[0].Role != RoleResearcher || single.Tasks[0].OutputSchema != "research/report" || single.Tasks[0].Parent != "turn-1" {
		t.Errorf("single task = %+v", single.Tasks[0])
	}

	fan := PlanFanout("turn-1", []ResearchSpec{
		{ID: "q1", Objective: "one"},
		{ID: "q2", Objective: "two"},
		{ID: "q3", Objective: "three"},
	})
	if err := fan.Validate(); err != nil {
		t.Fatalf("fanout flow invalid: %v", err)
	}
	layers, _ := fan.Layers()
	if len(layers) != 1 || len(layers[0]) != 3 {
		t.Errorf("fanout layers = %v, want one layer of three independent tasks", layers)
	}

	gather := PlanGatherVerify("turn-1", []ResearchSpec{
		{ID: "q1", Objective: "one", Budget: Budget{ToolCalls: 8}},
		{ID: "q2", Objective: "two", Budget: Budget{ToolCalls: 8}},
	})
	if err := gather.Validate(); err != nil {
		t.Fatalf("gather-verify flow invalid: %v", err)
	}
	verify, ok := gather.Task("verify")
	if !ok {
		t.Fatal("gather-verify has no verify task")
	}
	if verify.Role != RoleVerifier || strings.Join(verify.DependsOn, ",") != "q1,q2" || verify.Budget.ToolCalls != 8 {
		t.Errorf("verify task = %+v, want verifier depending on q1 and q2", verify)
	}
	layers, _ = gather.Layers()
	if len(layers) != 2 || len(layers[1]) != 1 || layers[1][0] != "verify" {
		t.Errorf("gather layers = %v, want research layer then verify", layers)
	}
}

func TestStateMachineTransitions(t *testing.T) {
	allowed := [][2]State{
		{StateCreated, StateQueued},
		{StateQueued, StateAssigned},
		{StateAssigned, StateRunning},
		{StateRunning, StateWaitingApproval},
		{StateWaitingApproval, StateRunning},
		{StateRunning, StateWaitingTool},
		{StateWaitingTool, StateRunning},
		{StateRunning, StateRetrying},
		{StateRetrying, StateAssigned},
		{StateRunning, StateCompleted},
		{StateRunning, StateFailed},
		{StateRunning, StateCanceled},
		{StateCompleted, StateCompensating},
		{StateCompensating, StateCompensated},
		{StateCompensating, StateCompensationFailed},
	}
	for _, edge := range allowed {
		if !CanTransition(edge[0], edge[1]) {
			t.Errorf("%s -> %s should be allowed", edge[0], edge[1])
		}
	}
	refused := [][2]State{
		{StateCreated, StateRunning},
		{StateCreated, StateCompleted},
		{StateFailed, StateRunning},
		{StateCanceled, StateCompleted},
		{StateCompleted, StateRunning},
		{StateCompensated, StateRunning},
		{StateFailed, StateCompensating},
	}
	for _, edge := range refused {
		if CanTransition(edge[0], edge[1]) {
			t.Errorf("%s -> %s must be refused", edge[0], edge[1])
		}
	}
	if !StateCompleted.Terminal() || !StateFailed.Terminal() || !StateCompensated.Terminal() || StateRunning.Terminal() {
		t.Error("Terminal() is wrong for completed/failed/compensated/running")
	}

	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	plan := Plan{Name: "p", Tasks: []Task{{ID: "a", Objective: "x"}, {ID: "b", Objective: "y"}}}
	b, err := NewBoard(plan, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	e, _ := b.Get("a")
	if e.State != StateCreated || e.Version != 0 {
		t.Fatalf("new entry = %+v, want created at version 0", e)
	}
	if err := b.Transition("a", StateRunning, "skip"); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("created -> running: err = %v, want ErrInvalidTransition", err)
	}
	if err := b.Transition("a", StateQueued, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.Transition("a", StateAssigned, "worker-1"); err != nil {
		t.Fatal(err)
	}
	if err := b.Transition("a", StateRunning, ""); err != nil {
		t.Fatal(err)
	}
	e, _ = b.Get("a")
	if e.State != StateRunning || e.Version != 3 || e.StartedAt == "" || e.Worker != "" {
		t.Errorf("running entry = %+v, want version 3 with a start time", e)
	}
	if err := b.Transition("a", StateCompleted, ""); err != nil {
		t.Fatal(err)
	}
	e, _ = b.Get("a")
	if e.EndedAt == "" {
		t.Error("completed entry has no end time")
	}
	if len(b.Events()) != 4 {
		t.Errorf("events = %+v, want 4 transitions", b.Events())
	}
	if err := b.Transition("missing", StateQueued, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing task: err = %v", err)
	}

	// Optimistic update: the stale version is refused, the current one wins.
	if err := b.Update("b", 0, func(e *TaskEntry) error { e.Output = "first"; return nil }); err != nil {
		t.Fatalf("update at current version: %v", err)
	}
	if err := b.Update("b", 0, func(e *TaskEntry) error { e.Output = "stale"; return nil }); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("stale update: err = %v, want ErrVersionConflict", err)
	}
	if e, _ := b.Get("b"); e.Output != "first" || e.Version != 1 {
		t.Errorf("entry after updates = %+v, want first at version 1", e)
	}
	// A failed change must not bump the version.
	if err := b.Update("b", 1, func(e *TaskEntry) error { e.Output = "bad"; return errors.New("nope") }); err == nil {
		t.Error("update callback error was lost")
	}
	if e, _ := b.Get("b"); e.Output != "first" || e.Version != 1 {
		t.Errorf("entry after failed update = %+v, want unchanged", e)
	}
}

func TestBoardMessages(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	plan := Plan{Name: "p", Tasks: []Task{{ID: "q1", Objective: "x"}, {ID: "verify", Objective: "y", DependsOn: []string{"q1"}}}}
	b, err := NewBoard(plan, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	msg := func(id, from, to, typ string) Message {
		return Message{ID: id, From: from, To: to, Type: typ, SchemaVersion: CurrentSchemaVersion, CorrelationID: "trace-1"}
	}

	m1 := msg("m1", "q1", "verify", MsgNote)
	m1.PayloadRef = "report:q1"
	if ok, err := b.Post(m1); !ok || err != nil {
		t.Fatalf("post m1: ok=%v err=%v", ok, err)
	}
	// Same id again: deduped, no error, not stored twice (at-least-once safe).
	if ok, err := b.Post(m1); ok || err != nil {
		t.Errorf("duplicate post: ok=%v err=%v, want (false, nil)", ok, err)
	}
	if len(b.Messages()) != 1 {
		t.Errorf("messages = %d, want 1 after duplicate post", len(b.Messages()))
	}
	// A second message from the same sender keeps posting order.
	m2 := msg("m2", "q1", "verify", MsgNote)
	m2.PayloadRef = "second"
	if ok, err := b.Post(m2); !ok || err != nil {
		t.Fatalf("post m2: ok=%v err=%v", ok, err)
	}
	inbox := b.Inbox("verify")
	if len(inbox) != 2 || inbox[0].ID != "m1" || inbox[1].ID != "m2" {
		t.Fatalf("inbox = %+v, want m1 then m2", inbox)
	}
	if b.Inbox("q1") != nil {
		t.Errorf("q1 inbox = %+v, want empty", b.Inbox("q1"))
	}
	// Unacked messages are delivered again; ack removes them.
	if !b.Ack("m1") || b.Ack("m1") {
		t.Error("Ack should succeed once and fail the second time")
	}
	if got := b.Inbox("verify"); len(got) != 1 || got[0].ID != "m2" {
		t.Errorf("inbox after ack = %+v, want m2 only", got)
	}
	// A broadcast reaches every task.
	bc := msg("m3", "q1", "*", MsgNote)
	if ok, err := b.Post(bc); !ok || err != nil {
		t.Fatalf("post broadcast: ok=%v err=%v", ok, err)
	}
	if got := b.Inbox("q1"); len(got) != 1 || got[0].ID != "m3" {
		t.Errorf("q1 inbox after broadcast = %+v, want m3", got)
	}

	// Refusals are dead-lettered with their reason.
	cases := []struct {
		name string
		m    Message
		want error
	}{
		{"incomplete", Message{ID: "x", From: "q1", To: "verify", SchemaVersion: 1}, ErrMessageIncomplete},
		{"schema version", func() Message { m := msg("x1", "q1", "verify", MsgNote); m.SchemaVersion = 2; return m }(), ErrSchemaVersion},
		{"unknown type", msg("x2", "q1", "verify", "gossip"), ErrUnknownMessageType},
		{"loop", msg("x3", "q1", "q1", MsgNote), ErrMessageLoop},
		{"unknown recipient", msg("x4", "q1", "nobody", MsgNote), ErrUnknownRecipient},
		{"ttl too long", func() Message { m := msg("x5", "q1", "verify", MsgNote); m.TTLMS = MaxMessageTTLMS + 1; return m }(), ErrTTLTooLong},
		{"negative ttl", func() Message { m := msg("x6", "q1", "verify", MsgNote); m.TTLMS = -5; return m }(), ErrTTLTooLong},
		{"result without payload", msg("x7", "q1", "verify", MsgResult), ErrPayloadMissing},
		{"payload too long", func() Message {
			m := msg("x8", "q1", "verify", MsgNote)
			m.PayloadRef = strings.Repeat("a", MaxPayloadRefRunes+1)
			return m
		}(), ErrPayloadTooLong},
	}
	for _, tc := range cases {
		ok, err := b.Post(tc.m)
		if ok || !errors.Is(err, tc.want) {
			t.Errorf("%s: ok=%v err=%v, want (false, %v)", tc.name, ok, err, tc.want)
		}
	}
	// TTL: a message posted with a ttl is delivered before it expires and
	// gone afterwards.
	ttl := msg("ttl1", "q1", "verify", MsgNote)
	ttl.TTLMS = 1000
	if ok, err := b.Post(ttl); !ok || err != nil {
		t.Fatalf("post ttl: ok=%v err=%v", ok, err)
	}
	now = now.Add(2 * time.Second)
	if got := b.Inbox("verify"); len(got) != 2 { // m2 and ttl1; m3 was to q1
		t.Errorf("inbox after ttl expiry = %+v, want m2 only besides ttl1", got)
	}
	for _, m := range b.Inbox("verify") {
		if m.ID == "ttl1" {
			t.Error("expired message ttl1 is still delivered")
		}
	}
	expired := msg("ttl2", "q1", "verify", MsgNote)
	expired.TTLMS = 100
	expired.At = now.Add(-time.Second).UTC().Format(time.RFC3339Nano)
	if ok, err := b.Post(expired); ok || !errors.Is(err, ErrMessageExpired) {
		t.Errorf("already expired post: ok=%v err=%v, want ErrMessageExpired", ok, err)
	}
	if len(b.DeadLetters()) != len(cases)+1 {
		t.Errorf("dead letters = %d, want %d", len(b.DeadLetters()), len(cases)+1)
	}
}

func TestRoles(t *testing.T) {
	r, ok := RoleFor(RoleResearcher)
	if !ok || !r.ReadOnly || !r.Allows("read_file") || r.Allows("write_file") || r.Allows("bash") {
		t.Fatalf("researcher role = %+v", r)
	}
	v, ok := RoleFor(RoleVerifier)
	if !ok || v.Allows("memory_list") || !v.Allows("read_file") {
		t.Errorf("verifier role = %+v, want narrower than researcher", v)
	}
	s, ok := RoleFor(RoleSynthesizer)
	if !ok || len(s.Tools) != 0 {
		t.Errorf("synthesizer role = %+v, want no tools", s)
	}
	if _, ok := RoleFor("admin"); ok {
		t.Error("unknown role resolved")
	}
	if len(Roles()) != 3 {
		t.Errorf("Roles() = %d, want 3", len(Roles()))
	}

	// An override sets the model and can only narrow tools, never widen.
	over := r.WithOverride("cheap-model", []string{"read_file", "bash", "write_file", "rg"})
	if over.Model != "cheap-model" {
		t.Errorf("override model = %q", over.Model)
	}
	if strings.Join(over.Tools, ",") != "read_file,rg" {
		t.Errorf("override tools = %v, want read_file,rg (bash and write_file dropped)", over.Tools)
	}
	all := r.WithOverride("", []string{"bash"})
	if len(all.Tools) != 0 {
		t.Errorf("override with only foreign tools = %v, want empty (never widened)", all.Tools)
	}

	// A task whitelist narrows the role; empty means the role's own set.
	if got := AllowedTools(r, nil); len(got) != len(r.Tools) {
		t.Errorf("AllowedTools(nil) = %v, want the role tools", got)
	}
	if got := AllowedTools(r, []string{"rg", "write_file", "fetch_url"}); strings.Join(got, ",") != "rg,fetch_url" {
		t.Errorf("AllowedTools whitelist = %v, want rg,fetch_url", got)
	}
	if got := AllowedTools(s, []string{"read_file"}); len(got) != 0 {
		t.Errorf("synthesizer AllowedTools = %v, want none", got)
	}
}

func TestBoardConcurrentWriters(t *testing.T) {
	plan := Plan{Name: "p", Tasks: []Task{{ID: "a", Objective: "x"}}}
	b, err := NewBoard(plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = b.Post(Message{ID: "m" + string(rune('a'+i)), From: "a", To: "*", Type: MsgNote, SchemaVersion: CurrentSchemaVersion})
		}(i)
	}
	wg.Wait()
	if got := len(b.Messages()); got != 20 {
		t.Errorf("messages = %d, want 20 concurrent posts kept", got)
	}
	// Concurrent Get/Snapshot must not race with updates.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = b.Snapshot()
				_, _ = b.Get("a")
				_ = b.Inbox("a")
			}
		}()
	}
	wg.Wait()
}
