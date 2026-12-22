package app

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// TestArtifactKind checks the card's kind for the files that have a special
// way to show them, and that a plain source file has none.
func TestArtifactKind(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"login.html", tr("Web page", "网页")},
		{"login.htm", tr("Web page", "网页")},
		{"login.xhtml", tr("Web page", "网页")},
		{"diagram.svg", "SVG"},
		{"report.md", "Markdown"},
		{"report.markdown", "Markdown"},
		{"main.go", ""},
		{"photo.png", ""},
	} {
		if got := artifactKind(tc.path); got != tc.want {
			t.Errorf("artifactKind(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestSVGArtifactOpensInPreview writes an SVG through the real agent: the
// card names it SVG and a press shows it in the untrusted preview.
func TestSVGArtifactOpensInPreview(t *testing.T) {
	dir := t.TempDir()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>`
	args, _ := json.Marshal(map[string]string{"path": "diagram.svg", "content": svg})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "drew the diagram"},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "draw a diagram")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	if !tt.HasText("SVG") {
		t.Fatalf("the card does not name the artifact SVG: %q", tt.Texts())
	}
	if err := tt.Click("Open diagram.svg"); err != nil {
		t.Fatalf("the artifact card is not clickable: %v", err)
	}
	tt.Frame()

	wantPath := filepath.Join(dir, "diagram.svg")
	if !a.panel.Get() || a.panelTab.Peek() != tabPreview {
		t.Fatalf("pressing the card left the panel closed or on tab %d, want the preview", a.panelTab.Peek())
	}
	if got := a.previewAddr.Peek(); got != wantPath {
		t.Fatalf("the preview shows %q, want %q", got, wantPath)
	}
}

// TestArtifactOpenInPreview checks the reload predicate: it holds only for a
// web page the preview is showing, so an edit reloads that page and nothing
// else.
func TestArtifactOpenInPreview(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectApp(t, dir, baseURL)
	page := filepath.Join(dir, "index.html")
	source := filepath.Join(dir, "main.go")

	a.panel.Set(false)
	if a.artifactOpenInPreview(page) {
		t.Fatal("a closed panel reports the artifact open")
	}
	a.panel.Set(true)
	a.panelTab.Set(tabPreview)
	a.previewAddr.Set(page)
	if !a.artifactOpenInPreview(page) {
		t.Fatal("the open page is not reported")
	}
	if a.artifactOpenInPreview(source) {
		t.Fatal("a source file is reported as an open web page")
	}
	a.panelTab.Set(tabDoc)
	if a.artifactOpenInPreview(page) {
		t.Fatal("the page is reported open while the editor is on show")
	}
}

// TestArtifactPreviewServesWithPolicy checks what the yyart handler returns:
// the file's type, a policy that lets it draw and post back to its own origin
// and nowhere else, and one id per path.
func TestArtifactPreviewServesWithPolicy(t *testing.T) {
	registerArtifactScheme()
	dir := t.TempDir()
	page := filepath.Join(dir, "index.html")
	if err := os.WriteFile(page, []byte("<h1>hi</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := artifactID(page)
	if again := artifactID(page); again != id {
		t.Fatalf("the same file got ids %q and %q", id, again)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "http://yyart/a/"+id, nil)
	serveArtifact(w, r)

	if code := w.Code; code != 200 {
		t.Fatalf("serveArtifact = %d, want 200", code)
	}
	if got := w.Body.String(); got != "<h1>hi</h1>" {
		t.Fatalf("body = %q, want the file", got)
	}
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", got)
	}
	csp := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "connect-src 'self'", "img-src 'self' data:",
		"script-src 'self' 'unsafe-inline'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q does not contain %q", csp, want)
		}
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

// TestArtifactPreviewServesSiblingFiles checks a page loads the files beside
// it (a picture or style sheet named by a relative path) from the artifact's
// own folder, and that nothing outside that folder is reachable.
func TestArtifactPreviewServesSiblingFiles(t *testing.T) {
	registerArtifactScheme()
	dir := t.TempDir()
	web := filepath.Join(dir, "web")
	assets := filepath.Join(web, "assets")
	if err := os.MkdirAll(assets, 0o700); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(web, "index.html")
	if err := os.WriteFile(page, []byte(`<img src="logo.png"><img src="assets/icon.png">`), 0o600); err != nil {
		t.Fatal(err)
	}
	logo := []byte("\x89PNG\r\n\x1a\nlogo")
	if err := os.WriteFile(filepath.Join(web, "logo.png"), logo, 0o600); err != nil {
		t.Fatal(err)
	}
	icon := []byte("\x89PNG\r\n\x1a\nicon")
	if err := os.WriteFile(filepath.Join(assets, "icon.png"), icon, 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := artifactID(page)

	w := httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id+"/logo.png", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), logo) {
		t.Fatalf("sibling logo = %d %q, want the file", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/png") {
		t.Fatalf("sibling Content-Type = %q, want image/png", ct)
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id+"/assets/icon.png", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), icon) {
		t.Fatalf("nested sibling = %d %q, want the file", w.Code, w.Body.String())
	}
	for _, bad := range []string{
		"/a/" + id + "/../secret.txt",
		"/a/" + id + "/assets/../../secret.txt",
		"/a/" + id + "/..%2fsecret.txt",
		"/a/" + id + "/missing.png",
		"/a/" + id + "/assets",
		"/a/" + id + "/assets/",
	} {
		w = httptest.NewRecorder()
		serveArtifact(w, httptest.NewRequest("GET", "http://yyart"+bad, nil))
		if w.Code != 404 {
			t.Fatalf("GET %s = %d, want 404", bad, w.Code)
		}
	}
	// The page itself serves at the folder URL a relative path resolves from.
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id+"/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "logo.png") {
		t.Fatalf("page at /a/<id>/ = %d %q, want the page", w.Code, w.Body.String())
	}
}

// TestSnapshotArtifactPath checks where a version lives inside one snapshot:
// the turn folder, its attempt suffix, and the file's path under the root.
func TestSnapshotArtifactPath(t *testing.T) {
	root := filepath.Join("C:\\", "work")
	file := filepath.Join(root, "web", "index.html")
	got, ok := snapshotArtifactPath("C:\\snaps", "chat-1", root, file, 2, 0)
	want := filepath.Join("C:\\snaps", "chat-1", "turn-0002", "files", "web", "index.html")
	if !ok || got != want {
		t.Fatalf("snapshotArtifactPath = %q, %v; want %q, true", got, ok, want)
	}
	got, ok = snapshotArtifactPath("C:\\snaps", "chat-1", root, file, 2, 1)
	want = filepath.Join("C:\\snaps", "chat-1", "turn-0002-a02", "files", "web", "index.html")
	if !ok || got != want {
		t.Fatalf("retry path = %q, %v; want %q, true", got, ok, want)
	}
	if _, ok := snapshotArtifactPath("C:\\snaps", "chat-1", root, filepath.Join("C:\\", "other", "x.html"), 2, 0); ok {
		t.Fatal("a file outside the root has a snapshot path")
	}
	// A file whose name merely starts with two dots is still inside root.
	dots := filepath.Join(root, "..notes.html")
	if _, ok := snapshotArtifactPath("C:\\snaps", "chat-1", root, dots, 2, 0); !ok {
		t.Fatal("a file named ..notes.html inside the root was rejected")
	}
}

// TestPreviewViewIsUntrusted pins the one option that isolates a model-written
// page: the preview web view must be untrusted, with DevTools off. A page
// that reaches Go methods or a trusted origin would undo the whole boundary.
func TestPreviewViewIsUntrusted(t *testing.T) {
	opts := previewViewOptions()
	if !opts.Untrusted {
		t.Fatal("the preview web view is trusted: a model-written page could call Go methods")
	}
	if opts.DevTools != mygo.DevToolsDisabled {
		t.Fatalf("preview DevTools = %v, want DevToolsDisabled", opts.DevTools)
	}
}

// TestPreviewNeverUsesTrustedBrowser checks that opening an artifact goes to
// the untrusted preview tab and never to the browser's trusted web view, and
// that a local SVG typed into the address bar is not a browser page either.
func TestPreviewNeverUsesTrustedBrowser(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectApp(t, dir, baseURL)
	page := filepath.Join(dir, "index.html")
	a.previewPage(page)
	if a.panelTab.Peek() != tabPreview || a.previewAddr.Peek() != page {
		t.Fatalf("previewPage left tab %d at %q, want preview at %q", a.panelTab.Peek(), a.previewAddr.Peek(), page)
	}
	if got := a.webAddr.Peek(); got != "" {
		t.Fatalf("previewPage loaded the trusted browser at %q", got)
	}

	svg := filepath.Join(dir, "diagram.svg")
	if err := os.WriteFile(svg, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	html := filepath.Join(dir, "page.html")
	if err := os.WriteFile(html, []byte("<h1>hi</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isLocalPage(svg) {
		t.Fatal("an SVG typed into the address bar opens in the trusted browser")
	}
	if !isPreviewPage(svg) {
		t.Fatal("an SVG is not a preview page")
	}
	if !isLocalPage(html) || !isPreviewPage(html) {
		t.Fatal("an HTML file should be both a local browser page and a preview page")
	}
}

// TestReloadArtifactReloadsOnlyShownPage checks the in-place reload: an edit
// of the page the preview shows reloads it, an edit of any other file does
// not touch the preview.
func TestReloadArtifactReloadsOnlyShownPage(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectApp(t, dir, baseURL)
	shown := filepath.Join(dir, "a.html")
	other := filepath.Join(dir, "b.html")
	a.panel.Set(true)
	a.panelTab.Set(tabPreview)
	a.previewAddr.Set(shown)

	a.reloadArtifact(other)
	if got := a.previewAddr.Peek(); got != shown {
		t.Fatalf("reload of another file changed the preview to %q", got)
	}
	if note := a.previewNote.Peek(); note != "" {
		t.Fatalf("reload of another file touched the preview: %q", note)
	}
	a.reloadArtifact(shown)
	if got := a.previewAddr.Peek(); got != shown {
		t.Fatalf("reload of the shown file left the preview at %q", got)
	}
	if note := a.previewNote.Peek(); note == "" {
		t.Fatal("reload of the shown file did not load the page again")
	}
}

// TestReloadOpenPreviewOnlyWhenShown checks the reload a turn or /undo asks
// for: it reloads the preview only while the preview tab is the one on show.
func TestReloadOpenPreviewOnlyWhenShown(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := projectApp(t, dir, baseURL)
	page := filepath.Join(dir, "a.html")
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	a.previewAddr.Set(page)
	a.reloadOpenPreview()
	if note := a.previewNote.Peek(); note != "" {
		t.Fatalf("reloadOpenPreview touched a preview that is not on show: %q", note)
	}
	a.panelTab.Set(tabPreview)
	a.reloadOpenPreview()
	if note := a.previewNote.Peek(); note == "" {
		t.Fatal("reloadOpenPreview did not reload the page on show")
	}
}

// TestTurnEndRefreshesShellEditedArtifact checks a turn that changes a page
// with a shell command instead of write_file or edit_file: when the turn
// ends, the card's versions include the file as it stands now, and the
// preview showing it is loaded again.
func TestTurnEndRefreshesShellEditedArtifact(t *testing.T) {
	isolateProfile(t)
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	write := "printf '<h1>two</h1>' > index.html"
	if strings.HasPrefix(sh.Name, "pwsh") || strings.HasPrefix(sh.Name, "powershell") {
		write = "Set-Content -NoNewline -Path index.html -Value '<h1>two</h1>'"
	}
	dir := t.TempDir()
	page := filepath.Join(dir, "index.html")
	one, _ := json.Marshal(map[string]string{"path": "index.html", "content": "<h1>one</h1>"})
	args, _ := json.Marshal(map[string]string{"command": write})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(one)}},
		modelTurn{text: "wrote it"},
		modelTurn{call: &modelCall{id: "call-2", name: "bash", args: string(args)}},
		modelTurn{text: "changed it from the shell"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write a page")
	waitTurnDone(t, tt, a, 2)

	// Open the page in the preview, then change it with a shell command.
	a.panel.Set(true)
	a.panelTab.Set(tabPreview)
	a.previewAddr.Set(page)
	a.previewNote.Set("")
	sendPrompt(t, tt, "change the page from the shell")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()

	var card *artifact
	for _, t := range a.turns.Peek() {
		if t.artifacts != nil {
			if list := t.artifacts.Peek(); len(list) > 0 {
				card = list[0]
			}
		}
	}
	if card == nil || len(card.versions) != 2 || !card.versions[1].Current || card.versions[1].Path != page {
		t.Fatalf("card versions after the shell change = %+v, want the snapshot and the current file", card)
	}
	if note := a.previewNote.Peek(); note == "" {
		t.Fatal("the preview showing the shell-edited page was not loaded again at turn end")
	}
}

// TestServeArtifactBoundaries checks the handler's limits: unknown ids and
// oversized files are 404, methods other than GET and HEAD are 405, HEAD has
// no body, and the policy forbids framing.
func TestServeArtifactBoundaries(t *testing.T) {
	registerArtifactScheme()
	dir := t.TempDir()
	big := filepath.Join(dir, "big.html")
	if err := os.WriteFile(big, make([]byte, maxArtifactBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	bigID := artifactID(big)

	w := httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/nope", nil))
	if w.Code != 404 {
		t.Fatalf("unknown id = %d, want 404", w.Code)
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("POST", "http://yyart/a/"+bigID, nil))
	if w.Code != 405 {
		t.Fatalf("POST = %d, want 405", w.Code)
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+bigID, nil))
	if w.Code != 404 {
		t.Fatalf("oversized file = %d, want 404", w.Code)
	}

	small := filepath.Join(dir, "small.html")
	if err := os.WriteFile(small, []byte("<h1>hi</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := artifactID(small)
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("HEAD", "http://yyart/a/"+id, nil))
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatalf("HEAD = %d with %d body bytes, want 200 and no body", w.Code, w.Body.Len())
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("CSP %q does not forbid framing", csp)
	}

	// The action endpoint takes POST only, knows one action, and refuses an
	// artifact no preview opened.
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id+"/act", nil))
	if w.Code != 405 {
		t.Fatalf("GET /a/<id>/act = %d, want 405", w.Code)
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("POST", "http://yyart/a/"+id+"/other", nil))
	if w.Code != 404 {
		t.Fatalf("unknown action = %d, want 404", w.Code)
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("POST", "http://yyart/a/"+id+"/act", strings.NewReader(`{"text":"hi"}`)))
	if w.Code != 404 {
		t.Fatalf("POST /a/<id>/act with no preview opened = %d, want 404", w.Code)
	}
}

// TestArtifactVersionsFromSnapshots checks the version list reads the chat's
// turn snapshots: a file first kept in turn 2 has versions from turn 2 on,
// an undone snapshot is left out, and the workspace root comes from the
// chat's worktree when it has one.
func TestArtifactVersionsFromSnapshots(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	session := "chat-1"
	page := filepath.Join(root, "index.html")
	dir := snapshot.DefaultDir()
	if dir == "" {
		t.Fatal("no snapshot folder")
	}
	store := snapshot.New(dir)

	if _, err := store.Take(session, 1, root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("<h1>v1</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Take(session, 2, root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("<h1>v2</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Take(session, 3, root); err != nil {
		t.Fatal(err)
	}
	ts, err := transcript.Open(filepath.Join(t.TempDir(), session))
	if err != nil {
		t.Fatal(err)
	}
	ts.SetMeta(func(m *transcript.Meta) { m.Cwd = root })
	a := newTestApp(t, config{})

	got := a.artifactVersions(&turn{store: ts}, page)
	if len(got) != 2 || got[0].Turn != 2 || got[1].Turn != 3 {
		t.Fatalf("versions = %+v, want turns 2 and 3", got)
	}
	if got[0].Index != 1 || got[1].Index != 2 || got[0].Current || got[1].Current {
		t.Fatalf("versions = %+v, want v1 and v2 snapshots", got)
	}
	data, err := os.ReadFile(got[0].Path)
	if err != nil || !strings.Contains(string(data), "v1") {
		t.Fatalf("turn 2 snapshot = %q, %v; want v1", data, err)
	}
	data, err = os.ReadFile(got[1].Path)
	if err != nil || !strings.Contains(string(data), "v2") {
		t.Fatalf("turn 3 snapshot = %q, %v; want v2", data, err)
	}

	// Undoing the newest turn (the file changed again after turn 3) marks its
	// snapshot undone; the list drops it, keeps the earlier turn, and shows
	// the file as it stands now (v2, the restored content) as the newest
	// version.
	if err := os.WriteFile(page, []byte("<h1>v3</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.UndoLast(session, root); err != nil || !ok {
		t.Fatalf("UndoLast = %v, %v; want true", ok, err)
	}
	got = a.artifactVersions(&turn{store: ts}, page)
	if len(got) != 2 || got[0].Turn != 2 || !got[1].Current || got[1].Path != page {
		t.Fatalf("versions after undo = %+v, want turn 2 and the current file", got)
	}
}

// TestArtifactVersionsSameContentAndCurrent checks that snapshots holding the
// same content count once, and that a change with no snapshot of its own yet
// is the newest version right away: creating a file and changing it once
// gives v1 and v2 without waiting for another turn.
func TestArtifactVersionsSameContentAndCurrent(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	session := "chat-2"
	page := filepath.Join(root, "todo.html")
	store := snapshot.New(snapshot.DefaultDir())
	if err := os.WriteFile(page, []byte("<h1>one</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Turn 1 created the file; turns 2 and 3 left it as it was.
	for _, n := range []int{1, 2, 3} {
		if _, err := store.Take(session, n, root); err != nil {
			t.Fatal(err)
		}
	}
	ts, err := transcript.Open(filepath.Join(t.TempDir(), session))
	if err != nil {
		t.Fatal(err)
	}
	ts.SetMeta(func(m *transcript.Meta) { m.Cwd = root })
	a := newTestApp(t, config{})

	got := a.artifactVersions(&turn{store: ts}, page)
	if len(got) != 1 || got[0].Index != 1 || got[0].Turn != 1 || got[0].Current {
		t.Fatalf("same content versions = %+v, want just v1 at turn 1", got)
	}
	// A change after the last snapshot is v2 right away.
	if err := os.WriteFile(page, []byte("<h1>two</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	got = a.artifactVersions(&turn{store: ts}, page)
	if len(got) != 2 || got[1].Index != 2 || !got[1].Current || got[1].Path != page {
		t.Fatalf("changed versions = %+v, want v1 then the current file as v2", got)
	}
}

// TestArtifactVersionsWorktreeRoot checks a chat working in a git worktree:
// its snapshots are rooted at the worktree, not the project folder in the
// transcript meta, and the versions still resolve.
func TestArtifactVersionsWorktreeRoot(t *testing.T) {
	isolateHome(t)
	project := t.TempDir()
	worktree := t.TempDir()
	session := "chat-wt"
	page := filepath.Join(worktree, "index.html")
	if err := os.WriteFile(page, []byte("<h1>wt</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := snapshot.DefaultDir()
	if _, err := snapshot.New(dir).Take(session, 1, worktree); err != nil {
		t.Fatal(err)
	}
	ts, err := transcript.Open(filepath.Join(t.TempDir(), session))
	if err != nil {
		t.Fatal(err)
	}
	ts.SetMeta(func(m *transcript.Meta) { m.Cwd = project })
	a := newTestApp(t, config{})
	a.convs.Update(func(list []*conversation) []*conversation {
		return append(list, &conversation{id: 77, worktree: worktree})
	})
	got := a.artifactVersions(&turn{conv: 77, store: ts}, page)
	if len(got) != 1 || got[0].Turn != 1 {
		t.Fatalf("worktree versions = %+v, want turn 1", got)
	}
}

// TestArtifactCardShowsVersions writes the same file twice through the real
// agent: the card (the first turn's included) shows v1 and v2, and v1 opens
// the snapshot of the file before the change.
func TestArtifactCardShowsVersions(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	one, _ := json.Marshal(map[string]string{"path": "todo.html", "content": "<h1>one</h1>"})
	two, _ := json.Marshal(map[string]string{"path": "todo.html", "content": "<h1>two</h1>"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(one)}},
		modelTurn{text: "wrote it"},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: string(two)}},
		modelTurn{text: "changed it"},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "write a page")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "change the page")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()

	// The first turn's card was made before the change: it is refreshed with
	// the versions the later turn added.
	turns := a.turns.Peek()
	if len(turns) < 4 {
		t.Fatalf("turns = %d, want 4", len(turns))
	}
	var first *artifact
	for _, t := range turns[:2] {
		if t.artifacts != nil {
			if list := t.artifacts.Peek(); len(list) > 0 {
				first = list[0]
			}
		}
	}
	if first == nil || len(first.versions) != 2 || first.versions[0].Index != 1 || first.versions[1].Index != 2 {
		t.Fatalf("first turn's card versions = %+v, want v1 and v2 refreshed", first)
	}
	// Both cards are on screen and each shows its own version buttons: the
	// first card's row is drawn again when the later turn adds a version.
	counts := map[string]int{}
	for _, x := range tt.Texts() {
		counts[x]++
	}
	for _, want := range []string{"v1", "v2"} {
		if counts[want] != 2 {
			t.Fatalf("%s buttons = %d, want 2 (one on each card): %q", want, counts[want], tt.Texts())
		}
	}
	// The buttons show their name and are big enough to press: an empty
	// pill named only for assistive technology is hard to hit.
	if box, ok := tt.Find("v1"); !ok || box.W < 24 || box.H < 20 {
		t.Fatalf("v1 button box = %+v, %v; want a visible button", box, ok)
	}
	if err := tt.Click("v1"); err != nil {
		t.Fatalf("v1 is not clickable: %v", err)
	}
	tt.Frame()
	page := filepath.Join(dir, "todo.html")
	if got := a.previewAddr.Peek(); got == page || !strings.Contains(got, "turn-0002") {
		t.Fatalf("v1 opened %q, want the turn 2 snapshot", got)
	}
	// The mark follows the version the panel shows, not one fixed button:
	// v1 is marked while its snapshot is on show, v2 once the current file
	// is opened.
	state := func(label string) uint32 {
		for _, n := range tt.Access().Nodes {
			if n.Label == label && n.Role == ui.RoleButton {
				return uint32(n.States)
			}
		}
		t.Fatalf("no %s button in the access tree", label)
		return 0
	}
	s1, s2 := state("v1"), state("v2")
	if s1&^s2 == 0 || s2&^s1 != 0 {
		t.Fatalf("after v1: states v1=%d v2=%d, want only v1 marked", s1, s2)
	}
	if err := tt.Click("v2"); err != nil {
		t.Fatalf("v2 is not clickable: %v", err)
	}
	tt.Frame()
	s1, s2 = state("v1"), state("v2")
	if s2&^s1 == 0 || s1&^s2 != 0 {
		t.Fatalf("after v2: states v1=%d v2=%d, want only v2 marked", s1, s2)
	}
	if got := a.previewAddr.Peek(); got != page {
		t.Fatalf("v2 opened %q, want the current file", got)
	}
	// Opening the chat again rebuilds the cards from the transcript: they
	// carry the versions right away, without waiting for another turn.
	rebuilt := a.turnsFromStore(a.cur, a.cur.store)
	var reopened *artifact
	for _, t := range rebuilt {
		if t.artifacts != nil {
			if list := t.artifacts.Peek(); len(list) > 0 {
				reopened = list[0]
			}
		}
	}
	if reopened == nil || len(reopened.versions) != 2 || reopened.versions[0].Index != 1 || reopened.versions[1].Index != 2 {
		t.Fatalf("reopened card versions = %+v, want v1 and v2", reopened)
	}
}

// TestReopenedChatKeepsOneCardPerFile rebuilds a chat whose turn edited the
// same file three times: the turn shows one card, as it did when it ran
// live, not one per call.
func TestReopenedChatKeepsOneCardPerFile(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	page := filepath.Join(dir, "login.html")
	if err := os.WriteFile(page, []byte("<h1>winter</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	created := filepath.Join(dir, "new.html")
	if err := os.WriteFile(created, []byte("<h1>new</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	trusted := true
	a := newTestApp(t, config{Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}}})
	a.projID.Set(1)
	a.newChat()
	st, err := transcript.Open(filepath.Join(t.TempDir(), "chat"))
	if err != nil {
		t.Fatal(err)
	}
	st.SetMeta(func(m *transcript.Meta) { m.Cwd = dir })
	args := `{"path":"login.html","old":"a","new":"b"}`
	result := "Edited login.html: replaced 1 match(es), first at line 1 (10 → 10 characters)."
	items := []*message.Message{
		{Role: message.RoleUser, Contents: []message.Content{&message.TextContent{Text: "make it winter"}}},
		{Role: message.RoleAssistant, Contents: []message.Content{
			&message.FunctionCallContent{CallID: "c1", Name: "edit_file", Arguments: args},
			&message.FunctionCallContent{CallID: "c2", Name: "edit_file", Arguments: args},
			&message.FunctionCallContent{CallID: "c3", Name: "edit_file", Arguments: args},
			&message.FunctionCallContent{CallID: "c4", Name: "write_file", Arguments: `{"path":"new.html","content":"<h1>new</h1>"}`},
			&message.FunctionCallContent{CallID: "c5", Name: "edit_file", Arguments: `{"path":"new.html","old":"a","new":"b"}`},
		}},
		{Role: message.RoleTool, Contents: []message.Content{&message.FunctionResultContent{CallID: "c1", Result: result}}},
		{Role: message.RoleTool, Contents: []message.Content{&message.FunctionResultContent{CallID: "c2", Result: result}}},
		{Role: message.RoleTool, Contents: []message.Content{&message.FunctionResultContent{CallID: "c3", Result: result}}},
		{Role: message.RoleTool, Contents: []message.Content{&message.FunctionResultContent{CallID: "c4", Result: "Wrote new.html (10 characters). It is a new file."}}},
		{Role: message.RoleTool, Contents: []message.Content{&message.FunctionResultContent{CallID: "c5", Result: "Edited new.html: replaced 1 match(es), first at line 1 (10 → 12 characters)."}}},
	}
	st.ReplaceItems(items)
	turns := a.turnsFromStore(a.cur, st)
	if len(turns) != 2 {
		t.Fatalf("turns = %d, want the prompt and its reply", len(turns))
	}
	var cards []*artifact
	if turns[1].artifacts != nil {
		cards = turns[1].artifacts.Peek()
	}
	if len(cards) != 2 || cards[0].path != page || cards[1].path != created {
		t.Fatalf("cards = %d, want one for each of %s and %s", len(cards), page, created)
	}
	// The card still says the turn created the file, though it edited it next.
	if cards[0].action != "Edited" || cards[1].action != "Created" {
		t.Fatalf("actions = %q, %q; want Edited, Created", cards[0].action, cards[1].action)
	}
}
