package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// projectApp builds an app with one project folder and its chat, so the file
// and shell tools have a workspace to work in.
func projectApp(t *testing.T, dir, baseURL string) (*app, *ui.Tester) {
	t.Helper()
	isolateHome(t)
	trusted := true
	return projectAppWith(t, dir, baseURL, &trusted)
}

// projectAppWith builds an app in a project folder whose trust answer is
// trusted: nil leaves the folder unasked, so the first message asks.
func projectAppWith(t *testing.T, dir, baseURL string, trusted *bool) (*app, *ui.Tester) {
	t.Helper()
	return projectAppWithEdit(t, dir, baseURL, trusted, nil)
}

// projectAppWithEdit is projectAppWith with a config edit hook, for tests that
// turn a tool group on before the app starts.
func projectAppWithEdit(t *testing.T, dir, baseURL string, trusted *bool, edit func(*config)) (*app, *ui.Tester) {
	t.Helper()
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: trusted}},
	}
	if edit != nil {
		edit(&cfg)
	}
	a := newTestApp(t, cfg)
	a.projID.Set(1)
	a.newChat()
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// withGroups returns a config edit that turns the named tool groups on.
func withGroups(names ...string) func(*config) {
	return func(c *config) { c.enableToolGroups(names) }
}

func sendAndWait(t *testing.T, tt *ui.Tester, a *app, prompt string) {
	t.Helper()
	tt.Type(prompt)
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestFileAndShellToolsEndToEnd runs read_file, a refused write_file and bash
// through the real agent, so the workspace root, the sandbox and the shell are
// checked together.
func TestFileAndShellToolsEndToEnd(t *testing.T) {
	t.Run("read_file reads the project folder", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello from the project\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: `{"path":"note.txt"}`}},
			modelTurn{text: "all done"},
		)
		a, tt := projectApp(t, dir, baseURL)
		sendAndWait(t, tt, a, "read note.txt")
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, "hello from the project") {
			t.Fatalf("tool result = %q, want the project file content", joined)
		}
	})

	t.Run("write_file outside the workspace is refused", func(t *testing.T) {
		dir := t.TempDir()
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"../escape.txt","content":"bad"}`}},
			modelTurn{text: "all done"},
		)
		a, tt := projectApp(t, dir, baseURL)
		sendAndWait(t, tt, a, "write outside")
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, "outside the workspace") {
			t.Fatalf("tool result = %q, want a sandbox refusal", joined)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
			t.Fatal("the refused write still created the file")
		}
	})

	t.Run("bash runs in the project folder", func(t *testing.T) {
		dir := t.TempDir()
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: `{"command":"echo e2e-你好"}`}},
			modelTurn{text: "all done"},
		)
		a, tt := projectApp(t, dir, baseURL)
		sendAndWait(t, tt, a, "say hi")
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, "e2e-你好") || !strings.Contains(joined, "[exit 0]") {
			t.Fatalf("tool result = %q, want the echoed text and exit code", joined)
		}
	})
}

// TestToolErrorReachesTheModel checks a tool's own error text is handed to the
// model instead of the framework's generic failure line.
func TestToolErrorReachesTheModel(t *testing.T) {
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"path": "missing.txt"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, "read a missing file")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "file not found") {
		t.Fatalf("tool result = %q, want the tool's own error text", joined)
	}
	if strings.Contains(joined, "Function failed") {
		t.Fatalf("tool result = %q, want the reason, not the generic failure", joined)
	}
}
