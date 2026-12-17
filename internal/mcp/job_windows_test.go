//go:build windows

package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procIsProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

func processInJob(t *testing.T, pid int) bool {
	t.Helper()
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess(%d): %v", pid, err)
	}
	defer windows.CloseHandle(h)
	var res int32
	r1, _, err := procIsProcessInJob.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&res)))
	if r1 == 0 {
		t.Fatalf("IsProcessInJob: %v", err)
	}
	return res != 0
}

// TestStdioServerRunsInJob checks an MCP stdio server is started inside a
// Job Object, not just killed after the fact.
func TestStdioServerRunsInJob(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "server.pid")
	srv := helperServer(map[string]string{"YY_MCP_PIDFILE": pidFile})
	srv.Persistent = true
	c := NewClient(map[string]Server{"fake": srv})
	defer c.Close()
	if _, err := c.ListTools(context.Background(), "fake"); err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	pid := 0
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(pidFile); err == nil {
			if s := strings.TrimSpace(string(data)); s != "" {
				if n, err := strconv.Atoi(s); err == nil {
					pid = n
					break
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("the fake server did not write its pid")
	}
	if !processInJob(t, pid) {
		t.Fatalf("MCP server process %d is not in a Job Object", pid)
	}
}
