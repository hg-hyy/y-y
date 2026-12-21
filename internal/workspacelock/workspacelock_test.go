package workspacelock

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// isolateLocks keeps the lock files of one test in its own state folder, so
// the suite neither sees nor leaves anything in the real profile.
func isolateLocks(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
}

// TestWorkspaceLockHelperProcess is the holder half of the cross-process
// test: when YY_WORKSPACE_LOCK_HELPER is set it locks that folder, prints
// "locked" and waits for stdin to close.
func TestWorkspaceLockHelperProcess(t *testing.T) {
	root := os.Getenv("YY_WORKSPACE_LOCK_HELPER")
	if root == "" {
		return
	}
	l, err := Acquire(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper acquire:", err)
		os.Exit(2)
	}
	defer l.Release()
	fmt.Println("locked")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// TestSecondChatInSameWorkspaceIsRefused checks a second Acquire of the same
// folder fails with ErrBusy while the first holds it, another folder is
// independent, and letting go frees the folder again.
func TestSecondChatInSameWorkspaceIsRefused(t *testing.T) {
	isolateLocks(t)
	root := t.TempDir()
	other := t.TempDir()

	first, err := Acquire(root)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	if _, err := Acquire(root); err == nil {
		t.Fatal("a second Acquire of the same workspace succeeded while the first was held")
	} else if !errors.Is(err, ErrBusy) {
		t.Fatalf("second Acquire error = %v, want ErrBusy", err)
	}
	// Another spelling of the same folder names the same lock.
	spelled := root + string(os.PathSeparator)
	if runtime.GOOS == "windows" {
		spelled = strings.ToUpper(root)
	}
	if _, err := Acquire(spelled); !errors.Is(err, ErrBusy) {
		t.Fatalf("Acquire of another spelling %q = %v, want ErrBusy", spelled, err)
	}
	// A chat with its own folder (a worktree, another project) is not blocked.
	second, err := Acquire(other)
	if err != nil {
		t.Fatalf("Acquire of another workspace: %v", err)
	}
	_ = second.Release()

	if err := first.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	again, err := Acquire(root)
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	_ = again.Release()
	// Releasing twice is harmless.
	if err := first.Release(); err != nil {
		t.Fatalf("second Release: %v", err)
	}
}

// TestWorkspaceLockIsCrossProcess checks another yy process is refused while
// this one holds the folder, and can take it once the holder lets go.
func TestWorkspaceLockIsCrossProcess(t *testing.T) {
	isolateLocks(t)
	root := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestWorkspaceLockHelperProcess", "-test.v")
	cmd.Env = append(os.Environ(), "YY_WORKSPACE_LOCK_HELPER="+root)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()
	locked := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if strings.Contains(sc.Text(), "locked") {
				locked <- true
				return
			}
		}
		locked <- false
	}()
	select {
	case ok := <-locked:
		if !ok {
			t.Fatal("helper exited without taking the lock")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("helper did not report the lock in time")
	}

	if l, err := Acquire(root); err == nil {
		_ = l.Release()
		t.Fatal("Acquire succeeded while another process held the workspace")
	} else if !errors.Is(err, ErrBusy) {
		t.Fatalf("Acquire error = %v, want ErrBusy", err)
	}

	_ = stdin.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		l, err := Acquire(root)
		if err == nil {
			_ = l.Release()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Acquire after the holder exited still fails: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestAcquireNeedsAFolder checks an empty root is refused instead of locking
// a shared empty key.
func TestAcquireNeedsAFolder(t *testing.T) {
	if _, err := Acquire("  "); err == nil {
		t.Fatal("Acquire with an empty root succeeded")
	}
}

// TestLockFileLivesOutsideWorkspace checks the lock file is kept under the
// state folder, not inside the workspace it guards.
func TestLockFileLivesOutsideWorkspace(t *testing.T) {
	isolateLocks(t)
	root := t.TempDir()
	l, err := Acquire(root)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer l.Release()
	path := lockFilePath(lockKey(root))
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file %s: %v", path, err)
	}
	if strings.HasPrefix(filepath.Clean(path), filepath.Clean(root)) {
		t.Fatalf("lock file %s lives inside the workspace %s", path, root)
	}
	if !strings.HasPrefix(filepath.Base(path), "ws-") || !strings.HasSuffix(path, ".lock") {
		t.Fatalf("lock file name %q is not a workspace lock name", filepath.Base(path))
	}
}
