package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestEditorTabTopPaddingMatchesSides checks the editor tab's content has
// the same gap at the top as at the left: the 8 DIP padding on every side,
// not a flush top edge.
func TestEditorTabTopPaddingMatchesSides(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	a.loadDoc("", "hello\nworld")
	tt.Frame()
	tt.Frame()

	var ed ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Name == "Editor" {
			ed = ai.Bounds
		}
	}
	if ed.W == 0 || ed.H == 0 {
		t.Fatalf("no editor in the panel: %q", tt.Texts())
	}
	// The panel sits at the window's right edge; its content starts under
	// the 48 DIP tab bar, its 1 DIP divider, the 38 DIP document row and
	// its 1 DIP divider.
	panelLeft := float32(1200) - a.panelW.Peek()
	left := ed.X - panelLeft
	top := ed.Y - (48 + 1 + 38 + 1)
	t.Logf("editor bounds %+v: left inset %.1f, top inset %.1f", ed, left, top)
	if left < 8 || top < 8 {
		t.Fatalf("editor insets = left %.1f top %.1f, want at least 8 DIP on both", left, top)
	}
	if d := top - left; d < -1.5 || d > 1.5 {
		t.Fatalf("editor top inset %.1f differs from left inset %.1f, want the same padding on every side", top, left)
	}

	// The image view of the same tab keeps the same gap around the picture.
	imgPath := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(imgPath, testPNG(t, 64, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(imgPath)
	tt.Frame()
	tt.Frame()
	for _, ai := range tt.AccessAll() {
		if ai.Role != ui.RoleImage {
			continue
		}
		imgLeft := ai.Bounds.X - panelLeft
		imgTop := ai.Bounds.Y - (48 + 1 + 38 + 1)
		if imgLeft < 8 || imgTop < 8 {
			t.Fatalf("image insets = left %.1f top %.1f, want at least 8 DIP on both", imgLeft, imgTop)
		}
		if d := imgTop - imgLeft; d < -1.5 || d > 1.5 {
			t.Fatalf("image top inset %.1f differs from left inset %.1f, want the same padding on every side", imgTop, imgLeft)
		}
		return
	}
	t.Log("no accessible image node to measure the image view's insets")
}

// TestDiffCompareButtonIsIconLeftOfViewSwitch checks the Changes tab's
// compare action is an icon button with a tooltip, sitting on the top bar
// just left of the split/unified view switch, and hidden while a comparison
// is under way.
func TestDiffCompareButtonIsIconLeftOfViewSwitch(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(note, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit1, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "one", "new_text": "ONE"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: string(edit1)}},
		modelTurn{text: "edited"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "edit it")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()

	access := func(name string) (ui.AccessInfo, bool) {
		t.Helper()
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleButton && ai.Name == name {
				return ai, true
			}
		}
		return ui.AccessInfo{}, false
	}
	cmp, ok := access("Compare versions…")
	if !ok {
		t.Fatalf("no compare button in the Changes header: %q", tt.Texts())
	}
	toggle, ok := access("Split view")
	if !ok {
		toggle, ok = access("Unified view")
	}
	if !ok {
		t.Fatalf("no view switch in the Changes header: %q", tt.Texts())
	}
	if cmp.Description != "Compare versions…" {
		t.Fatalf("compare tooltip = %q, want Compare versions…", cmp.Description)
	}
	if cmp.Bounds.W > 32 || cmp.Bounds.H > 32 {
		t.Fatalf("compare button %+v is larger than an icon button, want icon-only", cmp.Bounds)
	}
	if cmp.Bounds.X+cmp.Bounds.W > toggle.Bounds.X {
		t.Fatalf("compare button %+v is not left of the view switch %+v", cmp.Bounds, toggle.Bounds)
	}
	if d := (cmp.Bounds.Y + cmp.Bounds.H/2) - (toggle.Bounds.Y + toggle.Bounds.H/2); d < -2 || d > 2 {
		t.Fatalf("compare button centre is %.1f off the view switch's row", d)
	}
	if err := tt.Click("Compare versions…"); err != nil {
		t.Fatalf("compare button is not clickable: %v", err)
	}
	tt.Frame()
	if !a.diffCmpSig().Peek().Picking() {
		t.Fatal("pressing the compare icon did not start picking a version")
	}
	if _, still := access("Compare versions…"); still {
		t.Fatal("the compare button stayed on the header while picking")
	}
}
