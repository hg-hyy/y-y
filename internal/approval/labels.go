package approval

import (
	"fmt"
	"strings"
)

// String names the verdict for tests and logs.
func (v Verdict) String() string {
	switch v {
	case Allow:
		return "allow"
	case Ask:
		return "ask"
	case Deny:
		return "deny"
	}
	return "unknown"
}

// scriptLabel is the approval dialog's one-line call for run_script: the
// first line of the snippet, not the whole script.
func scriptLabel(args map[string]string) string {
	if s := oneLine(args["script"], 100); s != "" {
		return "run_script " + s
	}
	return "run_script"
}

// scriptDetail is the sentence under a run_script call in the approval dialog.
func scriptDetail(args map[string]string) string {
	if s := oneLine(args["script"], 200); s != "" {
		return "Runs this read-only JavaScript over the workspace; only what it prints comes back: " + s
	}
	return "Runs a read-only JavaScript snippet over the workspace; only what it prints comes back."
}

// oneLine squashes whitespace and cuts a long value to max runes.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// browserTarget names the element a browser_click or browser_type call acts
// on: its CSS selector, or its snapshot ref as #N.
func browserTarget(args map[string]string, ref int) string {
	if s := oneLine(args["selector"], 80); s != "" {
		return s
	}
	if ref > 0 {
		return fmt.Sprintf("#%d", ref)
	}
	return ""
}

// desktopLabel is the approval dialog's one-line call for a desktop tool:
// the action and where it happens, not the raw JSON.
func desktopLabel(c Call) string {
	args := c.args()
	switch c.Name {
	case "desktop_focus":
		if id := c.num("id"); id != 0 {
			return fmt.Sprintf("desktop_focus #%d", id)
		}
		return "desktop_focus"
	case "desktop_mouse":
		action := strings.ToLower(oneLine(args["action"], 20))
		if action == "" {
			action = "mouse"
		}
		label := "desktop_mouse " + action
		if button := oneLine(args["button"], 20); button != "" && action == "click" {
			label += " " + button
		}
		return fmt.Sprintf("%s (%d,%d)", label, c.num("x"), c.num("y"))
	case "desktop_keyboard":
		if strings.EqualFold(strings.TrimSpace(args["action"]), "key") {
			if keys := oneLine(args["keys"], 60); keys != "" {
				return "desktop_keyboard " + keys
			}
			return "desktop_keyboard key"
		}
		if text := oneLine(args["text"], 80); text != "" {
			return "desktop_keyboard type " + text
		}
		return "desktop_keyboard type"
	case "desktop_uia":
		action := strings.ToLower(oneLine(args["action"], 20))
		if action == "" {
			action = "uia"
		}
		label := "desktop_uia " + action
		if ref := oneLine(args["ref"], 20); ref != "" {
			label += " " + ref
		} else if name := oneLine(args["name"], 40); name != "" {
			label += " " + name
		}
		if action == "set_value" {
			if text := oneLine(args["text"], 40); text != "" {
				label += " " + text
			}
		}
		return label
	case "desktop_window":
		action := strings.ToLower(oneLine(args["action"], 20))
		if action == "" {
			action = "window"
		}
		if action == "monitors" {
			return "desktop_window monitors"
		}
		if id := c.num("id"); id != 0 {
			return fmt.Sprintf("desktop_window %s #%d", action, id)
		}
		return "desktop_window " + action
	case "desktop_clipboard":
		action := strings.ToLower(oneLine(args["action"], 20))
		if action == "" {
			action = "clipboard"
		}
		if action == "set" {
			if text := oneLine(args["text"], 60); text != "" {
				return "desktop_clipboard set " + text
			}
		}
		return "desktop_clipboard " + action
	case "desktop_procs":
		action := strings.ToLower(oneLine(args["action"], 20))
		if action == "" {
			action = "list"
		}
		if action == "kill" {
			if pid := c.num("pid"); pid != 0 {
				return fmt.Sprintf("desktop_procs kill %d", pid)
			}
			return "desktop_procs kill"
		}
		if name := oneLine(args["name"], 40); name != "" {
			return "desktop_procs list " + name
		}
		return "desktop_procs list"
	}
	return c.Name
}

// desktopDetail is the sentence under a desktop call in the approval dialog.
func desktopDetail(c Call) string {
	name := c.Name
	args := c.args()
	switch name {
	case "desktop_screenshot":
		return "Takes a picture of this computer's screen and shows it to the model."
	case "desktop_windows":
		return "Lists the visible windows on this computer's desktop."
	case "desktop_focus":
		return "Brings a window on this computer to the front."
	case "desktop_mouse":
		return "Moves, clicks or scrolls the mouse on this computer's desktop."
	case "desktop_keyboard":
		if strings.EqualFold(strings.TrimSpace(args["action"]), "key") {
			if keys := oneLine(args["keys"], 80); keys != "" {
				return "Presses " + keys + " on this computer."
			}
			return "Presses a key on this computer."
		}
		if text := oneLine(args["text"], 120); text != "" {
			return "Types " + text + " into the focused window on this computer."
		}
		return "Types into the focused window on this computer."
	case "desktop_uia":
		action := strings.ToLower(strings.TrimSpace(args["action"]))
		switch action {
		case "invoke":
			return "Clicks a control in another program's window through UI Automation."
		case "set_value":
			if text := oneLine(args["text"], 120); text != "" {
				return "Sets a control's value to " + text + " in another program's window."
			}
			return "Sets a control's value in another program's window."
		case "get_value":
			return "Reads a control's value from another program's window."
		case "wait_for":
			return "Waits for a control to appear in another program's window."
		}
		return "Reads the controls of another program's window through UI Automation."
	case "desktop_window":
		action := strings.ToLower(strings.TrimSpace(args["action"]))
		switch action {
		case "close":
			return "Asks a window on this computer to close (it may ask to save first)."
		case "move", "resize":
			return "Moves or resizes a window on this computer."
		case "minimize", "maximize", "restore":
			return "Changes how a window on this computer is shown."
		case "monitors":
			return "Lists this computer's monitors and their work areas."
		}
		return "Changes a window on this computer."
	case "desktop_clipboard":
		action := strings.ToLower(strings.TrimSpace(args["action"]))
		switch action {
		case "set":
			if text := oneLine(args["text"], 120); text != "" {
				return "Replaces the text on this computer's clipboard with " + text + "."
			}
			return "Replaces the text on this computer's clipboard."
		case "clear":
			return "Clears the text on this computer's clipboard."
		}
		return "Reads the text on this computer's clipboard."
	case "desktop_procs":
		if strings.EqualFold(strings.TrimSpace(args["action"]), "kill") {
			if pid := c.num("pid"); pid != 0 {
				return fmt.Sprintf("Ends process %d on this computer, discarding its unsaved work.", pid)
			}
			return "Ends a process on this computer, discarding its unsaved work."
		}
		return "Lists the running processes on this computer."
	}
	return "Uses the desktop on this computer."
}
