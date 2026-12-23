package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/mcp"
)

// TestPlanModeIsReadOnlyUntilTurnedOff checks /plan on mounts only read tools
// and adds the plan instruction to the model request, and /plan off restores
// the normal tools.
func TestPlanModeIsReadOnlyUntilTurnedOff(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "here is the plan"},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	if !a.planOn() {
		t.Fatalf("plan mode is not on: %q", tt.Texts())
	}
	names := strings.Join(a.toolNames(), ",")
	if strings.Contains(names, "write_file") || strings.Contains(names, "bash") || strings.Contains(names, "edit_file") {
		t.Fatalf("plan mode still mounts write tools: %s", names)
	}
	if !strings.Contains(names, "read_file") || !strings.Contains(names, "rg") {
		t.Fatalf("plan mode lacks read tools: %s", names)
	}
	sendPrompt(t, tt, "look around and make a plan")
	waitTurnDone(t, tt, a, 4)
	body := fm.bodyAt(0)
	if body == nil {
		t.Fatal("the model was not called in plan mode")
	}
	raw := bodyText(body)
	if !strings.Contains(raw, "PLAN mode") {
		t.Fatalf("the plan instruction is missing from the request: %.300s", raw)
	}
	without := toolNamesIn(body)
	for _, banned := range []string{"write_file", "edit_file", "bash", "run_script", "ssh", "ssh_file", "skill_install", "mcp_add"} {
		if without[banned] {
			t.Errorf("plan request still offers %s", banned)
		}
	}
	if !without["read_file"] || !without["rg"] {
		t.Errorf("plan request lacks read tools: %v", without)
	}

	// Turning it off restores the normal tools on the next request.
	sendPrompt(t, tt, "/plan off")
	tt.Frame()
	if a.planOn() {
		t.Fatal("plan mode is still on after /plan off")
	}
	sendPrompt(t, tt, "carry it out")
	waitTurnDone(t, tt, a, 8)
	with := toolNamesIn(fm.bodyAt(1))
	if !with["write_file"] || !with["bash"] || !with["read_file"] {
		t.Fatalf("normal tools were not restored: %v", with)
	}
}

// TestPlanModeFiltersMCPAndSkillTools checks plan mode does not mount the
// MCP servers' tools or the skills provider's tools (load_skill,
// read_skill_resource, run_skill_script), and that /plan off restores them.
func TestPlanModeFiltersMCPAndSkillTools(t *testing.T) {
	home, _ := isolateHome(t)
	dir := t.TempDir()
	writeSkill(t, filepath.Join(home, ".yy", "skills"), "calc",
		"---\nname: calc\ndescription: Adds numbers with a script\n---\nUse the add script to sum numbers.\n")
	url := fakeMCPHTTP(t, "echo", "Echo text back", "text")
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "here is the plan"},
		modelTurn{text: "done"},
	)
	trusted := true
	mount := true
	provider := true
	a, tt := appInProject(t, dir, baseURL, &trusted, func(c *config) {
		c.MCPServers = map[string]mcp.Server{"fake": {URL: url}}
		c.MCP = mcpConfig{MountTools: &mount}
		c.Skills = skillsConfig{Provider: &provider}
	})
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	if !a.planOn() {
		t.Fatalf("plan mode is not on: %q", tt.Texts())
	}
	sendPrompt(t, tt, "look around and make a plan")
	waitTurnDone(t, tt, a, 4)
	body := fm.bodyAt(0)
	if body == nil {
		t.Fatal("the model was not called in plan mode")
	}
	without := toolNamesIn(body)
	for _, banned := range []string{"request_tools", "mcp__fake__echo", "load_skill", "read_skill_resource", "run_skill_script"} {
		if without[banned] {
			t.Errorf("plan request still offers %s", banned)
		}
	}
	if !without["read_file"] || !without["rg"] {
		t.Errorf("plan request lacks read tools: %v", without)
	}

	// Turning plan mode off restores the MCP and skill tools.
	sendPrompt(t, tt, "/plan off")
	tt.Frame()
	if a.planOn() {
		t.Fatal("plan mode is still on after /plan off")
	}
	sendPrompt(t, tt, "carry it out")
	waitTurnDone(t, tt, a, 8)
	with := toolNamesIn(fm.bodyAt(1))
	for _, want := range []string{"request_tools", "load_skill", "read_skill_resource", "run_skill_script"} {
		if !with[want] {
			t.Errorf("normal request lacks %s: %v", want, with)
		}
	}
	if with["mcp__fake__echo"] {
		t.Errorf("normal request still mounts the MCP schema directly: %v", with)
	}
}

// TestPlanCommandWaitsForRunningTurn checks /plan is refused while a reply is
// in flight and works again once the run has stopped.
func TestPlanCommandWaitsForRunningTurn(t *testing.T) {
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
	typeEnter(t, tt, "/plan on")
	if a.planOn() {
		t.Fatal("plan mode turned on while a run was in flight")
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "before changing plan mode") {
		t.Fatalf("no notice that /plan waits for the run: %q", tt.Texts())
	}
	// The run can still be stopped, and /plan works once it is idle.
	typeEnter(t, tt, "/stop")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && a.busy.Peek() {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.busy.Peek() {
		t.Fatal("still busy after /stop")
	}
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	if !a.planOn() {
		t.Fatalf("/plan on was refused after the run stopped: %q", tt.Texts())
	}
	sendPrompt(t, tt, "/plan off")
	tt.Frame()
	if a.planOn() {
		t.Fatal("plan mode stayed on after /plan off")
	}
}

// TestPlanInstructionsStateAssumptionsAndVerification locks the working
// rules added to /plan: state assumptions, ambiguity and trade-offs, name a
// simpler option when one exists, and give a verification for every step.
func TestPlanInstructionsStateAssumptionsAndVerification(t *testing.T) {
	for _, want := range []string{
		"PLAN mode", "read-only tools only",
		"assumptions", "ambiguity", "trade-offs", "simpler approach",
		"how it will be verified", "files and changes",
	} {
		if !strings.Contains(planInstructions, want) {
			t.Errorf("planInstructions is missing %q", want)
		}
	}
}

// toolNamesIn lists the function names of the tools a chat-completions body
// offers.
func toolNamesIn(body map[string]any) map[string]bool {
	out := map[string]bool{}
	tools, _ := body["tools"].([]any)
	for _, raw := range tools {
		t, _ := raw.(map[string]any)
		fn, _ := t["function"].(map[string]any)
		if name, _ := fn["name"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}
