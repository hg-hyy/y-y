package runtime

import (
	"strings"
	"testing"
	"time"
)

// TestTurnDoneLog checks the turn-done line reports the turn's own totals
// with the cached share, not the chat's running totals.
func TestTurnDoneLog(t *testing.T) {
	line := turnDoneLog(2, 1500*time.Millisecond, "deepseek-v4.1-flash", 1500, 1200, 300, OutcomeDone)
	for _, want := range []string{"turn 2 done in 1.5s", "model deepseek-v4.1-flash", "in 1500 cached 1200 (80%) out 300", "outcome done"} {
		if !strings.Contains(line, want) {
			t.Errorf("turn done line %q missing %q", line, want)
		}
	}
	// No input tokens: the cached share stays 0%, never a division by zero.
	line = turnDoneLog(1, time.Millisecond, "m", 0, 0, 0, OutcomeDone)
	if !strings.Contains(line, "in 0 cached 0 (0%) out 0") {
		t.Errorf("empty turn done line = %q", line)
	}
}
