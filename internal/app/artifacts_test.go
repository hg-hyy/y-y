package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestArtifactsShowInChatAndOpenInPanel writes a file through the real agent:
// the reply shows it as a card under the answer, a press opens it in the
// panel, and a later edit updates the card.
func TestArtifactsShowInChatAndOpenInPanel(t *testing.T) {
	dir := t.TempDir()
	const page = "<!DOCTYPE html>\n<html lang=\"zh-CN\">\n<head><title>Login</title></head>\n<body><h1>Login</h1></body>\n</html>\n"
	writeArgs, _ := json.Marshal(map[string]string{"path": "login.html", "content": page})
	editArgs, _ := json.Marshal(map[string]string{
		"path": "login.html", "old_text": "<h1>Login</h1>", "new_text": "<h1>Sign in</h1>",
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeArgs)}},
		modelTurn{text: "made the page"},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(editArgs)}},
		modelTurn{text: "changed the heading"},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "make a login page")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	arts := a.turns.Peek()[1].artifacts.Peek()
	if len(arts) != 1 {
		t.Fatalf("the reply holds %d artifacts, want 1", len(arts))
	}
	art := arts[0]
	wantPath := filepath.Join(dir, "login.html")
	if art.path != wantPath || art.name != "login.html" || art.action != "Created" {
		t.Fatalf("artifact = %+v, want %s Created", art, wantPath)
	}
	for _, want := range []string{"login.html", "Created", "<!DOCTYPE html>"} {
		if !tt.HasText(want) {
			t.Fatalf("the artifact card does not show %q in the chat: %q", want, tt.Texts())
		}
	}
	if a.panel.Get() {
		t.Fatal("the panel opened before the card was pressed")
	}
	if err := tt.Click("Open login.html"); err != nil {
		t.Fatalf("the artifact card is not clickable: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabPreview {
		t.Fatalf("pressing the card left the panel closed or on tab %d, want the browser", a.panelTab.Peek())
	}
	if got := a.previewAddr.Peek(); got != wantPath {
		t.Fatalf("the browser panel shows %q, want the page %q", got, wantPath)
	}
	if a.docPath.Peek() != "" {
		t.Fatalf("a web page opened in the editor instead: %q", a.docPath.Peek())
	}
	if !tt.HasText("Open an artifact to preview it here") {
		t.Fatalf("the panel does not show the browser: %q", tt.Texts())
	}

	// The next turn edits the same file: the card says Edited and previews
	// the file as it stands now.
	sendPrompt(t, tt, "change the heading")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()
	arts = a.turns.Peek()[3].artifacts.Peek()
	if len(arts) != 1 || arts[0].action != "Edited" {
		t.Fatalf("the edit turn's artifacts = %+v, want one Edited", arts)
	}
	if !strings.Contains(arts[0].preview, "Sign in") {
		t.Fatalf("the edited artifact preview = %q, want the new heading", arts[0].preview)
	}
	if !tt.HasText("Edited") || !tt.HasText("Sign in") {
		t.Fatalf("the edited card is not shown: %q", tt.Texts())
	}
}

// TestArtifactsRestoreFromTranscript closes the app after a chat wrote a file
// and opens it again: the restored reply still shows the artifact card, and
// pressing it opens the file in the panel.
func TestArtifactsRestoreFromTranscript(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	trusted := true
	const report = "# Report\n\nSignups fell 12% last week.\n"
	args, _ := json.Marshal(map[string]string{"path": "report.md", "content": report})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "wrote the report"},
	)
	cfg := config{
		BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
	}
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "write the report")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	tt.Close()

	b := newTestApp(t, cfg)
	tt2 := ui.NewTester(b.view, 1120, 760)
	defer tt2.Close()
	tt2.Frame()

	turns := b.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("restored %d turns, want 2", len(turns))
	}
	arts := turns[1].artifacts.Peek()
	wantPath := filepath.Join(dir, "report.md")
	if len(arts) != 1 || arts[0].path != wantPath || arts[0].name != "report.md" || arts[0].action != "Created" {
		t.Fatalf("restored artifacts = %+v, want one Created report.md at %s", arts, wantPath)
	}
	if !strings.Contains(arts[0].preview, "Signups fell 12%") {
		t.Fatalf("restored artifact preview = %q, want the report text", arts[0].preview)
	}
	if !tt2.HasText("report.md") || !tt2.HasText("Created") {
		t.Fatalf("the restored artifact card is not shown: %q", tt2.Texts())
	}
	if err := tt2.Click("Open report.md"); err != nil {
		t.Fatalf("the restored card is not clickable: %v", err)
	}
	tt2.Frame()
	if !b.panel.Get() || b.docPath.Peek() != wantPath {
		t.Fatalf("the restored card opened panel=%v path=%q, want %s", b.panel.Get(), b.docPath.Peek(), wantPath)
	}
	if got := b.docView.Peek(); got != 1 {
		t.Fatalf("a Markdown artifact opened in view %d, want the preview", got)
	}
}

