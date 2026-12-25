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
	progOK := ps[0] == "powershell" || strings.HasSuffix(strings.ToLower(ps[0]), "pwsh.exe") || filepath.Base(ps[0]) == "pwsh"
	if len(ps) != 7 || !progOK || ps[1] != "-NoExit" || ps[2] != "-NoProfile" || ps[3] != "-ExecutionPolicy" ||
		ps[4] != "Bypass" || ps[5] != "-File" || ps[6] != script {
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
// script offers to run in the panel's terminal, other files do not, every
// card offers to open in the panel and pops the system's file manager at its
// folder.
func TestArtifactScriptMenu(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	// The script runs in the panel's terminal, so its folder must not be the
	// profile's t.TempDir: Windows keeps a folder a console host started in
	// locked past the test, which made TempDir cleanup flaky under -race.
	dir := tempProjectDir(t)
	p := a.newProject("proj", dir)
	a.cur.proj = p.id
	a.projID.Set(p.id)
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	root := a.chatRoot(a.cur)
	if root != dir {
		t.Fatalf("chat root = %q, want the project folder %q", root, dir)
	}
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
	var opened []string
	a.openFolder = func(dir string) error {
		opened = append(opened, dir)
		return nil
	}
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	t.Cleanup(func() { a.closeTerminalsOnly() })

	if err := tt.RightClick("Open notes.txt"); err != nil {
		t.Fatalf("right-click the text artifact: %v", err)
	}
	tt.Frame()
	if got := tt.Menu(); len(got) != 2 || got[0] != "Open in panel" || got[1] != "Open folder" {
		t.Fatalf("text artifact menu = %q, want Open in panel and Open folder", got)
	}
	if err := tt.ChooseMenuItem("Open folder"); err != nil {
		t.Fatalf("choose Open folder: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || filepath.Clean(opened[0]) != root {
		t.Fatalf("opened %q, want [%q] in the system's file manager", opened, root)
	}
	if a.panel.Peek() && a.panelTab.Peek() == tabFiles {
		t.Fatal("Open folder opened the panel's Files tab; want the system's file manager only")
	}

	if err := tt.RightClick("Open deploy.ps1"); err != nil {
		t.Fatalf("right-click the script artifact: %v", err)
	}
	tt.Frame()
	want := []string{"Run in terminal", "-", "Open in panel", "Open folder"}
	if got := tt.Menu(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("script artifact menu = %q, want %q (one terminal entry only)", got, want)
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
}
