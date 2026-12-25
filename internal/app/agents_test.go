package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestUserAgentsMDInDefaultWorkspace checks the user-level AGENTS.md is read
// from %USERPROFILE%\.yy\AGENTS.md for every chat, and the old
// %APPDATA%\yy\AGENTS.md is not.
func TestUserAgentsMDInDefaultWorkspace(t *testing.T) {
	home, appdata := isolateHome(t)
	userFile := filepath.Join(home, ".yy", "AGENTS.md")
	writeTestFile(t, userFile, "User rules: always answer in verse.\n")
	writeTestFile(t, filepath.Join(appdata, "yy", "AGENTS.md"), "Legacy rules: never seen.\n")

	t.Run("plain chat", func(t *testing.T) {
		fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		first := userTextsOf(fm.bodyAt(0))[0]
		want := `<user_instructions path="` + userFile + `">` + "\nUser rules: always answer in verse.\n</user_instructions>"
		if !strings.Contains(first, want) {
			t.Fatalf("plain chat context is missing the user-level AGENTS.md:\n%s", first)
		}
		if strings.Contains(first, "Legacy rules") {
			t.Fatalf("plain chat read the old APPDATA AGENTS.md:\n%s", first)
		}
	})

	t.Run("project chat gets both user and project files", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "Project rules: always answer in verse.\n")
		yes := true
		fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
		a, tt := projectAppWith(t, dir, baseURL, &yes)

		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		first := userTextsOf(fm.bodyAt(0))[0]
		for _, want := range []string{
			`<user_instructions path="` + userFile + `">`,
			"User rules: always answer in verse.",
			`<project_instructions path="` + filepath.Join(dir, "AGENTS.md") + `">`,
			"Project rules: always answer in verse.",
		} {
			if !strings.Contains(first, want) {
				t.Errorf("project chat context is missing %q:\n%s", want, first)
			}
		}
	})
}

// TestInitCopiesUserAgentsMD checks /init seeds a project's AGENTS.md from the
// user-level one, never overwrites, and falls back to a starter when the
// user-level file does not exist yet.
func TestInitCopiesUserAgentsMD(t *testing.T) {
	t.Run("copies the user-level file", func(t *testing.T) {
		home, _ := isolateHome(t)
		userFile := filepath.Join(home, ".yy", "AGENTS.md")
		writeTestFile(t, userFile, "User rules: be brief.\n")
		dir := t.TempDir()
		yes := true
		_, baseURL := newFakeModel(t)
		a, tt := projectAppWith(t, dir, baseURL, &yes)
		defer tt.Close()

		a.initCommand("/init")
		got, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil {
			t.Fatalf("the project AGENTS.md was not written: %v", err)
		}
		if string(got) != "User rules: be brief.\n" {
			t.Fatalf("project AGENTS.md = %q, want a copy of the user-level file", got)
		}

		// A second /init leaves the project's own file alone.
		writeTestFile(t, userFile, "User rules: changed.\n")
		a.initCommand("/init")
		got, _ = os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if string(got) != "User rules: be brief.\n" {
			t.Fatalf("/init overwrote an existing project AGENTS.md: %q", got)
		}
	})

	t.Run("no user file yet makes a starter", func(t *testing.T) {
		home, _ := isolateHome(t)
		userFile := filepath.Join(home, ".yy", "AGENTS.md")
		dir := t.TempDir()
		yes := true
		_, baseURL := newFakeModel(t)
		a, tt := projectAppWith(t, dir, baseURL, &yes)
		defer tt.Close()

		a.initCommand("/init")
		user, err := os.ReadFile(userFile)
		if err != nil {
			t.Fatalf("the user-level AGENTS.md was not made: %v", err)
		}
		project, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil {
			t.Fatalf("the project AGENTS.md was not made: %v", err)
		}
		if string(project) != string(user) || !strings.Contains(string(project), "# AGENTS.md") {
			t.Fatalf("project AGENTS.md = %q, want the starter copied from %q", project, userFile)
		}
		for _, want := range []string{
			"Think before coding", "assumptions", "ambiguities", "trade-offs",
			"Keep it simple", "smallest change",
			"Make precise edits", "unrelated code",
			"verifiable goal", "iterate until they pass",
			"Name the checks", "fast command", "full one before a release",
		} {
			if !strings.Contains(string(project), want) {
				t.Errorf("starter AGENTS.md is missing %q:\n%s", want, project)
			}
		}
	})

	t.Run("CLAUDE.md is ignored", func(t *testing.T) {
		home, _ := isolateHome(t)
		writeTestFile(t, filepath.Join(home, ".yy", "AGENTS.md"), "User rules: be brief.\n")
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "CLAUDE.md"), "Project rules.\n")
		yes := true
		_, baseURL := newFakeModel(t)
		a, tt := projectAppWith(t, dir, baseURL, &yes)
		defer tt.Close()

		a.initCommand("/init")
		got, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil {
			t.Fatalf("/init skipped AGENTS.md because of CLAUDE.md: %v", err)
		}
		if string(got) != "User rules: be brief.\n" {
			t.Fatalf("project AGENTS.md = %q, want a copy of the user-level file", got)
		}
	})

	t.Run("plain chat writes nothing", func(t *testing.T) {
		home, _ := isolateHome(t)
		_, baseURL := newFakeModel(t)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		a.initCommand("/init")
		if _, err := os.Stat(filepath.Join(home, ".yy", "AGENTS.md")); err == nil {
			t.Fatal("/init in a plain chat wrote the user-level AGENTS.md")
		}
	})
}
