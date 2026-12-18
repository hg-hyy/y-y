package app

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"yy/internal/audit"
	"yy/internal/guard"
	"yy/internal/tools"
)

// TestRuntimeProgramBlacklist checks a program on the blacklist is stopped
// when a shell command starts it indirectly, the result names it and the
// refusal is written to the audit trail.
func TestRuntimeProgramBlacklist(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the runtime process check is Windows-only")
	}
	isolateProfile(t)
	if err := guard.AddProgram("ping", ""); err != nil {
		t.Fatal(err)
	}
	list, signed, err := guard.Programs()
	if err != nil || !signed || len(list) == 0 {
		t.Fatalf("guard setup: list=%+v signed=%v err=%v", list, signed, err)
	}
	if programBlocker() == nil {
		t.Fatalf("programBlocker is nil with %+v", list)
	}
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectAppWith(t, dir, baseURL, &trusted)
	out, err := a.runBash(context.Background(), tools.BashInput{Command: "ping -n 60 127.0.0.1", TimeoutS: 10})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if strings.Contains(out, "[timeout]") {
		t.Fatalf("the command was not stopped by the runtime check: %q", out)
	}
	if !strings.Contains(out, "[blocked]") || !strings.Contains(out, "ping") {
		t.Fatalf("bash result = %q, want the blocked program reported", out)
	}
	found := false
	for _, e := range audit.Recent(20) {
		if e.Type == audit.TypeFile && e.Tool == "bash" && e.Action == "refused" &&
			strings.Contains(e.Detail, "ping") && strings.Contains(e.Detail, "program blacklist") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no audit entry for the blocked program: %+v", audit.Recent(20))
	}
}
