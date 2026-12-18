package desktop

import (
	"os"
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

// TestNormalizeUIAAction checks defaults and bounds of desktop_uia.
func TestNormalizeUIAAction(t *testing.T) {
	a, err := NormalizeUIAAction(UIAAction{Action: "snapshot"})
	if err != nil || a.MaxElements != 80 || a.Depth != 4 {
		t.Fatalf("snapshot defaults = %+v, %v", a, err)
	}
	if _, err := NormalizeUIAAction(UIAAction{Action: "find"}); err == nil {
		t.Error("find without name was accepted")
	}
	if _, err := NormalizeUIAAction(UIAAction{Action: "invoke"}); err == nil {
		t.Error("invoke without ref was accepted")
	}
	if _, err := NormalizeUIAAction(UIAAction{Action: "set_value", Ref: "u1", Text: strings.Repeat("a", 4001)}); err == nil {
		t.Error("set_value over 4000 characters was accepted")
	}
	w, err := NormalizeUIAAction(UIAAction{Action: "wait_for", Name: "Save"})
	if err != nil || w.TimeoutMS != 5000 || w.Depth != 8 {
		t.Fatalf("wait_for defaults = %+v, %v", w, err)
	}
	if _, err := NormalizeUIAAction(UIAAction{Action: "snapshot", MaxElements: 301}); err == nil {
		t.Error("snapshot max_elements 301 was accepted")
	}
	if _, err := NormalizeUIAAction(UIAAction{Action: "tap"}); err == nil {
		t.Error("unknown uia action was accepted")
	}
}

// TestNormalizeWindowAction checks desktop_window's argument rules.
func TestNormalizeWindowAction(t *testing.T) {
	if _, err := NormalizeWindowAction(WindowAction{Action: "monitors"}); err != nil {
		t.Errorf("monitors rejected: %v", err)
	}
	if _, err := NormalizeWindowAction(WindowAction{Action: "move"}); err == nil {
		t.Error("move without id was accepted")
	}
	if _, err := NormalizeWindowAction(WindowAction{Action: "resize", ID: 1, W: 50, H: 300}); err == nil {
		t.Error("resize below the minimum was accepted")
	}
	if _, err := NormalizeWindowAction(WindowAction{Action: "resize", ID: 1, W: 800, H: 600}); err != nil {
		t.Errorf("resize rejected: %v", err)
	}
	if _, err := NormalizeWindowAction(WindowAction{Action: "shake", ID: 1}); err == nil {
		t.Error("unknown window action was accepted")
	}
}

// TestNormalizeClipboardAction checks desktop_clipboard's argument rules.
func TestNormalizeClipboardAction(t *testing.T) {
	for _, action := range []string{"get", "set", "clear"} {
		if _, err := NormalizeClipboardAction(ClipboardAction{Action: action}); err != nil {
			t.Errorf("%s rejected: %v", action, err)
		}
	}
	if _, err := NormalizeClipboardAction(ClipboardAction{Action: "set", Text: strings.Repeat("a", 20001)}); err == nil {
		t.Error("clipboard text over 20000 characters was accepted")
	}
	if _, err := NormalizeClipboardAction(ClipboardAction{Action: "paste"}); err == nil {
		t.Error("unknown clipboard action was accepted")
	}
}

// TestNormalizeProcAction checks desktop_procs' argument rules and the
// processes it refuses to end.
func TestNormalizeProcAction(t *testing.T) {
	a, err := NormalizeProcAction(ProcAction{Action: "list"})
	if err != nil || a.Limit != 30 {
		t.Fatalf("list defaults = %+v, %v", a, err)
	}
	if _, err := NormalizeProcAction(ProcAction{Action: "list", Limit: 201}); err == nil {
		t.Error("limit 201 was accepted")
	}
	if _, err := NormalizeProcAction(ProcAction{Action: "kill"}); err == nil {
		t.Error("kill without pid was accepted")
	}
	if _, err := NormalizeProcAction(ProcAction{Action: "kill", PID: 4}); err == nil {
		t.Error("killing pid 4 was accepted")
	}
	if _, err := NormalizeProcAction(ProcAction{Action: "kill", PID: uint32(os.Getpid())}); err == nil {
		t.Error("killing yy's own process was accepted")
	}
	if _, err := NormalizeProcAction(ProcAction{Action: "kill", PID: 12345}); err != nil {
		t.Errorf("ordinary kill rejected: %v", err)
	}
	if _, err := NormalizeProcAction(ProcAction{Action: "start"}); err == nil {
		t.Error("unknown process action was accepted")
	}
}
