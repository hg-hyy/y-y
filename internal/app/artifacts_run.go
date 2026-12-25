// Running an artifact script — a .ps1, .bat or .cmd the agent wrote — in a
// terminal of the side panel, from the card's context menu.
package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"yy/internal/tools"

	"github.com/egoist/mygo/ui"
)

// isRunnableScript reports whether path is a script the panel's terminal can
// run: a PowerShell script, or a batch file.
func isRunnableScript(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ps1", ".bat", ".cmd":
		return true
	}
	return false
}

// artifactCommand is the program and arguments that run the script at path:
// PowerShell 7 when installed (Windows PowerShell as the fallback) for a
// .ps1, bypassing the execution policy for this run only, with -NoExit so
// the shell stays at its prompt afterwards to read errors and run more
// commands; cmd for a batch file.
func artifactCommand(path string) []string {
	if strings.EqualFold(filepath.Ext(path), ".ps1") {
		prog := "powershell"
		if sh, err := tools.FindShell("pwsh"); err == nil {
			prog = sh.Path
		}
		return []string{prog, "-NoExit", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path}
	}
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/c", path}
	}
	return []string{path}
}

// runArtifactInTerminal opens a terminal tab in the panel that runs the
// script artifact art in the script's own folder, so its relative paths
// resolve beside it.
func (a *app) runArtifactInTerminal(art *artifact) {
	if art == nil || art.path == "" || !isRunnableScript(art.path) {
		return
	}
	dir := filepath.Dir(art.path)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = a.terminalDir()
	}
	tab, err := a.startTerminal(dir, artifactCommand(art.path))
	if err != nil {
		a.termNote.Set(tr("The terminal could not start: ", "终端无法启动：") + err.Error())
		if a.c != nil {
			a.c.Toast(tr("The terminal could not start", "终端无法启动"))
		}
		return
	}
	tab.title.Set(art.name)
	a.panel.Set(true)
	a.panelTab.Set(tabTerm)
}

// artifactMenu is the right-click menu of an artifact card: a script offers
// to run in the panel's terminal, every file offers to open there, and the
// card pops the system's file manager window at the folder holding it.
func (a *app) artifactMenu(art *artifact) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if isRunnableScript(art.path) {
			m.Item(tr("Run in terminal", "在终端中执行")).OnClick(func() { a.runArtifactInTerminal(art) })
			m.Separator()
		}
		m.Item(tr("Open in panel", "在面板中打开")).OnClick(func() { a.openArtifact(art) })
		m.Item(tr("Open folder", "打开文件夹")).OnClick(func() {
			if art.path != "" {
				a.openFolderExternally(filepath.Dir(art.path))
			}
		})
	}
}
