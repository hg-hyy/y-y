//go:build windows

package procjob

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func processAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

func waitPidFile(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil {
			if s := strings.TrimSpace(string(data)); s != "" {
				if pid, err := strconv.Atoi(s); err == nil {
					return pid
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("pid file %s was not written", path)
	return 0
}

// startWithChild runs a shell that starts a background ping child and records
// the child's pid, so the test can check the whole tree dies.
func startWithChild(t *testing.T, pidFile string) (*Job, *exec.Cmd) {
	t.Helper()
	shell := "powershell"
	script := "$p = Start-Process -FilePath ping -ArgumentList '-n','60','127.0.0.1' -PassThru -WindowStyle Hidden; " +
		"Set-Content -Path '" + pidFile + "' -Value $p.Id; Start-Sleep -Seconds 60"
	cmd := exec.Command(shell, "-NoProfile", "-Command", script)
	job, err := Start(cmd)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return job, cmd
}

func waitDead(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still alive", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestCloseKillsTheTree checks closing the job handle (kill-on-close) ends
// the shell and the background child it started.
func TestCloseKillsTheTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	job, cmd := startWithChild(t, pidFile)
	pid := waitPidFile(t, pidFile)
	if !processAlive(pid) {
		t.Fatalf("child %d is not running", pid)
	}
	job.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the shell did not exit after the job closed")
	}
	waitDead(t, pid)
}

// TestKillEndsTheTree checks Kill terminates the job and its children.
func TestKillEndsTheTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	job, cmd := startWithChild(t, pidFile)
	pid := waitPidFile(t, pidFile)
	job.Kill(cmd)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the shell did not exit after Kill")
	}
	waitDead(t, pid)
}
