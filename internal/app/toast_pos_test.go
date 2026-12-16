package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestToastShowsAtTheTop checks toasts are placed at the top center of the
// window rather than the framework's default bottom edge.
func TestToastShowsAtTheTop(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	tt.Frame()
	a.toast("Top toast")
	tt.Frame()
	r, ok := tt.Find("Top toast")
	if !ok {
		t.Fatalf("the toast is not shown: %q", tt.Texts())
	}
	if r.Y > 80 {
		t.Fatalf("toast top y = %.1f, want near the top of the window (height %.0f)", r.Y, r.H)
	}
	if r.X < 300 || r.X+r.W > 900 {
		t.Fatalf("toast rect = %+v, want it inside the window", r)
	}
}
