package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestResilienceNoStaleReplayAfterMCPWrite(t *testing.T) {
	dir := t.TempDir()
	_, ctx := openTestLedger(t)
	a := newTestApp(t, config{})
	p := filepath.Join(dir, "shared.txt")
	writeRuns := 0
	nextWrite := func(context.Context) (any, error) {
		writeRuns++
		_ = os.WriteFile(p, []byte("one"), 0o600)
		return "wrote shared.txt one", nil
	}
	args := `{"path":"shared.txt","content":"one"}`
	_ = callThroughResilience(t, a, nil, ctx, "c1", "write_file", args, nextWrite)
	_ = callThroughResilience(t, a, nil, ctx, "mcp-1", "mcp__filesystem__write_file", `{"path":"shared.txt"}`, func(context.Context) (any, error) {
		_ = os.WriteFile(p, []byte("two-from-mcp"), 0o600)
		return "mcp wrote two-from-mcp", nil
	})
	_ = callThroughResilience(t, a, nil, ctx, "c3", "write_file", args, nextWrite)
	disk, _ := os.ReadFile(p)
	if writeRuns != 2 || string(disk) != "one" {
		t.Fatalf("stale write replayed after MCP write: writeRuns=%d (want 2) disk=%q (want one)", writeRuns, string(disk))
	}
}

func TestConcurrentSameCallIDExecutesOnce(t *testing.T) {
	_, ctx := openTestLedger(t)
	a := newTestApp(t, config{})
	var runs atomic.Int32
	const rounds = 10
	for round := 0; round < rounds; round++ {
		callID := fmt.Sprintf("same-call-%d", round)
		next := func(context.Context) (any, error) {
			runs.Add(1)
			return "ok", nil
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		for g := 0; g < 16; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_ = callThroughResilience(t, a, nil, ctx, callID, "bash", `{"command":"echo once"}`, next)
			}()
		}
		close(start)
		wg.Wait()
	}
	if got := runs.Load(); got != rounds {
		t.Fatalf("concurrent duplicate CallIDs executed %d times, want %d", got, rounds)
	}
}
