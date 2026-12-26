package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestLinkedPath pins which reply link destinations are file links and the
// path each names.
func TestLinkedPath(t *testing.T) {
	cases := []struct {
		dest string
		path string
		ok   bool
	}{
		{"yyfile:C%3A%2Fwork%2Fdocs%2Fhandover.md", "C:/work/docs/2026-12-24-handover.md", true},
		{"yyfolder:C%3A%2Fwork%2Fdocs", "C:/work/docs", true},
		{"yyfile:docs%20x/a.md", "docs x/a.md", true},
		{"docs/2026-12-24-handover.md", "docs/2026-12-24-handover.md", true},
		{"/abs/file.md", "/abs/file.md", true},
		{"https://example.com/a", "", false},
		{"http://example.com/a", "", false},
		{"mailto:a@example.com", "", false},
		{"#section", "", false},
		{"yyfile:", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := linkedPath(c.dest)
		if ok != c.ok || got != c.path {
			t.Errorf("linkedPath(%q) = %q, %v; want %q, %v", c.dest, got, ok, c.path, c.ok)
		}
	}
}

// TestCopyLinkedFile checks saving a copy of a linked file copies its bytes.
func TestCopyLinkedFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.md")
	if err := os.WriteFile(src, []byte("# hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "copy.md")
	if err := copyLinkedFile(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# hello\n" {
		t.Fatalf("copy holds %q", got)
	}
	if err := copyLinkedFile(filepath.Join(dir, "missing.md"), filepath.Join(dir, "x.md")); err == nil {
		t.Fatal("copying a missing file succeeded")
	}
}

// linkBounds is the box of the link named name in the window.
func linkBounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleLink && ai.Name == name {
			return ai.Bounds
		}
	}
	t.Fatalf("no link named %q: %q", name, tt.Texts())
	return ui.Rect{}
}

// TestReplyFileLinkTipAndMenu checks a file link in a reply shows the file's
// full path while the pointer rests on it, and its context menu opens the
// file, pops the system's file manager at its folder, saves a copy, copies
// its path and adds it to the chat.
func TestReplyFileLinkTipAndMenu(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(docs, "handover.md")
	if err := os.WriteFile(page, []byte("# handover\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var opened []string
	a.openFolder = func(dir string) error {
		opened = append(opened, dir)
		return nil
	}
	reply.text.Set("I updated handover.md for the next session.")
	a.addArtifact(reply, &artifact{id: 101, path: page, name: "handover.md", action: "Updated"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	wantPath := filepath.ToSlash(page)
	b := linkBounds(t, tt, "handover.md")
	tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Advance(time.Second)
	if !tt.HasText(wantPath) {
		t.Fatalf("resting on the link does not show its full path %q: %q", wantPath, tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(time.Second)

	wantMenu := []string{"Open", "Open folder", "Save as…", "Share", "Add to chat"}
	openMenu := func() {
		t.Helper()
		b := linkBounds(t, tt, "handover.md")
		tt.RightClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Frame()
		if got := tt.Menu(); strings.Join(got, "|") != strings.Join(wantMenu, "|") {
			t.Fatalf("file link menu = %q, want %q", got, wantMenu)
		}
	}

	openMenu()
	if err := tt.ChooseMenuItem("Add to chat"); err != nil {
		t.Fatalf("choose Add to chat: %v", err)
	}
	tt.Frame()
	atts := a.atts.Peek()
	if len(atts) != 1 || !atts[0].isFile() || filepath.Clean(atts[0].path) != filepath.Clean(page) {
		t.Fatalf("attachments after Add to chat = %+v, want the handover.md pill", atts)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("Add to chat wrote into the draft: %q", got)
	}
	a.removeAttachment(atts[0].id)
	tt.Frame()

	openMenu()
	if err := tt.ChooseMenuItem("Share"); err != nil {
		t.Fatalf("choose Share: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != filepath.Clean(page) {
		t.Fatalf("clipboard after Share = %q, want the file's path %q", got, filepath.Clean(page))
	}

	openMenu()
	if err := tt.ChooseMenuItem("Open folder"); err != nil {
		t.Fatalf("choose Open folder: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || filepath.Clean(opened[0]) != docs {
		t.Fatalf("opened %q, want [%q] in the system's file manager", opened, docs)
	}
	if a.panel.Peek() && a.panelTab.Peek() == tabFiles {
		t.Fatal("Open folder opened the panel's Files tab; want the system's file manager only")
	}
}

// TestReplyRelativeFileLink checks a Markdown link written as a relative
// path gets the same tip and file menu, and opens the file in the panel.
func TestReplyRelativeFileLink(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(docs, "page.md")
	if err := os.WriteFile(page, []byte("# page\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply.text.Set("Open [the page](docs/page.md) for details.")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	b := linkBounds(t, tt, "the page")
	tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Advance(time.Second)
	if want := filepath.ToSlash(page); !tt.HasText(want) {
		t.Fatalf("the relative link's tip lacks its full path %q: %q", want, tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(time.Second)
	b = linkBounds(t, tt, "the page")
	tt.RightClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	if got := tt.Menu(); len(got) != 5 || got[0] != "Open" {
		t.Fatalf("relative file link menu = %q", got)
	}
	if err := tt.ChooseMenuItem("Open"); err != nil {
		t.Fatalf("choose Open: %v", err)
	}
	tt.Frame()
	if !a.panel.Peek() || a.panelTab.Peek() != tabDoc || filepath.Clean(a.docPath.Peek()) != filepath.Clean(page) {
		t.Fatalf("panel=%v tab=%v doc=%q, want %q open", a.panel.Peek(), a.panelTab.Peek(), a.docPath.Peek(), page)
	}
}

// TestReplyWebLinkMenu checks a web link's menu opens it in the panel's
// browser and copies its address.
func TestReplyWebLinkMenu(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	reply.text.Set("See [the site](https://example.com/docs) for more.")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	b := linkBounds(t, tt, "the site")
	tt.RightClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	want := []string{"Open in browser", "Copy link"}
	if got := tt.Menu(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("web link menu = %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("Copy link"); err != nil {
		t.Fatalf("choose Copy link: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "https://example.com/docs" {
		t.Fatalf("clipboard after Copy link = %q", got)
	}
}
