package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// testPNG encodes a w×h solid image as PNG bytes.
func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestPasteImageIsSentToTheModel checks that pasting a PNG into the composer
// makes an attachment rather than text, that it can be removed, and that
// sending carries it to the model as an image content part.
func TestPasteImageIsSentToTheModel(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "I see it"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	raw := testPNG(t, 8, 6)
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if len(a.atts.Peek()) != 1 {
		t.Fatalf("attachments after paste = %d, want 1 (texts %q)", len(a.atts.Peek()), tt.Texts())
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("pasting an image put text in the draft: %q", got)
	}
	if !strings.HasPrefix(a.atts.Peek()[0].name, "pasted-") {
		t.Fatalf("attachment name = %q, want pasted-*.png", a.atts.Peek()[0].name)
	}

	// The remove button drops it before sending; paste again to send.
	if err := tt.Click("Remove image"); err != nil {
		t.Fatalf("click Remove image: %v", err)
	}
	tt.Frame()
	if len(a.atts.Peek()) != 0 {
		t.Fatalf("attachments after remove = %d, want 0", len(a.atts.Peek()))
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if len(a.atts.Peek()) != 1 {
		t.Fatalf("attachments after pasting again = %d, want 1", len(a.atts.Peek()))
	}
	tt.Type("what is this?")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 2)
	if len(a.atts.Peek()) != 0 {
		t.Fatal("attachments were not cleared after sending")
	}

	body := fm.bodyAt(0)
	msgs, _ := body["messages"].([]any)
	want := base64.StdEncoding.EncodeToString(raw)
	var foundImage, foundText bool
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role != "user" {
			continue
		}
		parts, ok := msg["content"].([]any)
		if !ok {
			continue
		}
		for _, p := range parts {
			pm, _ := p.(map[string]any)
			switch pm["type"] {
			case "image_url":
				iu, _ := pm["image_url"].(map[string]any)
				url, _ := iu["url"].(string)
				if strings.HasPrefix(url, "data:image/png;base64,") && strings.HasSuffix(url, want) {
					foundImage = true
				}
			case "text":
				if text, _ := pm["text"].(string); strings.Contains(text, "what is this?") {
					foundText = true
				}
			}
		}
	}
	if !foundImage || !foundText {
		t.Fatalf("request is missing the image or text part: %v", body["messages"])
	}
}

