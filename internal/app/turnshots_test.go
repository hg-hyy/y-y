package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestBrowserScreenshotShowsInChat checks that a screenshot a tool took lands
// under the reply as a thumbnail, gets a name of its own when a turn takes
// several, and opens in the panel's preview tab when pressed.
func TestBrowserScreenshotShowsInChat(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.newChat()
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	reply := a.newTurn(false)
	reply.done.Set(true)
	tt.Frame()
	if tt.HasText("Preview browser.png") {
		t.Fatalf("a thumbnail shows before any screenshot: %q", tt.Texts())
	}
	a.addTurnShot(reply, &shot{Data: testPNG(t, 40, 24), MediaType: "image/png", Name: "browser.png", W: 40, H: 24})
	a.addTurnShot(reply, &shot{Data: testPNG(t, 20, 12), MediaType: "image/png", Name: "browser.png", W: 20, H: 12})
	tt.Frame()
	shots := reply.shots.Peek()
	if len(shots) != 2 || shots[0].name != "browser.png" || shots[1].name != "browser-2.png" {
		t.Fatalf("turn shots = %+v, want browser.png and browser-2.png", shots)
	}
	if a.panel.Get() {
		t.Fatal("the panel opened before a thumbnail was pressed")
	}
	if err := tt.Click("Preview browser.png"); err != nil {
		t.Fatalf("the screenshot thumbnail is not clickable: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDoc || a.docImg.Peek() == nil {
		t.Fatalf("pressing the thumbnail left panel=%v tab=%d img=%v", a.panel.Get(), a.panelTab.Peek(), a.docImg.Peek())
	}
	if !tt.HasText("40 × 24") {
		t.Fatalf("the preview does not show the image size: %q", tt.Texts())
	}
	if len(a.docTabs.Peek()) != 1 || a.docTabs.Peek()[0].title != "browser.png" {
		t.Fatalf("tabs = %+v, want one titled browser.png", a.docTabs.Peek())
	}
	if err := tt.Click("Preview browser-2.png"); err != nil {
		t.Fatalf("the second screenshot thumbnail is not clickable: %v", err)
	}
	tt.Frame()
	if len(a.docTabs.Peek()) != 2 {
		t.Fatalf("the second screenshot made %d tabs, want 2", len(a.docTabs.Peek()))
	}
	if !tt.HasText("20 × 12") {
		t.Fatalf("the second preview does not show its size: %q", tt.Texts())
	}
}

// TestReportShotReachesRunContext checks that a tool's screenshot is handed to
// the run's onShot hook, and that a run without one or a picture with no
// bytes is dropped quietly.
func TestReportShotReachesRunContext(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	var got *shot
	rc := &runContext{onShot: func(sh *shot) { got = sh }}
	ctx := context.WithValue(context.Background(), runKey{}, rc)
	sh := &shot{Data: testPNG(t, 8, 6), MediaType: "image/png", Name: "browser.png", W: 8, H: 6}
	a.reportShot(ctx, sh)
	if got != sh {
		t.Fatalf("onShot got %+v, want the screenshot", got)
	}
	got = nil
	a.reportShot(context.Background(), sh)
	a.reportShot(ctx, &shot{Name: "browser.png"})
	a.reportShot(ctx, nil)
	if got != nil {
		t.Fatalf("an empty or contextless shot reached onShot: %+v", got)
	}
}
