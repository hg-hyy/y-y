package approval

import (
	"strings"
	"testing"
)

// TestDesktopToolsAskInEveryModeButUnsafe checks the desktop tools are
// external tools: every mode but unsafe asks before they touch this
// computer's screen, mouse or keyboard, none can be remembered for the
// session, and a red-line chord is refused even in unsafe mode.
func TestDesktopToolsAskInEveryModeButUnsafe(t *testing.T) {
	names := []string{"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard",
		"desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs"}
	for _, name := range names {
		if !RequiresApproval(name) {
			t.Errorf("RequiresApproval(%q) = false, want true", name)
		}
		if Rememberable(name) {
			t.Errorf("Rememberable(%q) = true, want false", name)
		}
		for _, tc := range []struct {
			mode Mode
			want Verdict
		}{{Auto, Ask}, {Network, Ask}, {Always, Ask}, {Unsafe, Allow}} {
			if got := tc.mode.Decide(name, `{}`).Verdict; got != tc.want {
				t.Errorf("%s in %s = %v, want %v", name, tc.mode, got, tc.want)
			}
		}
	}
	for _, mode := range []Mode{Auto, Network, Always, Unsafe} {
		d := mode.Decide("desktop_keyboard", `{"action":"key","keys":"win+r"}`)
		if d.Verdict != Deny || !strings.Contains(d.Reason, "Win+R") {
			t.Errorf("%s desktop_keyboard win+r = %v %q, want Deny with the reason", mode, d.Verdict, d.Reason)
		}
	}
}

// TestDesktopToolLabels checks the approval dialog names the desktop action
// and its target instead of dumping raw JSON.
func TestDesktopToolLabels(t *testing.T) {
	cases := []struct {
		name, args, label, detail string
	}{
		{"desktop_screenshot", `{}`, "desktop_screenshot", "Takes a picture"},
		{"desktop_windows", `{}`, "desktop_windows", "Lists the visible windows"},
		{"desktop_focus", `{"id":1234}`, "desktop_focus #1234", "Brings a window"},
		{"desktop_mouse", `{"action":"click","button":"right","x":10,"y":20}`, "desktop_mouse click right (10,20)", "mouse"},
		{"desktop_mouse", `{"action":"move","x":5,"y":6}`, "desktop_mouse move (5,6)", "mouse"},
		{"desktop_keyboard", `{"action":"type","text":"hello world"}`, "desktop_keyboard type hello world", "Types hello world"},
		{"desktop_keyboard", `{"action":"key","keys":"ctrl+s"}`, "desktop_keyboard ctrl+s", "Presses ctrl+s"},
		{"desktop_uia", `{"action":"invoke","ref":"u3"}`, "desktop_uia invoke u3", "Clicks a control"},
		{"desktop_uia", `{"action":"find","name":"Save"}`, "desktop_uia find Save", "Reads the controls"},
		{"desktop_uia", `{"action":"set_value","ref":"u2","text":"hello"}`, "desktop_uia set_value u2 hello", "Sets a control's value"},
		{"desktop_window", `{"action":"move","id":42,"x":10,"y":20}`, "desktop_window move #42", "Moves or resizes a window"},
		{"desktop_window", `{"action":"monitors"}`, "desktop_window monitors", "monitors"},
		{"desktop_clipboard", `{"action":"set","text":"hello"}`, "desktop_clipboard set hello", "clipboard with hello"},
		{"desktop_clipboard", `{"action":"get"}`, "desktop_clipboard get", "Reads the text on this computer's clipboard"},
		{"desktop_procs", `{"action":"kill","pid":1234}`, "desktop_procs kill 1234", "Ends process 1234"},
		{"desktop_procs", `{"action":"list","name":"note"}`, "desktop_procs list note", "Lists the running processes"},
	}
	for _, tc := range cases {
		c := Call{Name: tc.name, Arguments: tc.args}
		if got := c.Label(); got != tc.label {
			t.Errorf("%s %s Label = %q, want %q", tc.name, tc.args, got, tc.label)
		}
		if got := c.Detail(); !strings.Contains(got, tc.detail) {
			t.Errorf("%s %s Detail = %q, want %q in it", tc.name, tc.args, got, tc.detail)
		}
	}
}
