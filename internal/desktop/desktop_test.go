package desktop

import (
	"strings"
	"testing"
)

// TestParseChord checks the chord syntax desktop_keyboard accepts.
func TestParseChord(t *testing.T) {
	cases := []struct {
		in      string
		mods    int
		key     uint16
		wantErr bool
	}{
		{"enter", 0, 0x0D, false},
		{"Enter", 0, 0x0D, false},
		{"ctrl+c", 1, 'C', false},
		{"Ctrl+Shift+S", 2, 'S', false},
		{"alt+tab", 1, 0x09, false},
		{"win+r", 1, 'R', false},
		{"ctrl+alt+delete", 2, 0x2E, false},
		{"f5", 0, 0x74, false},
		{"up", 0, 0x26, false},
		{"ctrl+ctrl+a", 1, 'A', false},
		{"", 0, 0, true},
		{"ctrl", 0, 0, true},
		{"ctrl+a+b", 0, 0, true},
		{"ctrl+nope", 0, 0, true},
		{"ctrl+", 0, 0, true},
	}
	for _, tc := range cases {
		c, err := parseChord(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseChord(%q) = %+v, want error", tc.in, c)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseChord(%q) failed: %v", tc.in, err)
			continue
		}
		if len(c.Mods) != tc.mods || c.Key != tc.key {
			t.Errorf("parseChord(%q) = mods %v key %#x, want %d mods key %#x", tc.in, c.Mods, c.Key, tc.mods, tc.key)
		}
	}
}

// TestNormalizeMouseAction checks defaults and bounds of desktop_mouse.
func TestNormalizeMouseAction(t *testing.T) {
	a, err := NormalizeMouseAction(MouseAction{Action: "click", X: 10, Y: 20})
	if err != nil || a.Button != "left" || a.Count != 1 {
		t.Fatalf("click defaults = %+v, %v", a, err)
	}
	if _, err := NormalizeMouseAction(MouseAction{Action: "click", Count: 4}); err == nil {
		t.Error("count 4 was accepted")
	}
	if _, err := NormalizeMouseAction(MouseAction{Action: "scroll"}); err == nil {
		t.Error("scroll with amount 0 was accepted")
	}
	if _, err := NormalizeMouseAction(MouseAction{Action: "scroll", Amount: 21}); err == nil {
		t.Error("scroll amount 21 was accepted")
	}
	if _, err := NormalizeMouseAction(MouseAction{Action: "move", Button: "side"}); err == nil {
		t.Error("unknown button was accepted")
	}
	if _, err := NormalizeMouseAction(MouseAction{}); err == nil {
		t.Error("missing action was accepted")
	}
}

// TestNormalizeKeyAction checks desktop_keyboard's argument rules.
func TestNormalizeKeyAction(t *testing.T) {
	if _, err := NormalizeKeyAction(KeyAction{Action: "type"}); err == nil {
		t.Error("empty text was accepted")
	}
	if _, err := NormalizeKeyAction(KeyAction{Action: "type", Text: strings.Repeat("a", 2001)}); err == nil {
		t.Error("text over 2000 characters was accepted")
	}
	if _, err := NormalizeKeyAction(KeyAction{Action: "type", Text: "hello"}); err != nil {
		t.Errorf("plain text rejected: %v", err)
	}
	if _, err := NormalizeKeyAction(KeyAction{Action: "key", Keys: "ctrl+c"}); err != nil {
		t.Errorf("ctrl+c rejected: %v", err)
	}
	if _, err := NormalizeKeyAction(KeyAction{Action: "key", Keys: "nope"}); err == nil {
		t.Error("unknown key was accepted")
	}
	if _, err := NormalizeKeyAction(KeyAction{Action: "jump"}); err == nil {
		t.Error("unknown action was accepted")
	}
}

// TestNormalizeButton checks the button names.
func TestNormalizeButton(t *testing.T) {
	for in, want := range map[string]string{"": "left", "left": "left", "Right": "right", "m": "middle"} {
		got, err := NormalizeButton(in)
		if err != nil || got != want {
			t.Errorf("NormalizeButton(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeButton("side"); err == nil {
		t.Error("side was accepted")
	}
}
