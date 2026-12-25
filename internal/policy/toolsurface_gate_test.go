package policy

import (
	"testing"

	"yy/internal/toolsurface"
)

// TestToolTablesExistInRegistry pins the policy tool-name tables to the tool
// registry (toolsurface): renaming or removing a tool there must not leave a
// stale name in a safety table, which would silently stop classifying that
// tool (a write tool no longer checked for shell writes, a command tool no
// longer checked for red lines).
func TestToolTablesExistInRegistry(t *testing.T) {
	registered := make(map[string]bool)
	for _, n := range toolsurface.Names() {
		registered[n] = true
	}
	if len(registered) == 0 {
		t.Fatal("toolsurface.Names() is empty")
	}
	tables := []struct {
		name  string
		tools map[string]bool
	}{
		{"commandTools", commandTools},
		{"shellCommandTools", shellCommandTools},
		{"writeTools", writeTools},
	}
	for _, tb := range tables {
		for n := range tb.tools {
			if !registered[n] {
				t.Errorf("policy.%s names %q, which is not in the tool registry (toolsurface); a renamed or removed tool leaves a stale safety entry", tb.name, n)
			}
		}
	}
	// The shell-command table is a subset of the command table: every tool
	// whose command text is checked for shell writes must also be treated as
	// a command tool by the red-line checks.
	for _, n := range toolsurface.Names() {
		if IsShellCommandTool(n) && !IsCommandTool(n) {
			t.Errorf("tool %q is in shellCommandTools but not in commandTools", n)
		}
	}
}
