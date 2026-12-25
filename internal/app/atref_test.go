package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestAtMentionCompletesAndExpandsFiles checks that @ opens the folder's
// files, narrows as the path is typed, completes with the caret at the end,
// and that sending expands the mentioned file into the model's prompt.
func TestAtMentionCompletesAndExpandsFiles(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "guide.md"), []byte("hello guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trusted := true
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}

	// "@" opens the folder's files; typing narrows them.
	tt.Type("@")
	tt.Frame()
	if !tt.HasText("@docs/guide.md") || !tt.HasText("@main.go") {
		t.Fatalf("the @ menu is missing files: %q", tt.Texts())
	}
	tt.Type("gu")
	tt.Frame()
	matches := a.atMatches()
	if len(matches) != 1 || matches[0].Path != "docs/guide.md" {
		t.Fatalf("matches after @gu = %+v, want docs/guide.md", matches)
	}
	if tt.HasText("@main.go") {
		t.Fatalf("the @ menu still lists main.go after @gu: %q", tt.Texts())
	}

	// Tab completes with the caret at the end, ready for the question.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if got := a.draft.Peek(); got != "@docs/guide.md " {
		t.Fatalf("draft after Tab = %q", got)
	}
	if start, end := a.field.TextSelection(); start != 15 || end != 15 {
		t.Fatalf("caret after Tab = %d..%d, want 15..15", start, end)
	}
	tt.Type("summarize this")
	tt.Frame()
	if got := a.draft.Peek(); got != "@docs/guide.md summarize this" {
		t.Fatalf("draft after typing = %q", got)
	}
	// Sending expands the mentioned file into the prompt.
	tt.Key(0, ui.KeyEnter)
	waitTurnDone(t, tt, a, 2)
	prompt := lastUserText(fm.bodyAt(0))
	if !strings.Contains(prompt, "File `docs/guide.md`:") || !strings.Contains(prompt, "hello guide") {
		t.Fatalf("the prompt does not carry the mentioned file: %q", prompt)
	}
	if !strings.Contains(prompt, "summarize this") {
		t.Fatalf("the prompt lost the question: %q", prompt)
	}
}

// TestAtMentionNavigationAndEdges checks Down and Enter complete the selected
// row, clicking a row fills it, a mention only opens after a space, and a
// mention outside the folder is left as typed.
func TestAtMentionNavigationAndEdges(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	for name, body := range map[string]string{"alpha.txt": "a", "beta.txt": "b", "main.go": "package main"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}

	tt.Type("@")
	tt.Frame()
	items := a.atMatches()
	if len(items) != 3 {
		t.Fatalf("@ matches = %+v, want 3 files", items)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got, want := a.draft.Peek(), "@"+items[1].Path+" "; got != want {
		t.Fatalf("draft after Down and Enter = %q, want %q", got, want)
	}

	// Clicking a row fills the mention.
	a.draft.Set("@")
	tt.Frame()
	if err := tt.Click("@main.go"); err != nil {
		t.Fatalf("click @main.go: %v", err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != "@main.go " {
		t.Fatalf("draft after clicking a row = %q", got)
	}

	// An @ inside a word is not a mention; one after a space is.
	a.draft.Set("mail a@b.com")
	if got := a.atQuery(); got != "" {
		t.Fatalf("atQuery inside a word = %q, want none", got)
	}
	a.draft.Set("ask @")
	if got := a.atQuery(); got != "@" {
		t.Fatalf("atQuery after a space = %q, want @", got)
	}

	// A mention escaping the folder is left as typed.
	if got := a.expandAtRefs("see @../outside"); got != "see @../outside" {
		t.Fatalf("expandAtRefs expanded a path outside the folder: %q", got)
	}
	if got := a.expandAtRefs("see @alpha.txt"); !strings.Contains(got, "File `alpha.txt`:") {
		t.Fatalf("expandAtRefs missed a real file: %q", got)
	}
}

// TestAtFilesHonorYYIgnore checks the @ file menu leaves out the paths a
// workspace's .yyignore names, and reads the folder again once the file
// changes.
func TestAtFilesHonorYYIgnore(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	for _, f := range []string{"main.go", "secret/hidden.txt", "logs/out.log"} {
		path := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ignore := filepath.Join(dir, ".yyignore")
	if err := os.WriteFile(ignore, []byte("secret/\n*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trusted := true
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := appInProject(t, dir, baseURL, &trusted, nil)
	has := func(files []string, want string) bool {
		for _, f := range files {
			if f == want {
				return true
			}
		}
		return false
	}
	files := a.atFiles()
	if !has(files, "main.go") {
		t.Fatalf("@ files = %v, want main.go", files)
	}
	for _, skipped := range []string{"secret/hidden.txt", "logs/out.log"} {
		if has(files, skipped) {
			t.Errorf("@ files list ignored %q: %v", skipped, files)
		}
	}
	// A changed .yyignore reads the folder again.
	if err := os.WriteFile(ignore, []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if files = a.atFiles(); !has(files, "secret/hidden.txt") {
		t.Fatalf("@ files after the ignore file changed = %v, want secret/hidden.txt", files)
	}
}
