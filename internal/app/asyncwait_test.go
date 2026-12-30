package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// waitDocsIdle pumps frames until every batch started by openDocPaths has
// landed on the window's thread.
func waitDocsIdle(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if a.openDocsPending == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("openDocPaths still pending after 5s")
		}
		time.Sleep(time.Millisecond)
	}
}

// waitTableIdle pumps frames until every background table open (an xlsx
// workbook or a table picked in the panel) has landed.
func waitTableIdle(t *testing.T, tt *ui.Tester, h *tableHub) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if h.pending == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("table open still pending after 5s")
		}
		time.Sleep(time.Millisecond)
	}
}

// waitDiffReady pumps frames until every background Diff read and /diff
// listing started so far has landed.
func waitDiffReady(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if a.diffPending == 0 && a.diffCmdPending == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("Diff work still pending after 5s (pending=%d cmd=%d)", a.diffPending, a.diffCmdPending)
		}
		time.Sleep(time.Millisecond)
	}
}

// waitWorktreeIdle pumps frames until every background worktree operation
// (a /worktree command, a pending worktree on send, a list) has landed.
func waitWorktreeIdle(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		tt.Frame()
		if !a.worktreeOpInFlight() {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("worktree operation still pending after 10s")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
