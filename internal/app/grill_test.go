package app

import (
	"strings"
	"testing"
	"time"
)

// TestGrillModeIsReadOnlyUntilTurnedOff checks /grill-me on mounts only read
// tools and puts the grill instruction in front of the prompt, and /grill-me
// off restores the normal tools.
func TestGrillModeIsReadOnlyUntilTurnedOff(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "1. Which cache?\nRecommended: in-memory, because it needs no new dependency."},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "/grill-me on")
	tt.Frame()
	if !a.grillOn() {
		t.Fatalf("grill mode is not on: %q", tt.Texts())
	}
	names := strings.Join(a.toolNames(), ",")
	if strings.Contains(names, "write_file") || strings.Contains(names, "bash") || strings.Contains(names, "edit_file") {
		t.Fatalf("grill mode still mounts write tools: %s", names)
	}
	if !strings.Contains(names, "read_file") || !strings.Contains(names, "rg") || !strings.Contains(names, "ask_user") {
		t.Fatalf("grill mode lacks read tools: %s", names)
	}
	sendPrompt(t, tt, "I want to add a cache layer")
	waitTurnDone(t, tt, a, 4)
	body := fm.bodyAt(0)
	if body == nil {
		t.Fatal("the model was not called in grill mode")
	}
	raw := bodyText(body)
	if !strings.Contains(raw, "GRILL ME mode") {
		t.Fatalf("the grill instruction is missing from the request: %.300s", raw)
	}
	offered := toolNamesIn(body)
	for _, banned := range []string{"write_file", "edit_file", "bash", "run_script", "ssh", "ssh_file", "skill_install", "mcp_add", "research", "fanout"} {
		if offered[banned] {
			t.Errorf("grill request still offers %s", banned)
		}
	}
	if !offered["read_file"] || !offered["rg"] {
		t.Errorf("grill request lacks read tools: %v", offered)
	}

	// Turning it off restores the normal tools on the next request.
	sendPrompt(t, tt, "/grill-me off")
	tt.Frame()
	if a.grillOn() {
		t.Fatal("grill mode is still on after /grill-me off")
	}
	sendPrompt(t, tt, "carry it out")
	waitTurnDone(t, tt, a, 8)
	with := toolNamesIn(fm.bodyAt(1))
	if !with["write_file"] || !with["bash"] || !with["read_file"] {
		t.Fatalf("normal tools were not restored: %v", with)
	}
}

// TestGrillCommandStartsWithTopic checks /grill-me <topic> turns the mode on
// and sends the topic as the first interview message in the same step.
func TestGrillCommandStartsWithTopic(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "1. Which cache?\nRecommended: in-memory."},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "/grill-me add a cache layer to the loader")
	tt.Frame()
	if !a.grillOn() {
		t.Fatalf("grill mode is not on: %q", tt.Texts())
	}
	waitRequests(t, tt, fm, 1)
	body := fm.bodyAt(0)
	if body == nil {
		t.Fatal("the topic did not start an interview turn")
	}
	if got := strings.Join(userTextsOf(body), "\n"); !strings.Contains(got, "add a cache layer to the loader") {
		t.Fatalf("the topic was not sent as the first message: %q", got)
	}
	if raw := bodyText(body); !strings.Contains(raw, "GRILL ME mode") {
		t.Fatalf("the grill instruction is missing from the request: %.300s", raw)
	}
	waitTurnDone(t, tt, a, 4)
	if got := lastReplyText(a); !strings.Contains(got, "Which cache?") {
		t.Fatalf("the reply is not the interview question: %q", got)
	}
}

// TestGrillCommandWaitsForRunningTurn checks /grill-me is refused while a
// reply is in flight and works again once the run has stopped.
func TestGrillCommandWaitsForRunningTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow answer", delay: 5 * time.Second},
		modelTurn{text: "done"},
	)
	trusted := true
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	if !a.busy.Peek() {
		t.Fatal("not busy while the slow reply is in flight")
	}
	typeEnter(t, tt, "/grill-me on")
	if a.grillOn() {
		t.Fatal("grill mode turned on while a run was in flight")
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "before changing grill mode") {
		t.Fatalf("no notice that /grill-me waits for the run: %q", tt.Texts())
	}
	typeEnter(t, tt, "/stop")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.busy.Peek() {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.busy.Peek() {
		t.Fatal("still busy after /stop")
	}
	sendPrompt(t, tt, "/grill-me on")
	tt.Frame()
	if !a.grillOn() {
		t.Fatalf("/grill-me on was refused after the run stopped: %q", tt.Texts())
	}
}

// TestGrillAndPlanAreMutuallyExclusive checks the two read-only modes replace
// each other and that the / menu lists the command.
func TestGrillAndPlanAreMutuallyExclusive(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	trusted := true
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	found := false
	for _, it := range a.slashItems() {
		if it.Name == "/grill-me" {
			found = true
		}
	}
	if !found {
		t.Fatal("/grill-me is missing from the slash menu")
	}
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	if !a.planOn() {
		t.Fatalf("plan mode is not on: %q", tt.Texts())
	}
	sendPrompt(t, tt, "/grill-me on")
	tt.Frame()
	if !a.grillOn() || a.planOn() {
		t.Fatalf("grill mode did not replace plan mode: grill=%v plan=%v %q", a.grillOn(), a.planOn(), tt.Texts())
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "/plan is off") {
		t.Fatalf("no notice that plan mode was turned off: %q", tt.Texts())
	}
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	if !a.planOn() || a.grillOn() {
		t.Fatalf("plan mode did not replace grill mode: plan=%v grill=%v", a.planOn(), a.grillOn())
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "Grill mode is off") {
		t.Fatalf("no notice that grill mode was turned off: %q", tt.Texts())
	}
}

// TestGrillModeNeedsNormalTools checks /grill-me is refused while unsafe or
// /tools leaves only the basic four tools mounted.
func TestGrillModeNeedsNormalTools(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	trusted := true
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	sendPrompt(t, tt, "/unsafe on")
	tt.Frame()
	sendPrompt(t, tt, "/grill-me on")
	tt.Frame()
	if a.grillOn() {
		t.Fatal("grill mode turned on in unsafe mode")
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "needs the normal tool set") {
		t.Fatalf("no notice that grill mode needs normal tools: %q", tt.Texts())
	}
}
