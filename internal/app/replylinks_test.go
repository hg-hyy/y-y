package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLinkifyArtifactMentions checks mentions of an artifact become links
// outside code spans, code blocks and existing links, so a reply's text and
// its artifact card do not nest links.
func TestLinkifyArtifactMentions(t *testing.T) {
	links := []artifactLink{{text: "snowy.html", dest: "yyfile:C%3A%2Fwork%2Fsnowy.html"}}
	in := "Made **snowy.html** and `snowy.html`; see [the page](snowy.html).\n```\nsnowy.html\n```\n"
	got := linkifyMarkdown(in, links)
	if !strings.Contains(got, "**[snowy.html](<yyfile:C%3A%2Fwork%2Fsnowy.html>)**") {
		t.Errorf("the bold mention was not linked:\n%s", got)
	}
	if !strings.Contains(got, "`snowy.html`") || strings.Contains(got, "`[snowy.html]") {
		t.Errorf("the code span was changed:\n%s", got)
	}
	if !strings.Contains(got, "[the page](snowy.html)") || strings.Contains(got, "[[snowy.html]") {
		t.Errorf("the existing link was changed:\n%s", got)
	}
	if !strings.Contains(got, "```\nsnowy.html\n```") {
		t.Errorf("the code block was changed:\n%s", got)
	}
}

// TestReplyMentionOpensInPanel checks clicking an artifact name mentioned in
// an agent reply opens the page in the panel's untrusted preview.
func TestReplyMentionOpensInPanel(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(root, "snowy.html")
	if err := os.WriteFile(page, []byte("<h1>snow</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply.text.Set("I made **snowy.html** — open it to see the snow.")
	a.addArtifact(reply, &artifact{path: page, name: "snowy.html", action: "Created"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	// The mention in the reply text sits above the artifact card: click the
	// topmost node labeled with the file name.
	var best *ui.AccessInfo
	for _, ai := range tt.AccessAll() {
		if ai.Name == "snowy.html" && (best == nil || ai.Bounds.Y < best.Bounds.Y) {
			cp := ai
			best = &cp
		}
	}
	if best == nil {
		t.Fatalf("no clickable mention of snowy.html: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: best.Bounds.X + best.Bounds.W/2, Y: best.Bounds.Y + best.Bounds.H/2})
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabPreview || a.previewAddr.Peek() != page {
		t.Fatalf("panel=%v tab=%v preview=%q, want the page in the preview",
			a.panel.Get(), a.panelTab.Peek(), a.previewAddr.Peek())
	}
}

// clickNamedAt presses the middle of the first node with the given
// accessible name, for link text the tester's Click does not label.
func clickNamedAt(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Name == name {
			tt.ClickAt(ui.Point{X: ai.Bounds.X + ai.Bounds.W/2, Y: ai.Bounds.Y + ai.Bounds.H/2})
			tt.Frame()
			return
		}
	}
	t.Fatalf("no node named %q: %q", name, tt.Texts())
}

// TestReplyCodeAndLinkOpenFile checks inline code and Markdown links naming a
// workspace file open it in the panel without needing an artifact card.
func TestReplyCodeAndLinkOpenFile(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(root, "page.html")
	if err := os.WriteFile(page, []byte("<h1>hi</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply.text.Set("Open `page.html` or [the page](page.html).")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	clickNamedAt(t, tt, "the page")
	if !a.panel.Get() || a.panelTab.Peek() != tabPreview || a.previewAddr.Peek() != page {
		t.Fatalf("panel=%v tab=%v preview=%q, want the linked page in the preview",
			a.panel.Get(), a.panelTab.Peek(), a.previewAddr.Peek())
	}
	// Close the panel and open it again from the inline code span.
	a.panel.Set(false)
	tt.Frame()
	clickNamedAt(t, tt, "page.html")
	if !a.panel.Get() || a.panelTab.Peek() != tabPreview || a.previewAddr.Peek() != page {
		t.Fatalf("after the code span: panel=%v tab=%v preview=%q", a.panel.Get(), a.panelTab.Peek(), a.previewAddr.Peek())
	}
}

// TestImagePreviewWheelZoom checks the wheel over the picture zooms it in and
// out, like the zoom buttons.
func TestImagePreviewWheelZoom(t *testing.T) {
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
	over := ui.Point{X: 1000, Y: 300}
	tt.Wheel(over, 0, -120, false, 0)
	tt.Frame()
	if a.docZoom.Peek() != 100 {
		t.Fatalf("wheel up from fit = %d, want 100", a.docZoom.Peek())
	}
	tt.Wheel(over, 0, -120, false, 0)
	tt.Frame()
	if a.docZoom.Peek() != 125 {
		t.Fatalf("second wheel up = %d, want 125", a.docZoom.Peek())
	}
	tt.Wheel(over, 0, 120, false, 0)
	tt.Frame()
	if a.docZoom.Peek() != 100 {
		t.Fatalf("wheel down = %d, want 100", a.docZoom.Peek())
	}
	tt.Wheel(over, 0, 120, false, 0)
	tt.Frame()
	if a.docZoom.Peek() != 75 {
		t.Fatalf("second wheel down = %d, want 75", a.docZoom.Peek())
	}
}
