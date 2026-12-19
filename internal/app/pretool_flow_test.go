package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// TestPostToolHookSeesResultSummary runs a tool call with a post_tool hook:
// the hook sees the tool name, the success flag and a summary of the result,
// and its failing exit code neither changes the result nor stops the turn.
func TestPostToolHookSeesResultSummary(t *testing.T) {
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
		cfg.Hooks.PostTool = hookScript(t,
			`printf '%s|%s|%s' "$YY_TOOL" "$YY_TOOL_OK" "$YY_TOOL_RESULT" > post.txt; exit 5`,
			`Set-Content -NoNewline -Path post.txt -Value ($env:YY_TOOL + '|' + $env:YY_TOOL_OK + '|' + $env:YY_TOOL_RESULT); exit 5`)
	})
	sendAndWait(t, tt, a, "read keep.txt")
	if !tt.HasText("done") {
		t.Fatalf("the turn did not finish after a failing post_tool hook: %q", tt.Texts())
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "hello from keep") {
		t.Fatalf("tool result = %q, want the file content unchanged", joined)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "post.txt"))
	if err != nil {
		t.Fatalf("the post_tool hook did not run: %v", err)
	}
	got := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(got, "read_file|1|") || !strings.Contains(got, "hello from keep") {
		t.Fatalf("post_tool saw %q, want the tool, ok flag and result summary", got)
	}
}

// TestPostToolHookMatcherSkipsOtherTools checks a post_tool hook whose
// matcher names another tool never starts for this call.
func TestPostToolHookMatcherSkipsOtherTools(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": "keep.txt"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Hooks.Matcher = "edit_file"
		cfg.Hooks.PostTool = hookScript(t,
			`printf ran > post.txt; exit 0`,
			`Set-Content -Path post.txt -Value 'ran'; exit 0`)
	})
	sendAndWait(t, tt, a, "read keep.txt")
	if !tt.HasText("done") {
		t.Fatalf("the turn did not finish: %q", tt.Texts())
	}
	if _, err := os.Stat(filepath.Join(dir, "post.txt")); err == nil {
		t.Fatal("a non-matching tool started the post_tool hook")
	}
	if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, "hello") {
		t.Fatalf("tool result = %q, want the file content", joined)
	}
}

// TestPostToolHookTimeoutDoesNotBlockTurn checks a slow post_tool hook is
// stopped at the configured timeout and the turn still finishes with the
// tool's own result.
func TestPostToolHookTimeoutDoesNotBlockTurn(t *testing.T) {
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
		cfg.Hooks.TimeoutSeconds = 1
		cfg.Hooks.PostTool = hookScript(t, "sleep 5", "Start-Sleep -Seconds 5")
	})
	start := time.Now()
	sendAndWait(t, tt, a, "read keep.txt")
	if elapsed := time.Since(start); elapsed > 8*time.Second {
		t.Fatalf("a slow post_tool hook held the turn for %s", elapsed)
	}
	if !tt.HasText("done") {
		t.Fatalf("the turn did not finish after the post_tool timeout: %q", tt.Texts())
	}
	if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, "hello from keep") {
		t.Fatalf("tool result = %q, want the file content", joined)
	}
}
