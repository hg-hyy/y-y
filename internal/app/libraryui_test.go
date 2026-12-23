package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/library"
)

// TestLibraryMatches checks the page's search looks at an item's title,
// origin, summary and tags, ignoring case.
func TestLibraryMatches(t *testing.T) {
	it := library.Item{
		Title:   "Alpha Notes",
		Origin:  "docs/alpha.md",
		Summary: "Scheduler design",
		Tags:    []string{"Go", "Build"},
	}
	for _, q := range []string{"alpha", "notes", "docs/", "scheduler", "go", "build"} {
		if !libraryMatches(it, q) {
			t.Errorf("libraryMatches(%+v, %q) = false, want true", it, q)
		}
	}
	for _, q := range []string{"beta", "rust", "zzz"} {
		if libraryMatches(it, q) {
			t.Errorf("libraryMatches(%+v, %q) = true, want false", it, q)
		}
	}
}

// TestLibraryTimeText checks the Added column reads the fetch time in local
// time, in the interface language, and leaves text it cannot parse as it is.
func TestLibraryTimeText(t *testing.T) {
	isolateProfile(t)
	en := newTestApp(t, config{Language: "en"})
	zh := newTestApp(t, config{Language: "zh"})
	at := "2026-12-23T08:05:00Z"
	loc := time.Date(2026, 12, 23, 8, 5, 0, 0, time.UTC).In(time.Local)
	if got, want := en.libraryTimeText(at), loc.Format("2006-01-02 15:04"); got != want {
		t.Errorf("English time = %q, want %q", got, want)
	}
	if got, want := zh.libraryTimeText(at), loc.Format("2006年01月02日 15:04"); got != want {
		t.Errorf("Chinese time = %q, want %q", got, want)
	}
	if got := en.libraryTimeText("not a time"); got != "not a time" {
		t.Errorf("unparsable time = %q, want it unchanged", got)
	}
}

// libraryPageApp makes an app in a fresh project folder with an empty
// library, and the window showing it.
func libraryPageApp(t *testing.T) (*app, *ui.Tester, string) {
	t.Helper()
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	a, tt := appInProject(t, dir, "https://api.openai.com/v1", &trusted, func(c *config) {
		c.Language = "en"
	})
	return a, tt, dir
}

// addLibraryURL stores one web page in dir's library from a local test
// server, and returns the item.
func addLibraryURL(t *testing.T, dir string) library.Item {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title>Zeta Web</title></head><body><p>Web notes about the release.</p></body></html>"))
	}))
	t.Cleanup(srv.Close)
	res, err := library.Open(dir).AddURL(context.Background(), srv.URL, library.AddOptions{
		AllowHost: func(string) error { return nil },
		Client:    srv.Client(),
		Sleep:     func(context.Context, time.Duration) error { return nil },
	})
	if err != nil {
		t.Fatalf("add URL: %v", err)
	}
	if len(res.Added) != 1 {
		t.Fatalf("add URL added %d pages", len(res.Added))
	}
	return res.Added[0].Item
}

