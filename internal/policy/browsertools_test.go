package policy

import "testing"

// TestBrowserToolsReachNetwork checks the browser tools count as network
// tools, so network mode asks before them, and that they are neither command
// tools nor write tools: browser_eval's script is page JavaScript, not a
// shell command.
func TestBrowserToolsReachNetwork(t *testing.T) {
	for _, name := range []string{"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval"} {
		if !IsBrowserTool(name) {
			t.Errorf("IsBrowserTool(%q) = false, want true", name)
		}
		if !ReachesNetwork(name, `{}`) {
			t.Errorf("ReachesNetwork(%q) = false, want true", name)
		}
		if IsCommandTool(name) || IsWriteTool(name) {
			t.Errorf("%q should be neither a command tool nor a write tool", name)
		}
	}
	if IsBrowserTool("bash") || IsBrowserTool("now") {
		t.Error("IsBrowserTool is true for a non-browser tool")
	}
	if ReachesNetwork("now", `{}`) {
		t.Error("now should not reach the network")
	}
}
