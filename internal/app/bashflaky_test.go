package app

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"

	"yy/internal/tools"
)

// TestNoteFlakyBash checks the annotation rule: only the same command in the
// same folder changing its exit code earns a note, and timeouts, blank
// commands, other folders and a missing run context never do.
func TestNoteFlakyBash(t *testing.T) {
	code := func(n int) tools.ShellResult { return tools.ShellResult{Code: n} }

	rc := &runContext{}
	if got := noteFlakyBash(rc, "/w", "go test ./...", code(0), "ok\n"); got != "ok\n" {
		t.Fatalf("first run changed: %q", got)
	}
	if got := noteFlakyBash(rc, "/w", "go test ./...", code(0), "ok\n"); got != "ok\n" {
		t.Fatalf("same code marked: %q", got)
	}
	got := noteFlakyBash(rc, "/w", "go test ./...", code(1), "FAIL\n")
	if !strings.HasPrefix(got, "FAIL\n") {
		t.Fatalf("note lost the output: %q", got)
	}
	if !strings.Contains(got, "looks flaky") || !strings.Contains(got, "exited 1") || !strings.Contains(got, "0 earlier") {
		t.Fatalf("changed code not marked: %q", got)
	}

	if got := noteFlakyBash(nil, "/w", "make", code(1), "x"); got != "x" {
		t.Fatalf("nil run context changed output: %q", got)
	}

	// A timeout is the clock, not the command.
	rcTimeout := &runContext{}
	noteFlakyBash(rcTimeout, "/w", "sleep 100", tools.ShellResult{Code: -1, TimedOut: true}, "")
	if got := noteFlakyBash(rcTimeout, "/w", "sleep 100", code(0), "x"); strings.Contains(got, "flaky") {
		t.Fatalf("timeout compared: %q", got)
	}

	// Blank commands are ignored.
	rcBlank := &runContext{}
	noteFlakyBash(rcBlank, "/w", "   ", code(1), "")
	if got := noteFlakyBash(rcBlank, "/w", "   ", code(0), "x"); strings.Contains(got, "flaky") {
		t.Fatalf("blank command compared: %q", got)
	}

	// Folders are part of the key.
	rcDirs := &runContext{}
	noteFlakyBash(rcDirs, "/a", "make", code(1), "")
	if got := noteFlakyBash(rcDirs, "/b", "make", code(0), "ok"); strings.Contains(got, "flaky") {
		t.Fatalf("another folder compared: %q", got)
	}

	// No output leaves only the note.
	rcEmpty := &runContext{}
	noteFlakyBash(rcEmpty, "/w", "make", code(1), "")
	got = noteFlakyBash(rcEmpty, "/w", "make", code(0), " \n")
	if !strings.HasPrefix(got, "[yy]") || strings.Count(got, "[yy]") != 1 {
		t.Fatalf("empty output note = %q", got)
	}
}

// TestNoteFlakyBashConcurrent checks the tracker's lock: parallel calls on one
// run context neither race nor drop a command.
func TestNoteFlakyBashConcurrent(t *testing.T) {
	rc := &runContext{}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cmd := "make"
			if i%2 == 0 {
				cmd = "go test ./..."
			}
			noteFlakyBash(rc, "/w", cmd, tools.ShellResult{Code: i % 3}, "")
		}(i)
	}
	wg.Wait()
	rc.bashExits.mu.Lock()
	defer rc.bashExits.mu.Unlock()
	if len(rc.bashExits.last) != 2 {
		t.Fatalf("tracked commands = %d, want 2", len(rc.bashExits.last))
	}
}

// TestRunBashNotesFlakyCommand runs the same command twice against one run:
// the first failure is quiet, the second pass carries the flaky note, a third
// run with the same code is quiet again, and a new run starts clean.
func TestRunBashNotesFlakyCommand(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectAppWithEdit(t, dir, baseURL, &trusted, nil)

	cmd := `test -f flag && exit 0 || { touch flag; exit 3; }`
	if runtime.GOOS == "windows" {
		cmd = `if (Test-Path flag) { exit 0 } else { New-Item -ItemType File -Path flag | Out-Null; exit 3 }`
	}
	rc := &runContext{root: dir, cwd: dir}
	ctx := context.WithValue(context.Background(), runKey{}, rc)

	first, err := a.runBash(ctx, tools.BashInput{Command: cmd})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if strings.Contains(first, "flaky") {
		t.Fatalf("first run marked flaky: %q", first)
	}
	second, err := a.runBash(ctx, tools.BashInput{Command: cmd})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if !strings.Contains(second, "looks flaky") {
		t.Fatalf("second run not marked: %q", second)
	}
	third, err := a.runBash(ctx, tools.BashInput{Command: cmd})
	if err != nil {
		t.Fatalf("runBash: %v", err)
	}
	if strings.Contains(third, "flaky") {
		t.Fatalf("same code marked again: %q", third)
	}

	rc2 := &runContext{root: dir, cwd: dir}
	ctx2 := context.WithValue(context.Background(), runKey{}, rc2)
	if out, err := a.runBash(ctx2, tools.BashInput{Command: cmd}); err != nil || strings.Contains(out, "flaky") {
		t.Fatalf("new run marked: %q (%v)", out, err)
	}
}
