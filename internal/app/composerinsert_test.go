package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestAddLinkToChatAddsPill checks that a reply link added to the chat shows
// as a pill in the composer: clicking it opens the file in the panel, its
// remove button drops it, the draft keeps the caret and the @ and / menus
// still open as the user types.
func TestAddLinkToChatAddsPill(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	hello := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(hello, []byte("hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply.text.Set("I updated hello.txt for you.")
	a.addArtifact(reply, &artifact{id: 101, path: hello, name: "hello.txt", action: "Updated"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	b := linkBounds(t, tt, "hello.txt")
	tt.RightClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	if err := tt.ChooseMenuItem("Add to chat"); err != nil {
		t.Fatalf("choose Add to chat: %v", err)
	}
	tt.Frame()

	atts := a.atts.Peek()
	if len(atts) != 1 || !atts[0].isFile() || atts[0].name != "hello.txt" || filepath.Clean(atts[0].path) != filepath.Clean(hello) {
		t.Fatalf("attachments after Add to chat = %+v, want the hello.txt pill", atts)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("Add to chat wrote into the draft: %q", got)
	}
	// The pill is shown with its name, and resting on it shows its folder.
	if !tt.HasText("hello.txt") {
		t.Fatalf("the pill is not shown: %q", tt.Texts())
	}
	// The artifact card in the reply is also called hello.txt: the pill is
	// the one down in the composer.
	var pr ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Name == "hello.txt" && ai.Bounds.Y > pr.Y && ai.Bounds.W > 0 {
			pr = ai.Bounds
		}
	}
	if pr.W == 0 {
		t.Fatalf("the pill has no bounds: %+v", pr)
	}
	tt.MoveTo(ui.Point{X: pr.X + pr.W/2, Y: pr.Y + pr.H/2})
	tt.Advance(2 * time.Second)
	if want := dirLabel(hello); !tt.HasText(want) {
		t.Fatalf("resting on the pill does not show its folder %q: %q", want, tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(time.Second)

	// Clicking the pill opens the file in the panel.
	tt.ClickAt(ui.Point{X: pr.X + pr.W/2, Y: pr.Y + pr.H/2})
	tt.Frame()
	if !a.panel.Peek() || a.panelTab.Peek() != tabDoc || filepath.Clean(a.docPath.Peek()) != filepath.Clean(hello) {
		t.Fatalf("panel=%v tab=%v doc=%q, want %q open", a.panel.Peek(), a.panelTab.Peek(), a.docPath.Peek(), hello)
	}

	// The remove button on the pill drops it.
	if err := tt.Click("Remove hello.txt"); err != nil {
		t.Fatalf("click Remove hello.txt: %v", err)
	}
	tt.Frame()
	if len(a.atts.Peek()) != 0 {
		t.Fatalf("attachments after remove = %d, want 0", len(a.atts.Peek()))
	}

	// A typed @ still opens the @ menu, and a fresh / opens the / menu.
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("@")
	tt.Frame()
	if len(a.atMatches()) == 0 || !tt.HasText("hello.txt") {
		t.Fatalf("no @ menu on a typed @; draft=%q texts=%q", a.draft.Peek(), tt.Texts())
	}
	a.draft.Set("")
	tt.Frame()
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	tt.Frame()
	if len(a.slashMatches()) == 0 {
		t.Fatalf("no / menu on a fresh draft; draft=%q", a.draft.Peek())
	}
}
