//go:build windows && (amd64 || arm64)

package desktop

import (
	"bytes"
	"context"
	"image/png"
	"testing"
)

// TestSupportedOnWindows checks the platform gate.
func TestSupportedOnWindows(t *testing.T) {
	if !Supported() {
		t.Fatal("desktop control should be supported on Windows")
	}
}

// TestWindowsListsVisibleWindows reads the window list without touching
// anything. A machine without an interactive desktop may list nothing.
func TestWindowsListsVisibleWindows(t *testing.T) {
	wins, err := Windows(context.Background())
	if err != nil {
		t.Skipf("no desktop session: %v", err)
	}
	for _, w := range wins {
		if w.ID == 0 || w.Title == "" {
			t.Errorf("window entry is incomplete: %+v", w)
		}
	}
}

// TestFocusUnknownWindow checks the error path: focusing an id that is not a
// window fails and changes nothing.
func TestFocusUnknownWindow(t *testing.T) {
	if err := FocusWindow(context.Background(), 0); err == nil {
		t.Error("focusing window 0 should fail")
	}
}

// TestScreenshotReturnsPNG captures the screen and checks the PNG matches the
// reported size. Skipped when there is no interactive desktop to capture.
func TestScreenshotReturnsPNG(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a real screenshot")
	}
	data, w, h, err := Screenshot(context.Background())
	if err != nil {
		t.Skipf("no screen to capture: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot is not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("PNG is %dx%d, reported %dx%d", b.Dx(), b.Dy(), w, h)
	}
}

// TestInputHonoursCancelledContext checks that no input is sent once the
// context is cancelled, so stopping a turn never clicks or types.
func TestInputHonoursCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Mouse(ctx, MouseAction{Action: "move", X: 1, Y: 1}); err == nil {
		t.Error("Mouse moved with a cancelled context")
	}
	if err := Keyboard(ctx, KeyAction{Action: "type", Text: "x"}); err == nil {
		t.Error("Keyboard typed with a cancelled context")
	}
}
