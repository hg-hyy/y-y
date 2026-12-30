package app

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// panelWindow is a window with the panel open on one of its tools.
func panelWindow(t *testing.T, tab int) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tab)
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// TestPanelToggle opens the panel from the header and closes it from the
// panel's own header, the button staying where it was.
func TestPanelToggle(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	open, ok := tt.Find("Open panel")
	if !ok {
		t.Fatalf("no panel button: %q", tt.Texts())
	}
	if err := tt.Click("Open panel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.panel.Peek() {
		t.Fatal("the panel did not open")
	}
	if !tt.HasText("Open a web page") {
		t.Fatalf("the panel does not show the browser: %q", tt.Texts())
	}

	shut, ok := tt.Find("Close panel")
	if !ok {
		t.Fatalf("no close button: %q", tt.Texts())
	}
	if open.X != shut.X || open.Y != shut.Y {
		t.Fatalf("the button moved: open %v, shut %v", open, shut)
	}
	if err := tt.Click("Close panel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.panel.Peek() {
		t.Fatal("the panel stayed open")
	}
	if _, ok := tt.Find("Close panel"); ok {
		t.Fatal("the close button outlived the panel")
	}
}

// TestPanelResize drags the divider between the chat and the panel.
func TestPanelResize(t *testing.T) {
	a, tt := panelWindow(t, tabWeb)
	start := a.panelW.Peek()
	if start != defaultPanelWidth {
		t.Fatalf("the panel opens %v wide, want %v", start, defaultPanelWidth)
	}
	x := 1200 - start - 0.5
	tt.Drag(ui.Point{X: x, Y: 300}, ui.Point{X: x - 40, Y: 300})
	tt.Frame()
	if got := a.panelW.Peek(); got != start+40 {
		t.Fatalf("dragged to %v, want %v", got, start+40)
	}
	// The chat keeps the room its composer needs: the divider stops
	// chatMinWidth DIPs from the list of chats however far it is dragged.
	x = 1200 - (start + 40) - 0.5
	tt.Drag(ui.Point{X: x, Y: 300}, ui.Point{X: x - 460, Y: 300})
	tt.Frame()
	if got := a.panelW.Peek(); got != 1200-defaultSidebarWidth-1-chatMinWidth {
		t.Fatalf("the panel grew to %v over the chat", got)
	}
}

