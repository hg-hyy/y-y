package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsDialogSize keeps the settings sheet at 880x620: ui.Dialog's
// base style caps a panel at 560 wide, so the sheet must lift that cap as
// well as ask for the size.
func TestSettingsDialogSize(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "en"})
	a.openSettingsOn(settingsModelTab)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	save, ok := tt.Find("Save")
	if !ok {
		t.Fatal("the settings dialog has no Save button")
	}
	// Centered: 880 wide spans x 120..1000, so the Save button at the bottom
	// right ends near 982; at 560 wide it ended near 822.
	if save.X+save.W < 940 {
		t.Fatalf("the settings dialog is too narrow: Save ends at %.0f", save.X+save.W)
	}
	// 620 tall spans y 70..690: the Save row sits near the bottom; at 540 it
	// sat near y 610.
	if save.Y < 620 {
		t.Fatalf("the settings dialog is too short: Save at y %.0f", save.Y)
	}
}
