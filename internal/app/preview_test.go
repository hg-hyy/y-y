package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// TestAttachmentPreviewsInRightPanel checks that a pasted screenshot opens in
// a preview tab of the right panel from the composer and, once sent, from its
// bubble, without opening a second tab for the same image.
func TestAttachmentPreviewsInRightPanel(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "seen"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPNG(t, 10, 8)))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if len(a.atts.Peek()) != 1 {
		t.Fatalf("attachments after paste = %d, want 1", len(a.atts.Peek()))
	}
	name := a.atts.Peek()[0].name
	if a.panel.Get() {
		t.Fatal("the panel opened before the thumbnail was pressed")
	}
	if err := tt.Click(name); err != nil {
		t.Fatalf("the composer thumbnail is not clickable: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDoc {
		t.Fatalf("pressing the thumbnail left panel=%v tab=%d, want the editor", a.panel.Get(), a.panelTab.Peek())
	}
	if a.docImg.Peek() == nil {
		t.Fatalf("the pasted image is not previewed: %q", tt.Texts())
	}
	if len(a.docTabs.Peek()) != 1 || a.docTabs.Peek()[0].title != name {
		t.Fatalf("tabs = %+v, want one titled %q", a.docTabs.Peek(), name)
	}
	if !tt.HasText("10 × 8") {
		t.Fatalf("the preview does not show the image size: %q", tt.Texts())
	}
	if tt.HasText("Untitled.md") {
		t.Fatalf("the pasted image tab shows the untitled document name: %q", tt.Texts())
	}

	// Send the message: its bubble thumbnail brings the same preview back.
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("look")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	a.panelTab.Set(tabWeb)
	tt.Frame()
	if err := tt.Click("Preview " + name); err != nil {
		t.Fatalf("the message thumbnail is not clickable: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDoc || a.docImg.Peek() == nil {
		t.Fatalf("the message thumbnail left panel=%v tab=%d img=%v", a.panel.Get(), a.panelTab.Peek(), a.docImg.Peek())
	}
	if len(a.docTabs.Peek()) != 1 {
		t.Fatalf("reopening the same image made %d tabs, want 1", len(a.docTabs.Peek()))
	}
}

// TestImageArtifactShowsAndPreviewsInPanel checks that an image file the
// agent made becomes a card with a picture, and pressing it previews the
// image in the right panel rather than opening its bytes as text.
func TestImageArtifactShowsAndPreviewsInPanel(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "chart.png")
	if err := os.WriteFile(imgPath, testPNG(t, 40, 24), 0o600); err != nil {
		t.Fatal(err)
	}
	art := buildArtifact("write_file", imgPath, "", "Wrote "+imgPath+" (1 character). It is a new file.", dir)
	if art == nil || art.img == nil {
		t.Fatalf("the image artifact = %+v, want a decoded picture", art)
	}
	if art.preview != "" {
		t.Fatalf("the image artifact previews its bytes as text: %q", art.preview)
	}
	if art.action != "Created" || art.name != "chart.png" || art.size == 0 {
		t.Fatalf("the image artifact = %+v", art)
	}

	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.newChat()
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	reply := a.newTurn(false)
	reply.done.Set(true)
	reply.artifacts.Set([]*artifact{art})
	tt.Frame()
	if !tt.HasText("chart.png") || !tt.HasText("Created") {
		t.Fatalf("the image artifact card is not shown: %q", tt.Texts())
	}
	if a.panel.Get() {
		t.Fatal("the panel opened before the card was pressed")
	}
	if err := tt.Click("Open chart.png"); err != nil {
		t.Fatalf("the image artifact card is not clickable: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDoc || a.docImg.Peek() == nil {
		t.Fatalf("pressing the card left panel=%v tab=%d img=%v", a.panel.Get(), a.panelTab.Peek(), a.docImg.Peek())
	}
	if a.docPath.Peek() != imgPath {
		t.Fatalf("the preview tab path = %q, want %s", a.docPath.Peek(), imgPath)
	}
	if !tt.HasText("40 × 24") {
		t.Fatalf("the preview does not show the image size: %q", tt.Texts())
	}
}
