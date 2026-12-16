package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestToggleButtonStaysPut measures the toggle in both states: it must not
// move as the sidebar opens and closes.
func TestToggleButtonStaysPut(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	open, ok := tt.AccessNamed("Hide chats")
	if !ok {
		t.Fatal("no toggle while open")
	}
	if err := tt.Click("Hide chats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	shut, ok := tt.AccessNamed("Show chats")
	if !ok {
		t.Fatal("no toggle while shut")
	}
	t.Logf("open x=%.1f y=%.1f w=%.1f h=%.1f", open.Bounds.X, open.Bounds.Y, open.Bounds.W, open.Bounds.H)
	t.Logf("shut x=%.1f y=%.1f w=%.1f h=%.1f", shut.Bounds.X, shut.Bounds.Y, shut.Bounds.W, shut.Bounds.H)
	if open.Bounds.X != shut.Bounds.X || open.Bounds.Y != shut.Bounds.Y {
		t.Errorf("the toggle moved: open %v,%v shut %v,%v", open.Bounds.X, open.Bounds.Y, shut.Bounds.X, shut.Bounds.Y)
	}
}
