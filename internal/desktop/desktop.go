// Package desktop drives the Windows desktop the way a person does: it takes
// a picture of the screen, lists and focuses windows, and moves the mouse or
// types keys through the Win32 input queue. It is the low-level half of yy's
// computer-use tools; approval, red lines and the model-facing text live in
// internal/app and internal/approval.
//
// Every function honours ctx between steps, so stopping a turn (the Stop
// button or the system-wide stop key) interrupts a long paste or scroll.
package desktop

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupported is returned on systems other than Windows, where yy has no
// desktop control.
var ErrUnsupported = errors.New("desktop control is only available on Windows")

// Window is one visible top-level window, as desktop_windows lists it.
type Window struct {
	ID        uintptr `json:"id"`
	Title     string  `json:"title"`
	Class     string  `json:"class"`
	X         int     `json:"x"`
	Y         int     `json:"y"`
	W         int     `json:"w"`
	H         int     `json:"h"`
	Focused   bool    `json:"focused,omitempty"`
	Minimized bool    `json:"minimized,omitempty"`
}

// MouseAction is one desktop_mouse call: move the pointer, click a button
// (optionally at a point), or turn the wheel.
type MouseAction struct {
	Action string // "move", "click" or "scroll"
	X      int
	Y      int
	Button string // "left" (default), "right" or "middle"
	Count  int    // clicks for "click", 1-3 (default 1)
	Amount int    // wheel notches for "scroll", positive is up
}

// KeyAction is one desktop_keyboard call: type text or press a key chord.
type KeyAction struct {
	Action string // "type" or "key"
	Text   string
	Keys   string // e.g. "ctrl+c", "enter", "alt+tab"
}

// Supported reports whether desktop control is available on this system.
func Supported() bool { return supported() }

// keyNames maps the key names accepted in a chord to their virtual-key code.
var keyNames = map[string]uint16{
	"enter": 0x0D, "return": 0x0D, "tab": 0x09, "esc": 0x1B, "escape": 0x1B,
	"space": 0x20, "backspace": 0x08, "delete": 0x2E, "del": 0x2E,
	"insert": 0x2D, "ins": 0x2D, "home": 0x24, "end": 0x23,
	"pageup": 0x21, "pgup": 0x21, "pagedown": 0x22, "pgdn": 0x22,
	"up": 0x26, "down": 0x28, "left": 0x25, "right": 0x27,
	"capslock": 0x14, "printscreen": 0x2C, "pause": 0x13,
	"f1": 0x70, "f2": 0x71, "f3": 0x72, "f4": 0x73, "f5": 0x74, "f6": 0x75,
	"f7": 0x76, "f8": 0x77, "f9": 0x78, "f10": 0x79, "f11": 0x7A, "f12": 0x7B,
}

// modifierKeys maps chord modifiers to their virtual-key code, in the order
// they are pressed down.
var modifierKeys = map[string]uint16{
	"ctrl": 0x11, "control": 0x11, "alt": 0x12, "shift": 0x10,
	"win": 0x5B, "meta": 0x5B, "super": 0x5B,
}

// chord is a parsed key chord: modifiers held while one key is pressed.
type chord struct {
	Mods []uint16
	Key  uint16
	Name string
}

// parseChord parses "ctrl+shift+s", "enter" or "alt+f4". Exactly one
// non-modifier key is required, and letters/digits are case-insensitive.
func parseChord(s string) (chord, error) {
	parts := strings.Split(strings.TrimSpace(s), "+")
	if len(parts) == 0 || strings.TrimSpace(s) == "" {
		return chord{}, errors.New("keys is empty; use a chord like ctrl+c or a key like enter")
	}
	var c chord
	seen := map[uint16]bool{}
	keySet := false
	for _, raw := range parts {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			return chord{}, fmt.Errorf("invalid key chord %q", s)
		}
		if vk, ok := modifierKeys[name]; ok {
			if !seen[vk] {
				seen[vk] = true
				c.Mods = append(c.Mods, vk)
			}
			continue
		}
		if keySet {
			return chord{}, fmt.Errorf("key chord %q has more than one non-modifier key", s)
		}
		vk, ok := keyNames[name]
		if !ok {
			if r := []rune(name); len(r) == 1 {
				switch {
				case r[0] >= 'a' && r[0] <= 'z':
					vk = uint16(r[0] - 'a' + 'A')
				case r[0] >= '0' && r[0] <= '9':
					vk = uint16(r[0])
				default:
					vk, ok = vkForChar(r[0])
					if !ok {
						return chord{}, fmt.Errorf("unknown key %q in chord %q", raw, s)
					}
				}
			} else {
				return chord{}, fmt.Errorf("unknown key %q in chord %q", raw, s)
			}
		}
		c.Key = vk
		c.Name = name
		keySet = true
	}
	if !keySet {
		return chord{}, fmt.Errorf("key chord %q has no key besides modifiers", s)
	}
	return c, nil
}

// NormalizeButton returns the canonical mouse button name ("left", "right"
// or "middle"), defaulting to left.
func NormalizeButton(b string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(b)) {
	case "", "left", "l":
		return "left", nil
	case "right", "r":
		return "right", nil
	case "middle", "m":
		return "middle", nil
	}
	return "", fmt.Errorf("unknown mouse button %q; use left, right or middle", b)
}

// NormalizeMouseAction validates and defaults a desktop_mouse action.
func NormalizeMouseAction(a MouseAction) (MouseAction, error) {
	a.Action = strings.ToLower(strings.TrimSpace(a.Action))
	switch a.Action {
	case "move", "click", "scroll":
	case "":
		return a, errors.New("action is required: move, click or scroll")
	default:
		return a, fmt.Errorf("unknown mouse action %q; use move, click or scroll", a.Action)
	}
	btn, err := NormalizeButton(a.Button)
	if err != nil {
		return a, err
	}
	a.Button = btn
	if a.Action == "click" {
		if a.Count == 0 {
			a.Count = 1
		}
		if a.Count < 1 || a.Count > 3 {
			return a, fmt.Errorf("count must be 1-3, got %d", a.Count)
		}
	}
	if a.Action == "scroll" {
		if a.Amount == 0 {
			return a, errors.New("scroll needs a non-zero amount (wheel notches, positive is up)")
		}
		if a.Amount < -20 || a.Amount > 20 {
			return a, fmt.Errorf("scroll amount must be -20 to 20, got %d", a.Amount)
		}
	}
	return a, nil
}

// NormalizeKeyAction validates a desktop_keyboard action.
func NormalizeKeyAction(a KeyAction) (KeyAction, error) {
	a.Action = strings.ToLower(strings.TrimSpace(a.Action))
	switch a.Action {
	case "type":
		if a.Text == "" {
			return a, errors.New("type needs text")
		}
		if n := len([]rune(a.Text)); n > 2000 {
			return a, fmt.Errorf("text is %d characters; at most 2000 can be typed at once", n)
		}
	case "key":
		if _, err := parseChord(a.Keys); err != nil {
			return a, err
		}
	case "":
		return a, errors.New("action is required: type or key")
	default:
		return a, fmt.Errorf("unknown keyboard action %q; use type or key", a.Action)
	}
	return a, nil
}
