package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/tools"
)

// TestBashCwdAfter checks the cd parser: plain cd carries over across the
// segments of a command, quotes keep a path with spaces together, and a cd
// that would leave the workspace is refused.
func TestBashCwdAfter(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	myDir := filepath.Join(root, "my dir")
	parent := filepath.Dir(root)
	cases := []struct {
		name    string
		command string
		want    string
		changed bool
		refused string
	}{
		{"and chain", "cd sub && pwd", sub, true, ""},
		{"semicolon", "cd sub; pwd", sub, true, ""},
		{"double quotes", `cd "my dir" && ls`, myDir, true, ""},
		{"single quotes", "cd 'my dir'; ls", myDir, true, ""},
		{"two cds", "echo hi && cd sub && cd ..", root, true, ""},
		{"dotdot inside", "cd sub/..", root, true, ""},
		{"dotdot name", "cd ..notes", filepath.Join(root, "..notes"), true, ""},
		{"no cd", "ls -la", root, false, ""},
		{"escapes root", "cd ..", "", false, "outside the workspace"},
		{"escapes via dotdot", "cd sub/../..", "", false, "outside the workspace"},
		{"absolute outside", "cd " + parent, "", false, "outside the workspace"},
		{"home", "cd ~", "", false, "outside the workspace"},
		{"variable", "cd $HOME", "", false, "outside the workspace"},
		{"no directory", "cd", "", false, "outside the workspace"},
		{"two directories", "cd a b", "", false, "not a single directory"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, changed, refused := bashCwdAfter(root, root, tc.command)
			if tc.refused != "" {
				if !strings.Contains(refused, tc.refused) {
					t.Fatalf("refused = %q, want it to contain %q", refused, tc.refused)
				}
				if changed || next != "" {
					t.Fatalf("refused cd changed the directory: next=%q changed=%v", next, changed)
				}
				return
			}
			if refused != "" {
				t.Fatalf("refused = %q, want none", refused)
			}
			if changed != tc.changed {
				t.Fatalf("changed = %v, want %v (next=%q)", changed, tc.changed, next)
			}
			if changed && next != tc.want {
				t.Fatalf("next = %q, want %q", next, tc.want)
			}
		})
	}
}

// TestBashCwdTrackingCarriesBetweenCommands checks the switch end to end: a
// cd inside the workspace changes the directory of the next bash command, a
// cd outside is refused without moving it, and with the switch off the
// directory stays the workspace root.
func TestBashCwdTrackingCarriesBetweenCommands(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectAppWithEdit(t, dir, baseURL, &trusted, func(cfg *config) {
		cfg.Bash.CwdTracking = boolPtr(true)
	})
	rc := &runContext{root: dir, cwd: dir}
	ctx := context.WithValue(context.Background(), runKey{}, rc)

	out, err := a.runBash(ctx, tools.BashInput{Command: "cd sub; pwd"})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if !strings.Contains(strings.ToLower(out), "sub") {
		t.Fatalf("first command output = %q, want the sub folder", out)
	}
	out, err = a.runBash(ctx, tools.BashInput{Command: "pwd"})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if !strings.Contains(strings.ToLower(out), "sub") {
		t.Fatalf("second command output = %q, want the sub folder", out)
	}

	// A cd out of the workspace refuses the command and leaves the cwd.
	out, err = a.runBash(ctx, tools.BashInput{Command: "cd ../.."})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if !strings.Contains(out, "outside the workspace") {
		t.Fatalf("escaping cd output = %q, want the refusal", out)
	}
	if got := rc.currentCwd(dir); got != filepath.Join(dir, "sub") {
		t.Fatalf("cwd after refused cd = %q, want the sub folder", got)
	}

	// With the switch off a cd does not carry over.
	off := false
	a.cfg.Bash.CwdTracking = &off
	rc2 := &runContext{root: dir, cwd: dir}
	ctx2 := context.WithValue(context.Background(), runKey{}, rc2)
	if _, err := a.runBash(ctx2, tools.BashInput{Command: "cd sub; pwd"}); err != nil {
		t.Fatalf("runBash: %v", err)
	}
	out, err = a.runBash(ctx2, tools.BashInput{Command: "pwd"})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if strings.Contains(strings.ToLower(out), "sub") {
		t.Fatalf("with tracking off the second command still ran in sub: %q", out)
	}
}