// TestPanelFiles walks the folders, and opens one in the editor.
func TestPanelFiles(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(notes, []byte("# Hello\n\nSome text."), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	a, tt := panelWindow(t, tabWeb)
	a.loadDir(dir)
	tt.Frame()
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.panelTab.Peek() != tabFiles {
		t.Fatal("the Files tab did not take")
	}
	if !tt.HasText("notes.md") || !tt.HasText("sub") {
		t.Fatalf("the folder is not listed: %q", tt.Texts())
	}

	if err := tt.Click("sub"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.dirPath.Peek(); got != filepath.Join(dir, "sub") {
		t.Fatalf("entered %q", got)
	}
	if err := tt.Click("Up one level"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.dirPath.Peek(); got != dir {
		t.Fatalf("went up to %q", got)
	}
	waitExplorer(t, tt, a, "notes.md")

	// A file opens in the editor, with the tab that shows it.
	if err := tt.Click("notes.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.panelTab.Peek() != tabDoc {
		t.Fatal("the file did not bring the editor up")
	}
	if a.docPath.Peek() != notes || a.docText.Peek() != "# Hello\n\nSome text." {
		t.Fatalf("opened %q: %q", a.docPath.Peek(), a.docText.Peek())
	}
	if a.docDirty.Peek() {
		t.Fatal("a file just opened reads as changed")
	}
}

// TestPanelSave writes the document where it came from.
func TestPanelSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "draft.md")
	a, tt := panelWindow(t, tabDoc)
	a.docPath.Set(path)
	a.docText.Set("# Draft\n\nOne line.")
	a.docDirty.Set(true)
	tt.Frame()

	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if data, err := os.ReadFile(path); err == nil && string(data) == "# Draft\n\nOne line." {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("nothing was written: %v", err)
	}
	if string(data) != "# Draft\n\nOne line." {
		t.Fatalf("saved %q", data)
	}
	tt.Frame()
	if a.docDirty.Peek() {
		t.Fatal("the document still reads as changed")
	}
}

// TestPanelPreview shows the document as Markdown makes it.
func TestPanelPreview(t *testing.T) {
	a, tt := panelWindow(t, tabDoc)
	a.docText.Set("# Heading\n\nA paragraph.")
	tt.Frame()
	if err := tt.Click("Preview"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.docView.Peek() != 1 {
		t.Fatal("the preview did not take")
	}
	if !tt.HasText("Heading") || !tt.HasText("A paragraph.") {
		t.Fatalf("the preview shows no text: %q", tt.Texts())
	}
	// The same button goes back to the editor.
	if err := tt.Click("Edit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.docView.Peek() != 0 {
		t.Fatal("the editor did not take back over")
	}
	if !tt.HasText("Preview") {
		t.Fatal("the button does not offer Preview again")
	}
}

// TestNormalizeURL says what the address bar makes of what the user types.
func TestNormalizeURL(t *testing.T) {
	cases := []struct{ typed, want string }{
		{"", ""},
		{"  go.dev  ", "https://go.dev"},
		{"https://example.com/a?b=1", "https://example.com/a?b=1"},
		{"http://localhost:3000/x", "http://localhost:3000/x"},
		{"localhost:8080", "http://localhost:8080"},
		{"127.0.0.1:5173", "http://127.0.0.1:5173"},
		{"how do I write go", "https://duckduckgo.com/?q=how+do+I+write+go"},
		{"about:blank", "about:blank"},
	}
	for _, c := range cases {
		if got := normalizeURL(c.typed); got != c.want {
			t.Errorf("normalizeURL(%q) = %q, want %q", c.typed, got, c.want)
		}
	}
}

// TestComposerKeepsItsRoom keeps the field's buttons left of the panel: the
// chat does not shrink until the model, voice and send buttons slide under it.
func TestComposerKeepsItsRoom(t *testing.T) {
	isolateProfile(t)
	for _, width := range []float32{1200, 1120, minWidth} {
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
		a.panel.Set(true)
		a.panelW.Set(600)
		tt := ui.NewTester(a.view, width, 760)
		tt.Frame()

		send, ok := tt.Find("Send")
		if !ok {
			t.Fatalf("at %v: no send button", width)
		}
		// There are two splitters now: the sidebar's on the left, and
		// the panel's on the right. The one the composer must clear is
		// the panel's, the rightmost of them.
		var divX float32
		for _, d := range tt.AccessAll() {
			if d.Name == "Divider" && d.Bounds.X > divX {
				divX = d.Bounds.X
			}
		}
		if divX == 0 {
			t.Fatalf("at %v: no divider", width)
		}
		if send.X+send.W > divX {
			t.Fatalf("at %v the send button ends at %v, under the panel at %v", width, send.X+send.W, divX)
		}
		tt.Close()
	}
}

// panelDivider returns the x of the divider between the chat and the panel:
// the rightmost Divider of the window.
func panelDivider(tt *ui.Tester) float32 {
	var xs []float32
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Divider" {
			xs = append(xs, ai.Bounds.X)
		}
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i] < xs[j] })
	if len(xs) == 0 {
		return 0
	}
	return xs[len(xs)-1]
}

// TestPanelMaxFollowsSidebar checks the panel's largest width follows the
// sidebar: 720 while the sidebar is open, 960 when it is folded away, with
// the chat never shrinking below its chatMinWidth minimum.
func TestPanelMaxFollowsSidebar(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tabWeb)
	tt := ui.NewTester(a.view, 1600, 760)
	defer tt.Close()
	tt.Frame()

	x := panelDivider(tt)
	tt.Drag(ui.Point{X: x, Y: 300}, ui.Point{X: 100, Y: 300})
	tt.Frame()
	if got := a.panelW.Peek(); got != maxPanelWidthWithSidebar {
		t.Fatalf("sidebar open: panel grew to %v, want %v", got, maxPanelWidthWithSidebar)
	}

	a.toggleSidebar()
	tt.Frame()
	x = panelDivider(tt)
	tt.Drag(ui.Point{X: x, Y: 300}, ui.Point{X: 100, Y: 300})
	tt.Frame()
	if got := a.panelW.Peek(); got != maxPanelWidth {
		t.Fatalf("sidebar closed: panel grew to %v, want %v", got, maxPanelWidth)
	}
	if chat := 1600 - a.panelW.Peek() - 1; chat < chatMinWidth {
		t.Fatalf("chat shrank to %v, below %v", chat, chatMinWidth)
	}

	a.toggleSidebar()
	tt.Frame()
	x = panelDivider(tt)
	tt.Drag(ui.Point{X: x, Y: 300}, ui.Point{X: 100, Y: 300})
	tt.Frame()
	if got := a.panelW.Peek(); got != maxPanelWidthWithSidebar {
		t.Fatalf("sidebar reopened: panel grew to %v, want %v", got, maxPanelWidthWithSidebar)
	}
}

