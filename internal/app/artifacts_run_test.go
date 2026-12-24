package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestArtifactCommand pins which artifacts the card's menu can run and the
// command each kind runs with.
func TestArtifactCommand(t *testing.T) {
	for _, p := range []string{"a.ps1", "b.bat", "c.CMD", `C:\work\D.Ps1`} {
		if !isRunnableScript(p) {
			t.Errorf("isRunnableScript(%q) = false, want true", p)
		}
	}
	for _, p := range []string{"a.txt", "a.go", "a.sh", "a", ""} {
		if isRunnableScript(p) {
			t.Errorf("isRunnableScript(%q) = true, want false", p)
		}
	}
	script := filepath.Join("dir", "deploy.ps1")
	ps := artifactCommand(script)
	if len(ps) != 6 || ps[0] != "powershell" || ps[1] != "-NoProfile" || ps[2] != "-ExecutionPolicy" ||
		ps[3] != "Bypass" || ps[4] != "-File" || ps[5] != script {
		t.Fatalf("artifactCommand(.ps1) = %q", ps)
	}
	bat := artifactCommand("run.bat")
	if runtime.GOOS == "windows" {
		if len(bat) != 3 || bat[0] != "cmd" || bat[1] != "/c" || bat[2] != "run.bat" {
			t.Fatalf("artifactCommand(.bat) = %q, want cmd /c run.bat", bat)
		}
	} else if len(bat) != 1 || bat[0] != "run.bat" {
		t.Fatalf("artifactCommand(.bat) = %q, want the script itself", bat)
	}
}

// TestArtifactScriptMenu checks the right-click menu of an artifact card: a
// script offers to run in the panel's terminal, other files do not, and
// every card offers to open in the panel.
func TestArtifactScriptMenu(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "deploy.ps1")
	if err := os.WriteFile(script, []byte("Write-Output 'yy-run-ok'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(notes, []byte("notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addArtifact(reply, &artifact{id: 101, path: notes, name: "notes.txt", action: "Created"})
	a.addArtifact(reply, &artifact{id: 102, path: script, name: "deploy.ps1", action: "Created"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	t.Cleanup(func() { a.closeTerminalsOnly() })

	if err := tt.RightClick("Open notes.txt"); err != nil {
		t.Fatalf("right-click the text artifact: %v", err)
	}
	tt.Frame()
	if got := tt.Menu(); len(got) != 1 || got[0] != "Open in panel" {
		t.Fatalf("text artifact menu = %q, want only Open in panel", got)
	}
	tt.CloseMenu()

	if err := tt.RightClick("Open deploy.ps1"); err != nil {
		t.Fatalf("right-click the script artifact: %v", err)
	}
	tt.Frame()
	want := []string{"Run in terminal", "Open in terminal", "-", "Open in panel"}
	if got := tt.Menu(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("script artifact menu = %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" {
		t.Skip("running a PowerShell script in the panel's terminal is checked on Windows")
	}
	loadTerminalLib(t)
	if err := tt.ChooseMenuItem("Run in terminal"); err != nil {
		t.Fatalf("choose Run in terminal: %v", err)
	}
	waitTerm(t, tt, "a terminal running the script", func() bool { return len(a.terms.Peek()) == 1 })
	tab := a.terms.Peek()[0]
	if tab.dir != root {
		t.Fatalf("the terminal started in %q, want the script's folder %q", tab.dir, root)
	}
	if got := tab.title.Peek(); got != "deploy.ps1" {
		t.Fatalf("the terminal tab title = %q, want the script's name", got)
	}
	if !a.panel.Peek() || a.panelTab.Peek() != tabTerm {
		t.Fatalf("panel=%v tab=%v, want the terminal tab showing", a.panel.Peek(), a.panelTab.Peek())
	}

	// Open in terminal starts a plain shell in the script's folder instead
	// of running the script.
	if err := tt.RightClick("Open deploy.ps1"); err != nil {
		t.Fatalf("right-click the script artifact again: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Open in terminal"); err != nil {
		t.Fatalf("choose Open in terminal: %v", err)
	}
	waitTerm(t, tt, "a terminal in the script's folder", func() bool { return len(a.terms.Peek()) == 2 })
	plain := a.terms.Peek()[1]
	if plain.dir != root {
		t.Fatalf("the opened terminal started in %q, want the script's folder %q", plain.dir, root)
	}
	if got := plain.title.Peek(); got == "deploy.ps1" {
		t.Fatalf("the opened terminal title = %q, want the shell's own title, not the script's name", got)
	}
}
