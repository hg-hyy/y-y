package app

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/desktop"
	"yy/internal/tools"
)

// desktopV1Names lists the UI Automation, window, clipboard and process
// tools in the order they are mounted, after the five base desktop tools.
func desktopV1Names() []string {
	return []string{"desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs"}
}

// desktopV1Tools are the Windows Agent Toolkit v1 tools: UI Automation
// snapshot and ref actions, window control, clipboard text and processes.
// Like the base desktop tools they ask for approval on every call, cannot
// be remembered for the session and honour a cancelled turn.
func desktopV1Tools(a *app) []tool.Tool {
	return []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_uia",
			Description: "Read a window's controls or invoke, set or read one by ref.",
		}, func(ctx context.Context, in tools.DesktopUIAInput) (string, error) {
			return a.desktopUIA(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_window",
			Description: "Move, resize, close, minimize, maximize or restore a window; list monitors.",
		}, func(ctx context.Context, in tools.DesktopWindowInput) (string, error) {
			return a.desktopWindow(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_clipboard",
			Description: "Read, replace or clear the clipboard text.",
		}, func(ctx context.Context, in tools.DesktopClipboardInput) (string, error) {
			return a.desktopClipboard(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "desktop_procs",
			Description: "List running processes or end one.",
		}, func(ctx context.Context, in tools.DesktopProcsInput) (string, error) {
			return a.desktopProcs(ctx, in)
		})),
	}
}

// desktopUIA reads a window's UI Automation tree or acts on one control.
func (a *app) desktopUIA(ctx context.Context, in tools.DesktopUIAInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	act, err := desktop.NormalizeUIAAction(desktop.UIAAction{
		Action:      in.Action,
		Window:      uintptr(in.Window),
		Ref:         in.Ref,
		Name:        in.Name,
		Text:        in.Text,
		MaxElements: in.MaxElements,
		Depth:       in.Depth,
		TimeoutMS:   in.TimeoutMS,
	})
	if err != nil {
		return toolText("", err)
	}
	list, err := desktop.UIA(ctx, act)
	if err != nil {
		return toolText("", err)
	}
	switch act.Action {
	case "snapshot":
		if len(list) == 0 {
			return "The window has no UI Automation controls.", nil
		}
		return fmt.Sprintf("%d controls (use a ref with invoke, set_value or get_value):\n%s", len(list), formatUIAElements(list)), nil
	case "find", "wait_for":
		return fmt.Sprintf("%d controls matched:\n%s", len(list), formatUIAElements(list)), nil
	case "invoke":
		return fmt.Sprintf("Invoked ref %s.", act.Ref), nil
	case "set_value":
		return fmt.Sprintf("Set the value of ref %s (%d characters).", act.Ref, utf8.RuneCountInString(act.Text)), nil
	default: // get_value
		val := ""
		if len(list) > 0 {
			val = list[0].Value
		}
		if val == "" {
			return fmt.Sprintf("Ref %s has no value.", act.Ref), nil
		}
		return fmt.Sprintf("Ref %s value: %s", act.Ref, oneLineText(val, 2000)), nil
	}
}

