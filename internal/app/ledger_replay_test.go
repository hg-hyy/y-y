package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestResilienceReplayAfterFailedBashAndAsyncBash checks through the real
// resilience middleware that an identical write_file repeated after an
// intervening bash/bash_async outcome (even a failed one that already wrote
// part of the file) runs again instead of replaying the stale result.
func TestResilienceReplayAfterFailedBashAndAsyncBash(t *testing.T) {
	dir := t.TempDir()
	_, ctx := openTestLedger(t)
	a := newTestApp(t, config{})

	t.Run("failed bash partial write", func(t *testing.T) {
		p := filepath.Join(dir, "a.txt")
		writeRuns := 0
		nextWrite := func(context.Context) (any, error) {
			writeRuns++
			if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
				return "Error: " + err.Error(), nil
			}
			return "wrote a.txt one", nil
		}
		args := `{"path":"a.txt","content":"one"}`
		callThroughResilience(t, a, nil, ctx, "c1", "write_file", args, nextWrite)

		// bash changes the file and then exits non-zero (partial side effect).
		resBash := callThroughResilience(t, a, nil, ctx, "c2", "bash", `{"command":"set-content a.txt two-from-bash; exit 1"}`, func(context.Context) (any, error) {
			if err := os.WriteFile(p, []byte("two-from-bash"), 0o600); err != nil {
				return "Error: " + err.Error(), nil
			}
			return "Error: command failed with exit status 1", nil
		})
		if resBash != "Error: command failed with exit status 1" {
			t.Fatalf("unexpected bash result %v", resBash)
		}

		res3 := callThroughResilience(t, a, nil, ctx, "c3", "write_file", args, nextWrite)
		disk, _ := os.ReadFile(p)
		if writeRuns != 2 || string(disk) != "one" {
			t.Fatalf("after failed bash partial write: writeRuns=%d (want 2, replay would be 1) c3Result=%v disk=%q (want %q)", writeRuns, res3, string(disk), "one")
		}
	})

	t.Run("bash_async write", func(t *testing.T) {
		p := filepath.Join(dir, "b.txt")
		writeRuns := 0
		nextWrite := func(context.Context) (any, error) {
			writeRuns++
			if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
				return "Error: " + err.Error(), nil
			}
			return "wrote b.txt one", nil
		}
		args := `{"path":"b.txt","content":"one"}`
		callThroughResilience(t, a, nil, ctx, "d1", "write_file", args, nextWrite)
		callThroughResilience(t, a, nil, ctx, "d2", "bash_async", `{"command":"write b"}`, func(context.Context) (any, error) {
			_ = os.WriteFile(p, []byte("two-from-bash-async"), 0o600)
			return "started", nil
		})
		_ = callThroughResilience(t, a, nil, ctx, "d3", "write_file", args, nextWrite)
		disk, _ := os.ReadFile(p)
		if writeRuns != 2 || string(disk) != "one" {
			t.Fatalf("after bash_async: writeRuns=%d want 2, disk=%q want %q", writeRuns, string(disk), "one")
		}
	})

	t.Run("read-only interval still dedupes", func(t *testing.T) {
		p := filepath.Join(dir, "c.txt")
		writeRuns := 0
		nextWrite := func(context.Context) (any, error) {
			writeRuns++
			_ = os.WriteFile(p, []byte("one"), 0o600)
			return "wrote c.txt one", nil
		}
		args := `{"path":"c.txt","content":"one"}`
		callThroughResilience(t, a, nil, ctx, "e1", "write_file", args, nextWrite)
		callThroughResilience(t, a, nil, ctx, "e2", "read_file", `{"path":"c.txt"}`, func(context.Context) (any, error) {
			return "one", nil
		})
		_ = callThroughResilience(t, a, nil, ctx, "e3", "write_file", args, nextWrite)
		if writeRuns != 1 {
			t.Fatalf("read-only interval did not preserve dedupe: writeRuns=%d, want 1", writeRuns)
		}
	})
}
