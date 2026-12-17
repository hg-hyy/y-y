package session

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

// isolateLocks keeps the lock files of one test in its own cache folder, so
// the suite neither sees nor leaves anything in the real %LOCALAPPDATA%.
func isolateLocks(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
}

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
	isolateLocks(t)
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
}

// TestLockIsReentrantInOneProcess checks two handles in one process share
// the lock (a test opening the chat twice as if restarting the window), and
// the OS handle is released when the last one lets go.
func TestLockIsReentrantInOneProcess(t *testing.T) {
	isolateLocks(t)
	dir := filepath.Join(t.TempDir(), "s1")
	a, err := Acquire(dir)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	b, err := Acquire(dir)
	if err != nil {
		t.Fatalf("second Acquire in the same process: %v", err)
	}
	if a.Path() == "" || a.Path() != b.Path() {
		t.Fatalf("lock paths = %q and %q, want the same file", a.Path(), b.Path())
	}
	_ = a.Release()
	_ = b.Release()
	c, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire after releasing both: %v", err)
	}
	_ = c.Release()
}

// TestAcquireMakesTheFolder checks a brand new session folder is created for
// the lock, so locking does not depend on the store having written first.
func TestAcquireMakesTheFolder(t *testing.T) {
	isolateLocks(t)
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

// TestLockFileLivesOutsideTheSession checks the lock file sits under the
// user's cache folder, not inside the chat folder, so deleting or moving the
// chat cannot take the lock with it.
func TestLockFileLivesOutsideTheSession(t *testing.T) {
	isolateLocks(t)
	dir := filepath.Join(t.TempDir(), "s1")
	l, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer l.Release()
	path := l.Path()
	if path == "" {
		t.Fatal("Path() is empty")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(cache, "yy", "locks")
	if filepath.Dir(path) != wantDir {
		t.Fatalf("lock file = %q, want it under %q", path, wantDir)
	}
	if _, err := os.Stat(filepath.Join(dir, ".lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a .lock file was left in the session folder: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file missing: %v", err)
	}
	// A nil handle has no path instead of panicking.
	var none *Lock
	if got := none.Path(); got != "" {
		t.Fatalf("nil Lock.Path() = %q, want empty", got)
	}
}

// TestLockFileCannotBeRemovedWhileHeld checks Windows refuses to delete the
// lock file while the handle is open, so a second process cannot swap it for
// another file and split the lock.
func TestLockFileCannotBeRemovedWhileHeld(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("delete sharing is a Windows rule")
	}
	isolateLocks(t)
	l, err := Acquire(filepath.Join(t.TempDir(), "s1"))
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if err := os.Remove(l.Path()); err == nil {
		_ = l.Release()
		t.Fatal("the lock file was removed while it was held")
	}
	if _, err := os.Stat(l.Path()); err != nil {
		_ = l.Release()
		t.Fatalf("lock file gone after a failed remove: %v", err)
	}
	_ = l.Release()
	if err := os.Remove(l.Path()); err != nil {
		t.Fatalf("lock file still held after Release: %v", err)
	}
}

// TestLockKeyUsesRealPathAndCase checks two spellings of the same folder (a
// link or junction, and a different letter case on Windows) name the same
// lock, while a different folder gets a different one.
func TestLockKeyUsesRealPathAndCase(t *testing.T) {
	isolateLocks(t)
	root := t.TempDir()
	dir := filepath.Join(root, "Real")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	a, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer a.Release()

	link := filepath.Join(root, "Alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Logf("symlink not available, checking case only: %v", err)
	} else {
		b, err := Acquire(link)
		if err != nil {
			t.Fatalf("Acquire via link: %v", err)
		}
		defer b.Release()
		if a.Path() != b.Path() {
			t.Fatalf("link lock = %q, want the same as %q", b.Path(), a.Path())
		}
	}
	if runtime.GOOS == "windows" {
		c, err := Acquire(strings.ToUpper(dir))
		if err != nil {
			t.Fatalf("Acquire upper case: %v", err)
		}
		defer c.Release()
		if a.Path() != c.Path() {
			t.Fatalf("upper case lock = %q, want the same as %q", c.Path(), a.Path())
		}
	}
	other, err := Acquire(filepath.Join(root, "Other"))
	if err != nil {
		t.Fatalf("Acquire other: %v", err)
	}
	defer other.Release()
	if other.Path() == a.Path() {
		t.Fatal("two different folders share one lock file")
	}
}
