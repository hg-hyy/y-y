package app

import (
	"context"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/desktop"
	"yy/internal/tools"
)

// TestDesktopToolsMounted checks the desktop tools are mounted on Windows
// with approval required, in the order toolNames lists them.
func TestDesktopToolsMounted(t *testing.T) {
	if !desktop.Supported() {
		t.Skip("desktop tools are Windows only")
	}
	a := &app{cfg: config{}}
	var mounted []string
	for _, tl := range a.tools() {
		if !strings.HasPrefix(tl.Name(), "desktop_") {
			continue
		}
		mounted = append(mounted, tl.Name())
		req, ok := tl.(tool.ApprovalRequiredTool)
		if !ok || !req.ApprovalRequired() {
			t.Errorf("%s is not marked approval-required", tl.Name())
		}
	}
	if strings.Join(mounted, ",") != strings.Join(desktopToolNames(), ",") {
		t.Fatalf("mounted desktop tools = %v, want %v", mounted, desktopToolNames())
	}
	names := strings.Join(a.toolNames(), ", ")
	if !strings.Contains(names, strings.Join(desktopToolNames(), ", ")) {
		t.Fatalf("toolNames = %q, want the desktop tools in order", names)
	}
}

// TestDesktopToolArguments checks the desktop tools reject bad arguments with
// a message the model can act on, before they touch the desktop.
func TestDesktopToolArguments(t *testing.T) {
	a := &app{cfg: config{}}
	ctx := context.Background()
	cases := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{"desktop_focus no id", func() (string, error) {
			return a.desktopFocus(ctx, tools.DesktopFocusInput{})
		}, "needs a window id"},
		{"desktop_mouse no action", func() (string, error) {
			return a.desktopMouse(ctx, tools.DesktopMouseInput{})
		}, "action is required"},
		{"desktop_mouse bad action", func() (string, error) {
			return a.desktopMouse(ctx, tools.DesktopMouseInput{Action: "jump"})
		}, "unknown mouse action"},
		{"desktop_mouse bad button", func() (string, error) {
			return a.desktopMouse(ctx, tools.DesktopMouseInput{Action: "click", Button: "side"})
		}, "unknown mouse button"},
		{"desktop_mouse bad count", func() (string, error) {
			return a.desktopMouse(ctx, tools.DesktopMouseInput{Action: "click", Count: 9})
		}, "count must be 1-3"},
		{"desktop_mouse zero scroll", func() (string, error) {
			return a.desktopMouse(ctx, tools.DesktopMouseInput{Action: "scroll"})
		}, "scroll needs a non-zero amount"},
		{"desktop_keyboard empty type", func() (string, error) {
			return a.desktopKeyboard(ctx, tools.DesktopKeyboardInput{Action: "type"})
		}, "type needs text"},
		{"desktop_keyboard bad chord", func() (string, error) {
			return a.desktopKeyboard(ctx, tools.DesktopKeyboardInput{Action: "key", Keys: "ctrl+"})
		}, "invalid key chord"},
		{"desktop_keyboard only modifiers", func() (string, error) {
			return a.desktopKeyboard(ctx, tools.DesktopKeyboardInput{Action: "key", Keys: "ctrl+shift"})
		}, "no key besides modifiers"},
		{"desktop_keyboard bad action", func() (string, error) {
			return a.desktopKeyboard(ctx, tools.DesktopKeyboardInput{Action: "paste"})
		}, "unknown keyboard action"},
	}
	for _, tc := range cases {
		out, err := tc.run()
		if err != nil {
			t.Errorf("%s: unexpected Go error %v", tc.name, err)
		}
		if !strings.HasPrefix(out, "Error: ") || !strings.Contains(out, tc.want) {
			t.Errorf("%s = %q, want an Error mentioning %q", tc.name, out, tc.want)
		}
	}
}

// TestDesktopToolsStopOnCancelledContext checks a cancelled turn (the Stop
// button or the stop key) ends every desktop tool before it sends anything.
func TestDesktopToolsStopOnCancelledContext(t *testing.T) {
	if !desktop.Supported() {
		t.Skip("desktop tools are Windows only")
	}
	a := &app{cfg: config{}, shots: newShotStore()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name string
		run  func() (string, error)
	}{
		{"desktop_screenshot", func() (string, error) { return a.desktopScreenshot(ctx) }},
		{"desktop_windows", func() (string, error) { return a.desktopWindows(ctx) }},
		{"desktop_focus", func() (string, error) { return a.desktopFocus(ctx, tools.DesktopFocusInput{ID: 1}) }},
		{"desktop_mouse", func() (string, error) {
			return a.desktopMouse(ctx, tools.DesktopMouseInput{Action: "move", X: 1, Y: 2})
		}},
		{"desktop_keyboard", func() (string, error) {
			return a.desktopKeyboard(ctx, tools.DesktopKeyboardInput{Action: "type", Text: "hello"})
		}},
	}
	for _, tc := range cases {
		out, err := tc.run()
		if err != nil {
			t.Errorf("%s: unexpected Go error %v", tc.name, err)
		}
		if !strings.HasPrefix(out, "Error: ") || !strings.Contains(out, "context canceled") {
			t.Errorf("%s = %q, want an Error mentioning context canceled", tc.name, out)
		}
	}
}

// TestFormatDesktopWindows checks the window list the model reads: one line
// per window with id, title, class, position, size and state.
func TestFormatDesktopWindows(t *testing.T) {
	if got := formatDesktopWindows(nil); got != "No visible top-level windows with a title were found." {
		t.Errorf("formatDesktopWindows(nil) = %q", got)
	}
	got := formatDesktopWindows([]desktop.Window{
		{ID: 101, Title: "Notepad - notes.txt", Class: "Notepad", X: 10, Y: 20, W: 800, H: 600, Focused: true},
		{ID: 202, Title: "Calculator", Class: "ApplicationFrameWindow", X: 0, Y: 0, W: 320, H: 500, Minimized: true},
	})
	want := "2 visible windows:\n" +
		`#101 "Notepad - notes.txt" Notepad (10,20) 800x600 [focused]` + "\n" +
		`#202 "Calculator" ApplicationFrameWindow (0,0) 320x500 [minimized]`
	if got != want {
		t.Fatalf("formatDesktopWindows:\n%s\nwant:\n%s", got, want)
	}
}

// TestDescribeDesktopCalls checks the chat step text for the desktop tools.
func TestDescribeDesktopCalls(t *testing.T) {
	cases := []struct {
		name, args, lead, strong string
	}{
		{"desktop_screenshot", `{}`, "Took", " a desktop screenshot"},
		{"desktop_windows", `{}`, "Listed", " the desktop windows"},
		{"desktop_focus", `{"id":7}`, "Focused", " a window"},
		{"desktop_mouse", `{"action":"click","x":1,"y":2}`, "Clicked", " the mouse"},
		{"desktop_keyboard", `{"action":"key","keys":"ctrl+s"}`, "Pressed ", "ctrl+s"},
		{"desktop_keyboard", `{"action":"type","text":"hello"}`, "Typed ", "hello"},
	}
	for _, tc := range cases {
		lead, strong, tail := describeCall(tc.name, tc.args)
		if lead != tc.lead || strong != tc.strong || tail != "" {
			t.Errorf("describeCall(%s, %s) = (%q, %q, %q), want (%q, %q, \"\")",
				tc.name, tc.args, lead, strong, tail, tc.lead, tc.strong)
		}
	}
}
