package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/sandbox"
)

func writeSearchFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func searchWorkspace(t *testing.T) (Workspace, string) {
	t.Helper()
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("rg is not on PATH")
	}
	dir := t.TempDir()
	writeSearchFile(t, dir, "a.go", "hello world\nsecond line\nHELLO again\n")
	writeSearchFile(t, dir, filepath.Join("sub", "b.go"), "world peace\n")
	writeSearchFile(t, dir, "note.txt", "world notes\n")
	return Workspace{Root: dir, Sandbox: sandbox.WorkspaceWrite}, dir
}

// TestSearchFindsMatches checks rg returns path:line:text lines relative to
// the workspace root.
func TestSearchFindsMatches(t *testing.T) {
	ws, _ := searchWorkspace(t)
	out, err := ws.Search(context.Background(), RGInput{Pattern: "world"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.go:1:hello world", "note.txt:1:world notes", "b.go:1:world peace"} {
		if !strings.Contains(out, want) {
			t.Errorf("search result %q lacks %q", out, want)
		}
	}
	if strings.Contains(out, "HELLO again") {
		t.Errorf("case-sensitive search matched upper case: %q", out)
	}
}

// TestSearchOptions checks the glob, ignore_case, path and max_results
// arguments.
func TestSearchOptions(t *testing.T) {
	ws, _ := searchWorkspace(t)
	ctx := context.Background()

	out, err := ws.Search(ctx, RGInput{Pattern: "world", Glob: "*.go"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "note.txt") || !strings.Contains(out, "a.go:1") {
		t.Errorf("glob filter result = %q", out)
	}

	out, err = ws.Search(ctx, RGInput{Pattern: "HELLO", IgnoreCase: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "a.go:1:hello world") || !strings.Contains(out, "a.go:3:HELLO again") {
		t.Errorf("ignore_case result = %q", out)
	}

	out, err = ws.Search(ctx, RGInput{Pattern: "world", Path: "sub"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "a.go") || !strings.Contains(out, "b.go:1:world peace") {
		t.Errorf("path result = %q", out)
	}

	out, err = ws.Search(ctx, RGInput{Pattern: "world", MaxResults: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "stopped after 1 matches") {
		t.Errorf("max_results result = %q", out)
	}
	if got := strings.Count(out, "world"); got > 4 {
		t.Errorf("max_results returned too much: %q", out)
	}
}

// TestSearchErrors checks the no-match answer, the sandbox refusal, a bad
// pattern and an empty pattern.
func TestSearchErrors(t *testing.T) {
	ws, _ := searchWorkspace(t)
	ctx := context.Background()

	out, err := ws.Search(ctx, RGInput{Pattern: "no-such-token-xyz"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "No matches for") {
		t.Errorf("no-match result = %q", out)
	}

	if _, err := ws.Search(ctx, RGInput{Pattern: "world", Path: "../outside"}); err == nil || !strings.Contains(err.Error(), "search refused") {
		t.Errorf("outside path error = %v, want a sandbox refusal", err)
	}
	if _, err := ws.Search(ctx, RGInput{Pattern: "("}); err == nil || !strings.Contains(err.Error(), "rg:") {
		t.Errorf("bad pattern error = %v, want rg's message", err)
	}
	if _, err := ws.Search(ctx, RGInput{Pattern: "  "}); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty pattern error = %v", err)
	}
}

// TestSearchHonorsYYIgnore checks a workspace .yyignore leaves its paths
// out of rg results while other files keep matching.
func TestSearchHonorsYYIgnore(t *testing.T) {
	ws, dir := searchWorkspace(t)
	writeSearchFile(t, dir, ".yyignore", "sub/\n*.txt\n")
	out, err := ws.Search(context.Background(), RGInput{Pattern: "world"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "a.go:1:hello world") {
		t.Errorf("search result %q lacks a.go", out)
	}
	for _, skipped := range []string{"note.txt", "b.go"} {
		if strings.Contains(out, skipped) {
			t.Errorf("search result %q lists ignored %q", out, skipped)
		}
	}
}