// TestEditorPreviewsImages checks that opening an image in the right panel
// shows it with its size instead of the text editor, that a text file opens
// beside it as another tab, and that switching tabs and closing keep the
// preview and the text straight.
func TestEditorPreviewsImages(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	tt.Frame()

	dir := t.TempDir()
	imgPath := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(imgPath, testPNG(t, 64, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	txtPath := filepath.Join(dir, "note.md")
	if err := os.WriteFile(txtPath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(imgPath)
	tt.Frame()
	if a.docImg.Peek() == nil {
		t.Fatalf("the image was not previewed: %q", tt.Texts())
	}
	if !tt.HasText("64 × 32") {
		t.Fatalf("the preview does not show the image size: %q", tt.Texts())
	}
	if tt.HasText("Preview") {
		t.Fatalf("the text Preview toggle is shown for an image: %q", tt.Texts())
	}
	if len(a.docTabs.Peek()) != 1 || a.docTabs.Peek()[0].img == nil {
		t.Fatal("the image tab was not added")
	}

	// A text file opens in the editor beside it; clicking the image tab
	// brings the preview back.
	a.openFile(txtPath)
	tt.Frame()
	if a.docImg.Peek() != nil || a.docText.Peek() != "hello" {
		t.Fatalf("the text file did not open: img=%v text=%q", a.docImg.Peek(), a.docText.Peek())
	}
	if len(a.docTabs.Peek()) != 2 {
		t.Fatalf("tabs = %d, want 2", len(a.docTabs.Peek()))
	}
	if err := tt.Click("shot.png"); err != nil {
		t.Fatalf("click the image tab: %v", err)
	}
	tt.Frame()
	if a.docImg.Peek() == nil {
		t.Fatal("switching back to the image tab did not preview it")
	}

	// Closing the image tab shows the text document again.
	imgTab := a.docTabs.Peek()[0]
	if imgTab.img == nil {
		imgTab = a.docTabs.Peek()[1]
	}
	a.closeDocTab(imgTab)
	tt.Frame()
	if a.docImg.Peek() != nil || a.docText.Peek() != "hello" {
		t.Fatalf("after closing the image tab: img=%v text=%q", a.docImg.Peek(), a.docText.Peek())
	}
}

// TestImagePreviewZoom checks the image preview's zoom controls: zoom in and
// out step through the levels, the percentage is shown, Fit returns to the
// fitted view, and switching tabs resets the zoom.
func TestImagePreviewZoom(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	tt.Frame()

	dir := t.TempDir()
	imgPath := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(imgPath, testPNG(t, 64, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(imgPath)
	tt.Frame()
	if a.docZoom.Peek() != 0 {
		t.Fatalf("zoom on open = %d, want fit (0)", a.docZoom.Peek())
	}
	if !tt.HasText("Fit") {
		t.Fatalf("the preview does not show Fit: %q", tt.Texts())
	}
	if err := tt.Click("Zoom in"); err != nil {
		t.Fatalf("click Zoom in: %v", err)
	}
	tt.Frame()
	if a.docZoom.Peek() != 100 || !tt.HasText("100%") {
		t.Fatalf("zoom after Zoom in = %d, texts %q, want 100%%", a.docZoom.Peek(), tt.Texts())
	}
	if err := tt.Click("Zoom in"); err != nil {
		t.Fatalf("click Zoom in again: %v", err)
	}
	tt.Frame()
	if a.docZoom.Peek() != 125 {
		t.Fatalf("zoom after second Zoom in = %d, want 125", a.docZoom.Peek())
	}
	if err := tt.Click("Zoom out"); err != nil {
		t.Fatalf("click Zoom out: %v", err)
	}
	tt.Frame()
	if a.docZoom.Peek() != 100 {
		t.Fatalf("zoom after Zoom out = %d, want 100", a.docZoom.Peek())
	}
	if err := tt.Click("Fit to panel"); err != nil {
		t.Fatalf("click Fit to panel: %v", err)
	}
	tt.Frame()
	if a.docZoom.Peek() != 0 {
		t.Fatalf("zoom after Fit = %d, want fit (0)", a.docZoom.Peek())
	}
	if err := tt.Click("Zoom out"); err != nil {
		t.Fatalf("click Zoom out from fit: %v", err)
	}
	tt.Frame()
	if a.docZoom.Peek() != 75 {
		t.Fatalf("zoom out from fit = %d, want 75", a.docZoom.Peek())
	}

	// Switching away and back resets the zoom.
	txtPath := filepath.Join(dir, "note.md")
	if err := os.WriteFile(txtPath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(txtPath)
	tt.Frame()
	if err := tt.Click("shot.png"); err != nil {
		t.Fatalf("click the image tab: %v", err)
	}
	tt.Frame()
	if a.docZoom.Peek() != 0 {
		t.Fatalf("zoom after switching back = %d, want fit (0)", a.docZoom.Peek())
	}
}

// TestEditorTopIsOneRow checks the editor's top is one row: the file tabs and
// the image's zoom controls share the same line instead of a title row, a tab
// row and a zoom row stacked above the picture.
func TestEditorTopIsOneRow(t *testing.T) {
	isolateProfile(t)
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	tt.Frame()

	dir := t.TempDir()
	first := filepath.Join(dir, "one.png")
	second := filepath.Join(dir, "two.png")
	if err := os.WriteFile(first, testPNG(t, 64, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, testPNG(t, 32, 16), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(first)
	a.openFile(second)
	tt.Frame()

	names := []string{"one.png", "two.png", "Zoom out", "Fit to panel", "Zoom in", "Open a file"}
	var mid float32
	for i, name := range names {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %q in the editor bar: %q", name, tt.Texts())
		}
		if r.W == 0 || r.H == 0 {
			t.Fatalf("%q has no size in the editor bar: %+v", name, r)
		}
		c := r.Y + r.H/2
		if i == 0 {
			mid = c
			continue
		}
		if d := c - mid; d < -3 || d > 3 {
			t.Fatalf("%q at %v is not centred on the same row as %q (centre %v vs %v)", name, r, names[0], c, mid)
		}
	}
	if zoom, _ := tt.Find("Zoom in"); zoom.Y > 80 {
		t.Fatalf("the zoom controls sit at y=%v, not in the top bar", zoom.Y)
	}
	if !tt.HasText("32 × 16") {
		t.Fatalf("the image size is not on the bar: %q", tt.Texts())
	}
}
