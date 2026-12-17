package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/desktop"
	"yy/internal/policy"
	"yy/internal/tools"
)

// desktopToolNames lists the desktop tools in the order they are mounted.
func desktopToolNames() []string {
	return []string{"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse", "desktop_keyboard"}
}

// desktopReady reports whether this build can drive the desktop at all.
func desktopReady() error {
	if !desktop.Supported() {
		return desktop.ErrUnsupported
	}
	return nil
}

// desktopTools are the Windows computer-use tools: they see the screen,
// list and focus windows, and send mouse and keyboard input to whatever
// window is in front. Every one asks for approval, none can be remembered
// for the session, and the guard applies the desktop red lines to the
// keyboard (see internal/policy/desktop.go).
func desktopTools(a *app) []tool.Tool {
	return []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_screenshot",
			Description: "Take a PNG screenshot of this computer's screen and show it to you as an image.",
		}, func(ctx context.Context, _ tools.DesktopScreenshotInput) (string, error) {
			return a.desktopScreenshot(ctx)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_windows",
			Description: "List the visible top-level windows on this computer: id, title, class, position and size.",
		}, func(ctx context.Context, _ tools.DesktopWindowsInput) (string, error) {
			return a.desktopWindows(ctx)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_focus",
			Description: "Bring a window from desktop_windows to the front on this computer, restoring it if minimized.",
		}, func(ctx context.Context, in tools.DesktopFocusInput) (string, error) {
			return a.desktopFocus(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_mouse",
			Description: "Move the mouse pointer, click or scroll the wheel at a screen position in pixels.",
		}, func(ctx context.Context, in tools.DesktopMouseInput) (string, error) {
			return a.desktopMouse(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_keyboard",
			Description: "Type text into the focused window, or press a key or key chord such as ctrl+s.",
		}, func(ctx context.Context, in tools.DesktopKeyboardInput) (string, error) {
			return a.desktopKeyboard(ctx, in)
		})),
	}
}

// desktopScreenshot captures the whole desktop and leaves the PNG in the shot
// store under this call's ID, so the provider middleware shows it to the
// model as an image on this step.
func (a *app) desktopScreenshot(ctx context.Context) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	data, w, h, err := desktop.Screenshot(ctx)
	if err != nil {
		return toolText("", fmt.Errorf("could not take a desktop screenshot: %w", err))
	}
	if len(data) == 0 {
		return toolText("", errors.New("the desktop returned an empty screenshot"))
	}
	attached := false
	if a.shots != nil {
		if id := shotCallID(ctx); id != "" {
			a.shots.put(id, &shot{
				Data:      data,
				MediaType: "image/png",
				Name:      "desktop.png",
				W:         w,
				H:         h,
				Note:      "Screenshot of the desktop (all monitors)",
			})
			attached = true
		}
	}
	out := fmt.Sprintf("Took a desktop screenshot (%dx%d px, PNG)", w, h)
	if attached {
		return out + "\nThe screenshot is attached to this step as an image.", nil
	}
	return out + "\nThe screenshot could not be attached to this step.", nil
}

// desktopWindows lists the visible windows on the desktop.
func (a *app) desktopWindows(ctx context.Context) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	list, err := desktop.Windows(ctx)
	if err != nil {
		return toolText("", err)
	}
	return formatDesktopWindows(list), nil
}

