package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPreToolHookRefusesToolCall runs a tool call through a failing pre_tool
// hook: the hook sees the tool name and its arguments, the tool never runs,
// and the hook's stderr reaches the model as the tool result.
func TestPreToolHookRefusesToolCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": "keep.txt"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: string(args)}},
		modelTurn{text: "stopped"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Hooks.PreTool = hookScript(t,
			`printf '%s %s' "$YY_TOOL" "$YY_TOOL_ARGS" > seen.txt; printf 'no reading keep.txt\n' >&2; exit 1`,
			`Set-Content -Path seen.txt -Value ($env:YY_TOOL + ' ' + $env:YY_TOOL_ARGS); [Console]::Error.WriteLine('no reading keep.txt'); exit 1`)
	})
	sendAndWait(t, tt, a, "read keep.txt")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "refused by the pre_tool hook") || !strings.Contains(joined, "no reading keep.txt") {
		t.Fatalf("tool result = %q, want the pre_tool refusal", joined)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "seen.txt"))
	if err != nil {
		t.Fatalf("the pre_tool hook did not run: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); !strings.HasPrefix(got, "read_file ") || !strings.Contains(got, "keep.txt") {
		t.Fatalf("the pre_tool hook saw %q, want the tool name and its arguments", got)
	}
}

// TestPreToolHookAllowsToolCall checks a passing pre_tool hook leaves the
// tool call alone: the read still returns the file's content.
func TestPreToolHookAllowsToolCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("hello from keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": "keep.txt"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Hooks.PreTool = hookScript(t, `exit 0`, `exit 0`)
	})
	sendAndWait(t, tt, a, "read keep.txt")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "hello from keep") {
		t.Fatalf("tool result = %q, want the file content", joined)
	}
	if strings.Contains(joined, "pre_tool") {
		t.Fatalf("tool result = %q, a passing pre_tool hook refused the call", joined)
	}
}