// TestNarrowWindowKeepsChatAndPanel checks that at the narrowest window with
// the sidebar at its widest and the panel open, the sidebar gives way so the
// chat keeps its chatMinWidth minimum and the panel its narrowest.
func TestNarrowWindowKeepsChatAndPanel(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{
		BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark",
		Window: windowConfig{SidebarWidth: maxSidebarWidth, PanelWidth: maxPanelWidth, PanelOpen: true},
	})
	tt := ui.NewTester(a.view, minWidth, 760)
	defer tt.Close()
	tt.Frame()

	var xs []float32
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Divider" {
			xs = append(xs, ai.Bounds.X)
		}
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i] < xs[j] })
	if len(xs) < 2 {
		t.Fatalf("dividers = %v, want two", xs)
	}
	if xs[0] < 244 || xs[0] > 256 {
		t.Fatalf("the sidebar takes %v, want it to give way to 252 at the narrowest window", xs[0])
	}
	if chat := xs[1] - xs[0]; chat < chatMinWidth-1 {
		t.Fatalf("the chat has %v, want at least %v", chat, chatMinWidth)
	}
	if panel := minWidth - xs[1]; panel < minPanelWidth-2 {
		t.Fatalf("the panel has %v, want at least %v", panel, minPanelWidth)
	}
}

// TestPanelToggleStaysFixedAtMinWidth checks the panel's toggle stays where
// it is just before the window's controls when the panel is narrowed to its
// minimum: the tab strip scrolls instead of pushing the toggle under the
// minimize button.
func TestPanelToggleStaysFixedAtMinWidth(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Open panel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wide, ok := tt.Find("Close panel")
	if !ok {
		t.Fatalf("no panel toggle: %q", tt.Texts())
	}
	wantX := float32(1200) - controlPad() - 28
	if wide.X != wantX {
		t.Fatalf("toggle at wide panel x=%.0f, want %.0f", wide.X, wantX)
	}
	a.panelW.Set(minPanelWidth)
	tt.Frame()
	narrow, ok := tt.Find("Close panel")
	if !ok {
		t.Fatalf("no panel toggle at min width: %q", tt.Texts())
	}
	if narrow.X != wide.X || narrow.Y != wide.Y {
		t.Fatalf("toggle moved at min width: %v -> %v", wide, narrow)
	}
	if narrow.X+narrow.W > float32(1200)-138 {
		t.Fatalf("toggle ends at %.0f, under the window controls (%.0f)", narrow.X+narrow.W, float32(1200)-138)
	}
	// The last tab is inside the scrolling strip, left of the toggle.
	if ed, ok := tt.Find("Editor"); ok && ed.X+ed.W > narrow.X {
		t.Fatalf("the Editor tab ends at %.0f, over the toggle at %.0f", ed.X+ed.W, narrow.X)
	}
}

// TestPanelTabsFitAtMinWidth checks every tab of the panel stays whole at the
// panel's narrowest: none is cut by the panel's left edge or the toggle.
func TestPanelTabsFitAtMinWidth(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabWeb)
	a.panelW.Set(minPanelWidth)
	tt.Frame()
	toggle, ok := tt.Find("Close panel")
	if !ok {
		t.Fatalf("no panel toggle: %q", tt.Texts())
	}
	left := float32(1200) - minPanelWidth
	for _, name := range []string{"Web page", "Files", "Editor", "Changes", "Artifacts", "Terminal", "Table", "Chat"} {
		tab, ok := tt.Find(name)
		if !ok {
			t.Fatalf("the %s tab is missing at the panel's narrowest: %q", name, tt.Texts())
		}
		if tab.X < left {
			t.Fatalf("the %s tab starts at %.0f, left of the panel at %.0f", name, tab.X, left)
		}
		if tab.X+tab.W > toggle.X {
			t.Fatalf("the %s tab ends at %.0f, under the toggle at %.0f", name, tab.X+tab.W, toggle.X)
		}
		if tab.W < 28 || tab.H < 28 {
			t.Fatalf("the %s tab is %vx%v, smaller than 28x28", name, tab.W, tab.H)
		}
	}
}