// TestOtherArtifactsOpenInEditor writes a source file through the real
// agent: a press opens it in the editor, with its syntax language and text.
func TestOtherArtifactsOpenInEditor(t *testing.T) {
	dir := t.TempDir()
	const source = "package main\n\nfunc main() {}\n"
	args, _ := json.Marshal(map[string]string{"path": "main.go", "content": source})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "wrote the program"},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "write a go program")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	if err := tt.Click("Open main.go"); err != nil {
		t.Fatalf("the artifact card is not clickable: %v", err)
	}
	tt.Frame()
	wantPath := filepath.Join(dir, "main.go")
	if !a.panel.Get() || a.panelTab.Peek() != tabDoc {
		t.Fatalf("pressing the card left the panel closed or on tab %d, want the editor", a.panelTab.Peek())
	}
	if got := a.docPath.Peek(); got != wantPath {
		t.Fatalf("the editor opened %q, want %q", got, wantPath)
	}
	if got := a.docView.Peek(); got != 0 {
		t.Fatalf("a source file opened in view %d, want Edit", got)
	}
	if got := a.docText.Peek(); got != source {
		t.Fatalf("the editor holds %q, want the file content", got)
	}
	if got := a.docEd.Buffer.String(); got != source {
		t.Fatalf("the editor buffer holds %q, want the file content", got)
	}
	if lang := a.docEd.Buffer.Language(); lang == nil || lang.Name != "Go" {
		t.Fatalf("the editor language = %v, want Go", lang)
	}
}

// TestArtifactsUsePerChatWorkspaceWithoutProject writes a file from a chat
// with no project: the chat gets its own folder under
// %USERPROFILE%\.yy\workspaces, the artifact lands there, and the browser
// opens the page from there.
func TestArtifactsUsePerChatWorkspaceWithoutProject(t *testing.T) {
	home, _ := isolateHome(t)
	const page = "<!DOCTYPE html>\n<h1>Hello</h1>\n"
	args, _ := json.Marshal(map[string]string{"path": "index.html", "content": page})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "wrote the page"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "make a page")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	wantDir := a.cur.wsDir
	root := filepath.Join(home, ".yy", "workspaces")
	if wantDir == "" || !strings.HasPrefix(wantDir, root+string(filepath.Separator)) {
		t.Fatalf("the chat's own folder = %q, want a folder under %s", wantDir, root)
	}
	if base := filepath.Base(wantDir); !strings.HasSuffix(base, "-make-a-page-"+workspaceShortID(a.cur.sid)) {
		t.Fatalf("the chat's folder is named %q, want the day, title and short id", base)
	}
	wantPath := filepath.Join(wantDir, "index.html")
	turns := a.turns.Peek()
	if len(turns) != 2 {
		t.Fatalf("the chat has %d turns, want 2", len(turns))
	}
	arts := turns[1].artifacts.Peek()
	if len(arts) != 1 || arts[0].path != wantPath {
		t.Fatalf("artifacts = %+v, want one at %s", arts, wantPath)
	}
	if data, err := os.ReadFile(wantPath); err != nil || string(data) != page {
		t.Fatalf("the page on disk = %q, %v, want %q in the chat's folder", data, err, page)
	}
	if got := a.cur.store.MetaCopy().Cwd; got != wantDir {
		t.Fatalf("the chat's folder = %q, want its own folder %q", got, wantDir)
	}

	if err := tt.Click("Open index.html"); err != nil {
		t.Fatalf("the artifact card is not clickable: %v", err)
	}
	tt.Frame()
	if a.panelTab.Peek() != tabPreview || a.previewAddr.Peek() != wantPath {
		t.Fatalf("pressing the card opened tab %d at %q, want the preview at %q",
			a.panelTab.Peek(), a.previewAddr.Peek(), wantPath)
	}
}

// TestRefusedWriteLeavesNoArtifact checks that a write the sandbox refuses
// makes no artifact card: only a file that was really written is a product.
func TestRefusedWriteLeavesNoArtifact(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"../escape.txt","content":"bad"}`}},
		modelTurn{text: "could not write"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write outside the folder")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	reply := a.turns.Peek()[1]
	if got := len(reply.artifacts.Peek()); got != 0 {
		t.Fatalf("a refused write left %d artifacts, want none", got)
	}
	if _, ok := tt.Find("Open escape.txt"); ok {
		t.Fatalf("a refused write showed a card: %q", tt.Texts())
	}
}
