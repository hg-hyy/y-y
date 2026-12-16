package session

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLockHelperProcess is the holder half of the cross-process lock test:
// when YY_LOCK_HELPER_DIR is set it takes the session lock, prints "locked"
// and waits for stdin to close.
func TestLockHelperProcess(t *testing.T) {
	dir := os.Getenv("YY_LOCK_HELPER_DIR")
	if dir == "" {
		return
	}
	l, err := Acquire(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper acquire:", err)
		os.Exit(2)
	}
	defer l.Release()
	fmt.Println("locked")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// TestConcurrentSessionLock checks the lock is cross-process: while another
// process holds the session, Acquire fails with ErrLocked and a message that
// names the session; once that process lets go, Acquire succeeds.
func TestConcurrentSessionLock(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "s1")
	cmd := exec.Command(os.Args[0], "-test.run=TestLockHelperProcess", "-test.v")
	cmd.Env = append(os.Environ(), "YY_LOCK_HELPER_DIR="+dir)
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
	// Wait until the helper says it holds the lock.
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

	second, err := Acquire(dir)
	if err == nil {
		_ = second.Release()
		t.Fatal("Acquire succeeded while another process held the lock")
	}
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("Acquire error = %v, want ErrLocked", err)
	}
	for _, want := range []string{"another yy process", "s1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("lock error = %q, want it to mention %q", err, want)
		}
	}
	// Another session is independent.
	other, err := Acquire(filepath.Join(root, "s2"))
	if err != nil {
		t.Fatalf("Acquire for another session: %v", err)
	}
	_ = other.Release()

	// Let the helper go; the lock becomes free.
	_ = stdin.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		again, err := Acquire(dir)
		if err == nil {
			defer again.Release()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Acquire after the holder exited still fails: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(dir, ".lock")); err != nil {
		t.Errorf(".lock: %v", err)
	}
}

// TestLockIsReentrantInOneProcess checks two handles in one process share
// the lock (a test opening the chat twice as if restarting the window), and
// the OS handle is released when the last one lets go.
func TestLockIsReentrantInOneProcess(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "s1")
	a, err := Acquire(dir)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	b, err := Acquire(dir)
	if err != nil {
		t.Fatalf("second Acquire in the same process: %v", err)
	}
	_ = a.Release()
	_ = b.Release()
	// After both releases the refcount is gone and the lock file is free.
	if _, err := os.Stat(filepath.Join(dir, ".lock")); err != nil {
		t.Errorf(".lock missing: %v", err)
	}
	c, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire after releasing both: %v", err)
	}
	_ = c.Release()
}

// TestAcquireMakesTheFolder checks a brand new session folder is created for
// the lock, so locking does not depend on the store having written first.
func TestAcquireMakesTheFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "s9")
	l, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer l.Release()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("folder was not made: %v", err)
	}
}
