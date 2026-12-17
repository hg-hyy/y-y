package app

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/session"
)

// TestAppLockHelperProcess is the other-process half of the GUI lock tests:
// when YY_APP_LOCK_HELPER_DIR is set it tries to take the chat's lock, prints
// "locked" and waits for stdin to close, or exits 2 with the error.
func TestAppLockHelperProcess(t *testing.T) {
	dir := os.Getenv("YY_APP_LOCK_HELPER_DIR")
	if dir == "" {
		return
	}
	l, err := session.Acquire(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper acquire:", err)
		os.Exit(2)
	}
	defer l.Release()
	fmt.Println("locked")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// tryLockElsewhere runs the helper process, which tries to lock the chat
// folder dir as another yy process would. It reports whether the lock was
// taken, and what the helper wrote to stderr when it was refused.
func tryLockElsewhere(t *testing.T, dir string) (bool, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestAppLockHelperProcess", "-test.v")
	cmd.Env = append(os.Environ(), "YY_LOCK_CHILD=1", "YY_APP_LOCK_HELPER_DIR="+dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	locked := make(chan bool, 1)
	go func() {
		signaled := false
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if !signaled && strings.Contains(sc.Text(), "locked") {
				signaled = true
				locked <- true
			}
		}
		if !signaled {
			locked <- false
		}
	}()
	ok := false
	select {
	case ok = <-locked:
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		t.Fatal("the helper process did not answer in time")
	}
	if ok {
		_ = stdin.Close()
	}
	_ = cmd.Wait()
	return ok, stderr.String()
}

// TestGUILetsGoOfChatsItIsNotShowing checks the window locks only the chat on
// show or running: another process (`yy -c`) can lock a chat left behind and
// the chat it is showing refuses it.
func TestGUILetsGoOfChatsItIsNotShowing(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "second answer", delay: 400 * time.Millisecond},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	first := a.cur
	firstDir := sessionDirOf(t, first.sid)
	if _, err := os.Stat(filepath.Join(firstDir, ".lock")); !os.IsNotExist(err) {
		t.Fatalf("the chat folder still has a .lock file: %v", err)
	}

	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "second question")
	second := a.cur
	secondDir := sessionDirOf(t, second.sid)

	// Switch back while the second chat still runs: a running chat keeps its
	// lock even in the background, and the chat on show holds its own.
	a.openConversation(first)
	tt.Frame()
	if ok, why := tryLockElsewhere(t, secondDir); ok {
		t.Fatal("another process locked a chat that is running in the background")
	} else if !strings.Contains(why, "another yy process") {
		t.Fatalf("refusal = %q, want it to name the other process", why)
	}
	if ok, _ := tryLockElsewhere(t, firstDir); ok {
		t.Fatal("another process locked the chat on show")
	}

	// Once the background run finishes, its lock is let go.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !second.busy && a.running == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if second.busy || a.running != 0 {
		t.Fatalf("the background run did not finish: busy=%v running=%d", second.busy, a.running)
	}
	if ok, why := tryLockElsewhere(t, secondDir); !ok {
		t.Fatalf("another process could not lock the finished background chat: %s", why)
	}
	if ok, _ := tryLockElsewhere(t, firstDir); ok {
		t.Fatal("another process locked the chat on show")
	}

	// Switching to the second chat swaps which one is locked.
	a.openConversation(second)
	tt.Frame()
	if ok, why := tryLockElsewhere(t, firstDir); !ok {
		t.Fatalf("another process could not lock the chat left behind: %s", why)
	}
	if ok, _ := tryLockElsewhere(t, secondDir); ok {
		t.Fatal("another process locked the chat on show after switching")
	}
}
