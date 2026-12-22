package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWebReloadReopensAddressWithoutView clicks the web tab's reload button
// before the web view exists: the address is opened again, which makes the
// view, instead of the click going nowhere.
func TestWebReloadReopensAddressWithoutView(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tabWeb)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	// The start page shows the address bar and its reload button.
	a.webAddr.Set("http://127.0.0.1:5173/")
	tt.Frame()
	if _, ok := tt.Find("Reload"); !ok {
		t.Fatalf("the web tab has no reload button: %q", tt.Texts())
	}
	if err := tt.Click("Reload"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// There is no window in a test, so the reopened page reports it is not
	// ready yet: proof the address went back through openPage.
	if got := a.webNote.Peek(); got == "" {
		t.Fatal("the reload button did nothing without a view")
	}
	if got := a.webAddr.Peek(); got != "http://127.0.0.1:5173/" {
		t.Fatalf("web address = %q, want the address kept", got)
	}
}
