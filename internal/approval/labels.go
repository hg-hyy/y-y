package approval

import (
	"fmt"
	"strings"
)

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
	}
	return c.Name
}

// desktopDetail is the sentence under a desktop call in the approval dialog.
func desktopDetail(name string, args map[string]string) string {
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
	}
	return "Uses the desktop on this computer."
}