// formatDesktopWindows renders the window list the model reads: one line per
// window with its id, title, class, position, size and state.
func formatDesktopWindows(list []desktop.Window) string {
	if len(list) == 0 {
		return "No visible top-level windows with a title were found."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d visible windows:\n", len(list))
	for _, w := range list {
		state := ""
		switch {
		case w.Focused:
			state = " [focused]"
		case w.Minimized:
			state = " [minimized]"
		}
		fmt.Fprintf(&b, "#%d %q %s (%d,%d) %dx%d%s\n", w.ID, oneLineText(w.Title, 80), w.Class, w.X, w.Y, w.W, w.H, state)
	}
	return strings.TrimRight(b.String(), "\n")
}

// desktopFocus brings one window to the foreground.
func (a *app) desktopFocus(ctx context.Context, in tools.DesktopFocusInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	if in.ID == 0 {
		return toolText("", errors.New("desktop_focus needs a window id from desktop_windows"))
	}
	if err := desktop.FocusWindow(ctx, uintptr(in.ID)); err != nil {
		return toolText("", err)
	}
	return fmt.Sprintf("Brought window #%d to the front.", in.ID), nil
}

// desktopMouse moves, clicks or scrolls the pointer.
func (a *app) desktopMouse(ctx context.Context, in tools.DesktopMouseInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	act, err := desktop.NormalizeMouseAction(desktop.MouseAction{
		Action: in.Action,
		X:      in.X,
		Y:      in.Y,
		Button: in.Button,
		Count:  in.Count,
		Amount: in.Amount,
	})
	if err != nil {
		return toolText("", err)
	}
	if err := desktop.Mouse(ctx, act); err != nil {
		return toolText("", err)
	}
	switch act.Action {
	case "move":
		return fmt.Sprintf("Moved the pointer to (%d, %d).", act.X, act.Y), nil
	case "click":
		if act.Count > 1 {
			return fmt.Sprintf("Clicked %d times with the %s button at (%d, %d).", act.Count, act.Button, act.X, act.Y), nil
		}
		return fmt.Sprintf("Clicked the %s button at (%d, %d).", act.Button, act.X, act.Y), nil
	default:
		dir, amount := "up", act.Amount
		if amount < 0 {
			dir, amount = "down", -amount
		}
		return fmt.Sprintf("Scrolled %s %d notches at (%d, %d).", dir, amount, act.X, act.Y), nil
	}
}

// desktopKeyboard types text or presses one key chord in the focused window.
func (a *app) desktopKeyboard(ctx context.Context, in tools.DesktopKeyboardInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	act, err := desktop.NormalizeKeyAction(desktop.KeyAction{Action: in.Action, Text: in.Text, Keys: in.Keys})
	if err != nil {
		return toolText("", err)
	}
	if err := desktop.Keyboard(ctx, act); err != nil {
		return toolText("", err)
	}
	if act.Action == "key" {
		return fmt.Sprintf("Pressed %s.", act.Keys), nil
	}
	return fmt.Sprintf("Typed %d characters.", utf8.RuneCountInString(act.Text)), nil
}

// describeDesktopCall says a desktop tool call the way a step reads, or
// reports false when name is not a desktop tool.
func describeDesktopCall(name, args string) (lead, strong, tail string, ok bool) {
	if !policy.IsDesktopTool(name) {
		return "", "", "", false
	}
	var in struct {
		Action string `json:"action"`
		Text   string `json:"text"`
		Keys   string `json:"keys"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch name {
	case "desktop_screenshot":
		return tr("Took", "截取"), tr(" a desktop screenshot", "桌面截图"), "", true
	case "desktop_windows":
		return tr("Listed", "列出"), tr(" the desktop windows", "桌面窗口"), "", true
	case "desktop_focus":
		return tr("Focused", "聚焦"), tr(" a window", "窗口"), "", true
	case "desktop_mouse":
		switch action {
		case "move":
			return tr("Moved", "移动"), tr(" the mouse", "鼠标"), "", true
		case "click":
			return tr("Clicked", "点击"), tr(" the mouse", "鼠标"), "", true
		case "scroll":
			return tr("Scrolled", "滚动"), tr(" the mouse wheel", "鼠标滚轮"), "", true
		}
		return tr("Used", "操作"), tr(" the mouse", "鼠标"), "", true
	case "desktop_keyboard":
		if action == "key" {
			if keys := oneLineText(in.Keys, 40); keys != "" {
				return tr("Pressed ", "按下 "), keys, "", true
			}
			return tr("Pressed", "按下"), tr(" a key", "按键"), "", true
		}
		if text := oneLineText(in.Text, 40); text != "" {
			return tr("Typed ", "输入 "), text, "", true
		}
		return tr("Used", "操作"), tr(" the keyboard", "键盘"), "", true
	}
	return "", "", "", false
}
