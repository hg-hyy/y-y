package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yy/internal/audit"
)

// TestHookRunsAreAudited checks every hook run leaves an audit entry with the
// event, how it ended and a hash of its command, never the command text.
func TestHookRunsAreAudited(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "all done"},
	)
	yes := true
	secret := "hook-secret-4f2a"
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Hooks.PreBash = hookScript(t, "exit 0", "exit 0")
		cfg.Hooks.PostBash = hookScript(t,
			"printf '%s' '"+secret+"' > post.txt; exit 3",
			"exit 3")
	})
	sendAndWait(t, tt, a, "say hi")
	if !tt.HasText("all done") {
		t.Fatalf("the turn did not finish: %q", tt.Texts())
	}
	seen := map[string]audit.Entry{}
	for _, e := range audit.Recent(200) {
		// The startup line lists the enabled events without naming a tool.
		if e.Type != audit.TypeHook || e.Tool == "" {
			continue
		}
		seen[e.Tool] = e
		if strings.Contains(e.Detail, secret) {
			t.Errorf("audit detail leaked the hook command: %q", e.Detail)
		}
		if !strings.Contains(e.Detail, "command sha256:") {
			t.Errorf("hook audit %s detail = %q, want the command hash", e.Tool, e.Detail)
		}
	}
	pre, ok := seen["pre_bash"]
	if !ok || pre.Action != "ok" || !strings.Contains(pre.Detail, "exit:0") {
		t.Errorf("pre_bash audit = %+v (found %v), want action ok with exit:0", pre, ok)
	}
	post, ok := seen["post_bash"]
	if !ok || post.Action != "failed" || !strings.Contains(post.Detail, "exit:3") {
		t.Errorf("post_bash audit = %+v (found %v), want action failed with exit:3", post, ok)
	}
}