// TestLibraryPageListsSearchAndOpens checks the library page lists the
// items of the chat's folder, filters them by type and search, orders them
// under Recent and My items, opens one in the panel, and adds nothing to a
// folder that has no library yet.
func TestLibraryPageListsSearchAndOpens(t *testing.T) {
	a, tt, dir := libraryPageApp(t)
	if got := filepath.Clean(a.libraryRoot()); got != filepath.Clean(dir) {
		t.Fatalf("libraryRoot = %q, want %q", got, dir)
	}

	if err := tt.Click("Library"); err != nil {
		t.Fatalf("click the library button: %v", err)
	}
	tt.Frame()
	if !a.libUI.openSignal().Peek() {
		t.Fatal("the library page did not open")
	}
	if !tt.HasText("The library is empty. Press New to add a file or a web page.") {
		t.Fatalf("the empty library shows %q", tt.Texts())
	}
	if _, err := os.Stat(filepath.Join(dir, ".yy", "library")); !os.IsNotExist(err) {
		t.Fatalf("opening the library made .yy/library exist: %v", err)
	}

	store := library.Open(dir)
	alpha, _, err := store.AddFile("notes.md", []byte("# Alpha Notes\n\nGo scheduler notes.\n"), library.AddOptions{
		Title:   "Alpha Notes",
		Tags:    []string{"go"},
		Summary: "Scheduler design",
	})
	if err != nil {
		t.Fatalf("add alpha: %v", err)
	}
	if _, _, err := store.AddFile("beta.md", []byte("# Beta Guide\n\nSomething else.\n"), library.AddOptions{
		Title: "Beta Guide",
	}); err != nil {
		t.Fatalf("add beta: %v", err)
	}
	web := addLibraryURL(t, dir)

	if err := tt.Click("Refresh"); err != nil {
		t.Fatalf("click Refresh: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"Library", "Recent", "My items", "All types", "Name", "Type", "Location", "Added",
		"Alpha Notes", "Beta Guide", "Zeta Web", "File", "Web page", web.Origin,
	} {
		if !tt.HasText(want) {
			t.Fatalf("the library page lacks %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Open Alpha Notes"); !ok {
		t.Fatalf("no row button for Alpha Notes: %+v", tt.AccessAll())
	}

	// Search narrows the rows to the matching items.
	if err := focusField(tt, "Search the library"); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("scheduler")
	tt.Frame()
	if !tt.HasText("Alpha Notes") || tt.HasText("Beta Guide") || tt.HasText("Zeta Web") {
		t.Fatalf("searching for scheduler shows %q", tt.Texts())
	}
	a.libUI.querySignal().Set("nothing-matches-this")
	tt.Frame()
	if !tt.HasText("No item matches.") || tt.HasText("Alpha Notes") {
		t.Fatalf("a search with no match shows %q", tt.Texts())
	}
	a.libUI.querySignal().Set("")
	tt.Frame()

	// The type filter keeps only the chosen kind.
	a.libUI.kindSignal().Set("url")
	tt.Frame()
	if !tt.HasText("Zeta Web") || tt.HasText("Alpha Notes") || tt.HasText("Beta Guide") {
		t.Fatalf("the Web page filter shows %q", tt.Texts())
	}
	a.libUI.kindSignal().Set("file")
	tt.Frame()
	if tt.HasText("Zeta Web") || !tt.HasText("Alpha Notes") || !tt.HasText("Beta Guide") {
		t.Fatalf("the File filter shows %q", tt.Texts())
	}
	a.libUI.kindSignal().Set("all")
	tt.Frame()

	// My items lists the same items by title.
	if err := tt.Click("My items"); err != nil {
		t.Fatalf("click My items: %v", err)
	}
	tt.Frame()
	if a.libUI.groupSignal().Peek() != 1 {
		t.Fatalf("group = %d, want 1", a.libUI.groupSignal().Peek())
	}
	var titles []string
	for _, it := range a.libraryShown() {
		titles = append(titles, it.Title)
	}
	if got := strings.Join(titles, ","); got != "Alpha Notes,Beta Guide,Zeta Web" {
		t.Fatalf("My items order = %q", got)
	}
	if err := tt.Click("Recent"); err != nil {
		t.Fatalf("click Recent: %v", err)
	}
	tt.Frame()
	if a.libUI.groupSignal().Peek() != 0 {
		t.Fatalf("group = %d, want 0", a.libUI.groupSignal().Peek())
	}

	// Opening a row closes the page and shows the item's Markdown in the panel.
	if err := tt.Click("Open Alpha Notes"); err != nil {
		t.Fatalf("open Alpha Notes: %v", err)
	}
	tt.Frame()
	if a.libUI.openSignal().Peek() {
		t.Fatal("opening an item left the library page open")
	}
	want := filepath.Join(store.Root(), filepath.FromSlash(alpha.Path))
	if !a.panel.Peek() || a.panelTab.Peek() != tabDoc || filepath.Clean(a.docPath.Peek()) != filepath.Clean(want) {
		t.Fatalf("opening Alpha Notes: panel=%v tab=%d doc=%q, want doc %q",
			a.panel.Peek(), a.panelTab.Peek(), a.docPath.Peek(), want)
	}
}

// TestLibraryPageAddPanelAndErrors checks New opens the add panel, a link
// that cannot be added reports why, and an item whose file is gone is
// reported rather than opened.
func TestLibraryPageAddPanelAndErrors(t *testing.T) {
	a, tt, _ := libraryPageApp(t)
	if err := tt.Click("Library"); err != nil {
		t.Fatalf("click the library button: %v", err)
	}
	tt.Frame()
	if err := tt.Click("New"); err != nil {
		t.Fatalf("click New: %v", err)
	}
	tt.Frame()
	if !a.libUI.addOpenSignal().Peek() || !tt.HasText("Add link") || !tt.HasText("Add file…") {
		t.Fatalf("New did not open the add panel: %q", tt.Texts())
	}
	if err := focusField(tt, "Web address"); err != nil {
		t.Fatalf("focus the address: %v", err)
	}
	tt.Type("not a url")
	if err := tt.Click("Add link"); err != nil {
		t.Fatalf("click Add link: %v", err)
	}
	waitText(t, tt, "Could not add the link: ")
	if !a.libUI.addOpenSignal().Peek() {
		t.Fatal("a failed add closed the add panel")
	}
	if err := tt.Click("New"); err != nil {
		t.Fatalf("click New again: %v", err)
	}
	tt.Frame()
	if a.libUI.addOpenSignal().Peek() {
		t.Fatal("New did not close the add panel")
	}

	// An item whose file was removed is reported, not opened.
	panelBefore := a.panel.Peek()
	a.openLibraryItem(library.Item{Title: "Gone", Path: "items/missing.md"})
	if got := a.libUI.noteSignal().Peek(); !strings.Contains(got, "Could not open the item: ") {
		t.Fatalf("opening a missing item note = %q", got)
	}
	if a.panel.Peek() != panelBefore {
		t.Fatal("opening a missing item opened the panel")
	}
	a.openLibraryItem(library.Item{Title: "No path"})
}
