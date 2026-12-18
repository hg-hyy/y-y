//go:build windows && (amd64 || arm64)

package desktop

import (
	"bytes"
	"context"
	"image/png"
	"strings"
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

// TestWindowControlMonitors lists the monitors, which is read-only.
func TestWindowControlMonitors(t *testing.T) {
	mons, err := WindowControl(context.Background(), WindowAction{Action: "monitors"})
	if err != nil {
		t.Skipf("no desktop session: %v", err)
	}
	if len(mons) == 0 {
		t.Fatal("no monitors were listed")
	}
	primary := 0
	for _, m := range mons {
		if m.W <= 0 || m.H <= 0 {
			t.Errorf("monitor has no area: %+v", m)
		}
		if m.Primary {
			primary++
		}
	}
	if primary != 1 {
		t.Errorf("%d primary monitors, want 1", primary)
	}
}

// TestProcsListsProcesses reads the process list without ending anything.
func TestProcsListsProcesses(t *testing.T) {
	list, err := Procs(context.Background(), ProcAction{Action: "list", Limit: 50})
	if err != nil {
		t.Fatalf("listing processes: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("no processes were listed")
	}
	for _, p := range list {
		if p.Name == "" {
			t.Errorf("process entry is incomplete: %+v", p)
		}
	}
	if len(list) > 50 {
		t.Errorf("limit 50 returned %d processes", len(list))
	}
}

// TestUIAUnknownRef checks the error path of a ref call: a ref that was
// never handed out fails before touching any window.
func TestUIAUnknownRef(t *testing.T) {
	_, err := UIA(context.Background(), UIAAction{Action: "invoke", Ref: "u999999"})
	if err == nil || !strings.Contains(err.Error(), "unknown ref") {
		t.Fatalf("UIA invoke with an unknown ref = %v, want an unknown-ref error", err)
	}
}

// TestUIASnapshotForeground reads the control tree of the foreground window,
// if there is an interactive desktop. It only reads, never acts.
func TestUIASnapshotForeground(t *testing.T) {
	if testing.Short() {
		t.Skip("walks a real window tree")
	}
	ctx := context.Background()
	if ForegroundWindow() == 0 {
		t.Skip("no foreground window")
	}
	list, err := UIA(ctx, UIAAction{Action: "snapshot", MaxElements: 10, Depth: 2})
	if err != nil {
		t.Skipf("UI Automation unavailable: %v", err)
	}
	for _, e := range list {
		if e.Ref == "" || e.Role == "" {
			t.Errorf("control entry is incomplete: %+v", e)
		}
	}
}
