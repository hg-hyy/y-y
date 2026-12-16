package tools

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestRunCommandBoundsOutputAndTime checks a direct program run (as a skill
// script uses) is capped in the middle and stopped with its children when it
// runs too long.
func TestRunCommandBoundsOutputAndTime(t *testing.T) {
	sh, err := FindShell("bash")
	if err != nil {
		t.Skipf("no shell to drive the test: %v", err)
	}
	// Long output: capped with the omission marker.
	res, err := RunCommand(context.Background(), sh.Path, sh.args("printf 'abcdefghij%.0s' 1 2 3 4 5 6 7 8 9 10"), t.TempDir(), 10*time.Second, 60)
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if !res.Truncated {
		t.Fatalf("output was not marked truncated: %q", res.Output)
	}
	if !strings.Contains(res.Output, "characters omitted") {
		t.Errorf("capped output lacks the marker: %q", res.Output)
	}
	if n := len([]rune(res.Output)); n > 60 {
		t.Errorf("output is %d characters, want at most 60", n)
	}

	// Timeout: the run is stopped and reported as timed out.
	start := time.Now()
	timed, err := RunCommand(context.Background(), sh.Path, sh.args("sleep 5"), t.TempDir(), 300*time.Millisecond, 100)
	if err != nil {
		t.Fatalf("RunCommand timeout run: %v", err)
	}
	if !timed.TimedOut {
		t.Fatal("a 5s command with a 300ms timeout was not reported as timed out")
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("the timed-out run took %s to return", time.Since(start))
	}
}
