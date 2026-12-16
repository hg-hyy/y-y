package app

import (
	"strings"
	"testing"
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
	for _, banned := range []string{"write_file", "edit_file", "bash", "ssh", "ssh_file", "skill_install", "mcp_add"} {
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