// formatUIAElements renders the controls desktop_uia reports: one line per
// control with its ref, role, name, value, bounds and state.
func formatUIAElements(list []desktop.UIAElement) string {
	var b strings.Builder
	for _, e := range list {
		b.WriteString(formatUIAElement(e))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatUIAElement(e desktop.UIAElement) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s", e.Ref, e.Role)
	if e.Name != "" {
		fmt.Fprintf(&b, " %q", oneLineText(e.Name, 60))
	}
	if e.AutomationID != "" {
		fmt.Fprintf(&b, " id=%s", oneLineText(e.AutomationID, 40))
	}
	if e.Value != "" {
		fmt.Fprintf(&b, " value=%q", oneLineText(e.Value, 60))
	}
	if e.X != 0 || e.Y != 0 || e.W != 0 || e.H != 0 {
		fmt.Fprintf(&b, " @(%d,%d) %dx%d", e.X, e.Y, e.W, e.H)
	}
	if !e.Enabled {
		b.WriteString(" [disabled]")
	}
	if e.Offscreen {
		b.WriteString(" [offscreen]")
	}
	return b.String()
}

// desktopWindow moves, resizes, closes, minimizes, maximizes or restores a
// window, or lists the monitors.
func (a *app) desktopWindow(ctx context.Context, in tools.DesktopWindowInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	act, err := desktop.NormalizeWindowAction(desktop.WindowAction{
		Action: in.Action,
		ID:     uintptr(in.ID),
		X:      in.X,
		Y:      in.Y,
		W:      in.W,
		H:      in.H,
	})
	if err != nil {
		return toolText("", err)
	}
	mons, err := desktop.WindowControl(ctx, act)
	if err != nil {
		return toolText("", err)
	}
	switch act.Action {
	case "monitors":
		return formatMonitors(mons), nil
	case "move":
		return fmt.Sprintf("Moved window #%d to (%d, %d).", act.ID, act.X, act.Y), nil
	case "resize":
		return fmt.Sprintf("Resized window #%d to %dx%d.", act.ID, act.W, act.H), nil
	case "close":
		return fmt.Sprintf("Asked window #%d to close.", act.ID), nil
	case "minimize":
		return fmt.Sprintf("Minimized window #%d.", act.ID), nil
	case "maximize":
		return fmt.Sprintf("Maximized window #%d.", act.ID), nil
	default: // restore
		return fmt.Sprintf("Restored window #%d.", act.ID), nil
	}
}

// formatMonitors renders the monitor list: bounds, work area, primary flag.
func formatMonitors(list []desktop.Monitor) string {
	if len(list) == 0 {
		return "No monitors were found."
	}
	var b strings.Builder
	if len(list) == 1 {
		b.WriteString("1 monitor:\n")
	} else {
		fmt.Fprintf(&b, "%d monitors:\n", len(list))
	}
	for i, m := range list {
		tag := ""
		if m.Primary {
			tag = " [primary]"
		}
		fmt.Fprintf(&b, "monitor %d%s: (%d,%d) %dx%d, work area (%d,%d) %dx%d\n",
			i+1, tag, m.X, m.Y, m.W, m.H, m.WorkX, m.WorkY, m.WorkW, m.WorkH)
	}
	return strings.TrimRight(b.String(), "\n")
}

// desktopClipboard reads, replaces or clears the clipboard text.
func (a *app) desktopClipboard(ctx context.Context, in tools.DesktopClipboardInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	act, err := desktop.NormalizeClipboardAction(desktop.ClipboardAction{Action: in.Action, Text: in.Text})
	if err != nil {
		return toolText("", err)
	}
	text, err := desktop.Clipboard(ctx, act)
	if err != nil {
		return toolText("", err)
	}
	switch act.Action {
	case "get":
		if text == "" {
			return "The clipboard has no text.", nil
		}
		return text, nil
	case "set":
		return fmt.Sprintf("Copied %d characters to the clipboard.", utf8.RuneCountInString(text)), nil
	default: // clear
		return "Cleared the clipboard.", nil
	}
}

// desktopProcs lists running processes or ends one.
func (a *app) desktopProcs(ctx context.Context, in tools.DesktopProcsInput) (string, error) {
	if err := desktopReady(); err != nil {
		return toolText("", err)
	}
	if in.PID > math.MaxUint32 {
		return toolText("", fmt.Errorf("pid %d is out of range", in.PID))
	}
	act, err := desktop.NormalizeProcAction(desktop.ProcAction{
		Action: in.Action,
		PID:    uint32(in.PID),
		Name:   in.Name,
		Limit:  in.Limit,
	})
	if err != nil {
		return toolText("", err)
	}
	list, err := desktop.Procs(ctx, act)
	if err != nil {
		return toolText("", err)
	}
	if act.Action == "kill" {
		return fmt.Sprintf("Ended process %d.", act.PID), nil
	}
	return formatProcesses(list, act), nil
}

// formatProcesses renders the process list: one line per process with its
// pid and image name.
func formatProcesses(list []desktop.Process, act desktop.ProcAction) string {
	if len(list) == 0 {
		if act.Name != "" {
			return fmt.Sprintf("No running process has a name containing %q.", act.Name)
		}
		return "No running processes were found."
	}
	var b strings.Builder
	if len(list) == 1 {
		b.WriteString("1 process")
	} else {
		fmt.Fprintf(&b, "%d processes", len(list))
	}
	if len(list) >= act.Limit {
		fmt.Fprintf(&b, " (first %d; raise limit for more)", act.Limit)
	}
	b.WriteString(":\n")
	for _, p := range list {
		fmt.Fprintf(&b, "%d %s\n", p.PID, p.Name)
	}
	return strings.TrimRight(b.String(), "\n")
}
