//go:build windows

package procjob

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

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

// TestJobSetsResourceLimits checks the job carries the memory and process
// count caps, not only kill-on-close.
func TestJobSetsResourceLimits(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit", "0")
	job, err := Start(cmd)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer job.Close()
	if job.job == 0 {
		t.Fatal("Start returned a job without a handle")
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	var ret uint32
	if err := windows.QueryInformationJobObject(job.job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &ret); err != nil {
		t.Fatalf("QueryInformationJobObject: %v", err)
	}
	flags := info.BasicLimitInformation.LimitFlags
	for _, want := range []uint32{windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		windows.JOB_OBJECT_LIMIT_JOB_MEMORY, windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS} {
		if flags&want == 0 {
			t.Errorf("limit flags = %#x, missing %#x", flags, want)
		}
	}
	if info.JobMemoryLimit != JobMemoryLimit {
		t.Errorf("JobMemoryLimit = %d, want %d", info.JobMemoryLimit, JobMemoryLimit)
	}
	if info.BasicLimitInformation.ActiveProcessLimit != JobActiveProcessLimit {
		t.Errorf("ActiveProcessLimit = %d, want %d",
			info.BasicLimitInformation.ActiveProcessLimit, JobActiveProcessLimit)
	}
	_ = cmd.Wait()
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

// TestKillEndsTreeOfPackagedShell checks the children of a packaged shell
// die with it. The Microsoft Store PowerShell 7 starts its children through
// an app execution alias outside the job, so the job handle alone does not
// reach them and taskkill /T cannot follow a dead parent: Kill has to find
// the tree itself.
func TestKillEndsTreeOfPackagedShell(t *testing.T) {
	pwsh := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "pwsh.exe")
	if _, err := os.Stat(pwsh); err != nil {
		t.Skip("packaged shell is not installed")
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	script := "$p = Start-Process -FilePath ping -ArgumentList '-n','60','127.0.0.1' -PassThru -WindowStyle Hidden; " +
		"Set-Content -Path '" + pidFile + "' -Value $p.Id; Start-Sleep -Seconds 60"
	cmd := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-Command", script)
	job, err := Start(cmd)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer job.Close()
	pid := waitPidFile(t, pidFile)
	if !processAlive(pid) {
		t.Fatalf("child %d is not running", pid)
	}
	job.Kill(cmd)
	waitDead(t, pid)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the shell did not exit after Kill")
	}
}

// blockPing is a runtime check that stops ping.exe and lets everything else
// run.
func blockPing(exePath string) string {
	if strings.EqualFold(filepath.Base(exePath), "ping.exe") {
		return "ping"
	}
	return ""
}

// TestBlockStopsChildProcess checks a process the command starts indirectly
// (a shell launching ping) is stopped by the runtime check and reported, so
// the command goes on instead of waiting for ping.
func TestBlockStopsChildProcess(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "after.txt")
	blocked := make(chan string, 4)
	script := "ping -n 60 127.0.0.1 | Out-Null; Set-Content -Path '" + marker + "' -Value 'after'"
	cmd := exec.Command("powershell", "-NoProfile", "-Command", script)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	job, err := StartWith(cmd, Options{
		Block:   blockPing,
		Blocked: func(program string) { blocked <- program },
	})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer job.Close()
	select {
	case program := <-blocked:
		if program != "ping" {
			t.Fatalf("blocked program = %q, want ping", program)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("the runtime check did not report the started ping; output: %s", out.String())
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("the shell kept waiting for the stopped ping; output: %s", out.String())
	}
	if data, err := os.ReadFile(marker); err != nil || strings.TrimSpace(string(data)) != "after" {
		t.Fatalf("the command did not go on after the block: %v %q", err, data)
	}
}

// TestBlockStopsRootProcess checks the command's own process is checked too:
// a blacklisted interpreter does not keep running.
func TestBlockStopsRootProcess(t *testing.T) {
	blocked := make(chan string, 4)
	cmd := exec.Command("ping", "-n", "60", "127.0.0.1")
	job, err := StartWith(cmd, Options{
		Block:   blockPing,
		Blocked: func(program string) { blocked <- program },
	})
	if err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	defer job.Close()
	select {
	case program := <-blocked:
		if program != "ping" {
			t.Fatalf("blocked program = %q, want ping", program)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the runtime check did not report the root ping")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the blocked root process exited normally")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the blocked root process kept running")
	}
}

func TestPrepareConsoleFlags(t *testing.T) {
	plain := exec.Command("cmd.exe")
	Prepare(plain)
	if plain.SysProcAttr.CreationFlags&createNoWindow == 0 || !plain.SysProcAttr.HideWindow {
		t.Fatal("Prepare did not set CREATE_NO_WINDOW and HideWindow for an ordinary child")
	}
	sandboxed := exec.Command("cmd.exe")
	sandboxed.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(1)}
	Prepare(sandboxed)
	if sandboxed.SysProcAttr.CreationFlags&createNoWindow != 0 {
		t.Fatal("Prepare set CREATE_NO_WINDOW on a child with a restricted token")
	}
	if !sandboxed.SysProcAttr.HideWindow {
		t.Fatal("Prepare did not hide the window of a child with a restricted token")
	}
}