// TestDiffSplitWidensPanel checks that picking the split view grows the
// panel to splitPanelWidth: when the sidebar leaves too little room for
// two sides to drag between, the sidebar folds away for the split view
// and comes back when unified view returns, with the panel kept inside
// the room the sidebar leaves it. A window with room for both keeps the
// sidebar open and still grows the panel.
func TestDiffSplitWidensPanel(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if got := a.panelW.Peek(); got != defaultPanelWidth {
		t.Fatalf("the panel opens %v wide, want %v", got, defaultPanelWidth)
	}
	if err := tt.Click("Split view"); err != nil {
		t.Fatalf("no split view button: %v", err)
	}
	tt.Frame()
	if a.sidebar.Peek() {
		t.Fatal("the sidebar stayed open beside a split view too narrow for two sides")
	}
	if got := a.panelW.Peek(); got != splitPanelWidth {
		t.Fatalf("split view folded the sidebar: panel grew to %v, want %v", got, splitPanelWidth)
	}
	if err := tt.Click("Unified view"); err != nil {
		t.Fatalf("no unified view button: %v", err)
	}
	tt.Frame()
	if !a.sidebar.Peek() {
		t.Fatal("the sidebar stayed folded after unified view came back")
	}
	want := float32(1200 - defaultSidebarWidth - chatMinWidth - 1)
	if got := a.panelW.Peek(); got != want {
		t.Fatalf("unified view left the panel %v wide, want %v", got, want)
	}
	// A wide window has room for the sidebar beside the split view: the
	// sidebar stays and the panel still grows to splitPanelWidth.
	tt.Resize(1600, 760)
	tt.Frame()
	if err := tt.Click("Split view"); err != nil {
		t.Fatalf("no split view button on the wide window: %v", err)
	}
	tt.Frame()
	if !a.sidebar.Peek() {
		t.Fatal("the sidebar folded on a window with room for it beside the split view")
	}
	if got := a.panelW.Peek(); got != splitPanelWidth {
		t.Fatalf("wide window: panel grew to %v, want %v", got, splitPanelWidth)
	}
}

// TestComposerGoesCompactWhenNarrow checks the composer's tool row drops the
// labels of its icon buttons while the chat column is narrow (the window at
// its narrowest with the panel open), keeps the send button left of the
// panel and the question rail, and shows the labels again on a wide chat.
func TestComposerGoesCompactWhenNarrow(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	a.panel.Set(true)
	a.panelTab.Set(tabWeb)
	a.panelW.Set(minPanelWidth)
	tt := ui.NewTester(a.view, minWidth, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	if !a.composerCompact() {
		t.Fatalf("at %v the composer is not compact (room %v)", minWidth, a.roomWidth())
	}
	if tt.HasText("Local") {
		t.Fatalf("the compact composer still shows the worktree label: %q", tt.Texts())
	}
	for _, name := range []string{"Attach", "Voice"} {
		ai, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %s button: %q", name, tt.Texts())
		}
		if ai.W > 32 {
			t.Fatalf("the compact %s button is %.1f wide, want the icon alone", name, ai.W)
		}
	}
	send, ok := tt.Find("Send")
	if !ok {
		t.Fatalf("no send button: %q", tt.Texts())
	}
	div := panelDivider(tt)
	if send.X+send.W > div {
		t.Fatalf("the send button ends at %v, under the panel at %v", send.X+send.W, div)
	}
	if railLeft := div - navRailInset - navRailW; send.X+send.W > railLeft {
		t.Fatalf("the send button ends at %v, under the rail from %v", send.X+send.W, railLeft)
	}

	// A wide chat keeps the labels.
	b := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	wt := ui.NewTester(b.view, 1400, 760)
	defer wt.Close()
	wt.Frame()
	if b.composerCompact() {
		t.Fatalf("at 1400 the composer is compact (room %v)", b.roomWidth())
	}
	if !wt.HasText("Local") {
		t.Fatalf("the wide composer hides the worktree label: %q", wt.Texts())
	}
	for _, name := range []string{"Attach", "Voice"} {
		ai, ok := wt.Find(name)
		if !ok {
			t.Fatalf("no %s button: %q", name, wt.Texts())
		}
		if ai.W < 50 {
			t.Fatalf("the wide %s button is %.1f wide, want its label back", name, ai.W)
		}
	}
}

// TestFilesRowMenuOpensInExplorer checks an explorer row's context menu:
// it lists Open, Open in Explorer and Copy path, and Open in Explorer hands
// the row's path to the system file manager.
func TestFilesRowMenuOpensInExplorer(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(notes, []byte("# Hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, tt := panelWindow(t, tabFiles)
	var revealed []string
	a.revealItem = func(path string) error {
		revealed = append(revealed, path)
		return nil
	}
	a.loadDir(dir)
	tt.Frame()

	r, ok := tt.Find("notes.md")
	if !ok || r.W == 0 {
		t.Fatalf("no notes.md row: %q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	want := []string{"Open", "Open in Explorer", "Copy path"}
	if got := tt.Menu(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("file row menu = %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("Open in Explorer"); err != nil {
		t.Fatalf("choose Open in Explorer: %v", err)
	}
	tt.Frame()
	if len(revealed) != 1 || filepath.Clean(revealed[0]) != filepath.Clean(notes) {
		t.Fatalf("revealed %q, want [%q]", revealed, notes)
	}
}
