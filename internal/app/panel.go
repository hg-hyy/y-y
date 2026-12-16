package app

import (
	"os"
	"path/filepath"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The tools the panel shows, as its tabs number them.
const (
	tabWeb = iota
	tabFiles
	tabDoc
	tabTerm
	tabDiff
)

// panelView is the panel at the window's right: its tabs, and the tool chosen
// of them.
func (a *app) panelView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Background(bgSidebar)).Children(func() {
		ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Align(s.Center), s.Gap(2),
			s.PaddingLeft(12), s.PaddingRight(controlPad)).DragWindow().Children(func() {
			a.tabButton(tr("Web page", "网页"), globeIcon, tabWeb)
			a.tabButton(tr("Files", "文件"), folderIcon, tabFiles)
			a.tabButton(tr("Editor", "编辑器"), docIcon, tabDoc)
			a.tabButton(tr("Changes", "改动"), diffIcon, tabDiff)
			a.tabButton(tr("Terminal", "终端"), terminalIcon, tabTerm)
			ui.Spacer()
			a.panelToggle()
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.panelTab.Get() == tabWeb }, a.webPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabFiles }, a.filesPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabDoc }, a.docPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabDiff }, a.diffPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabTerm }, a.termPanel, nil)
	})
}

// controlPad is the room the window's controls take at the window's top right,
// which the button beside them leaves.
func controlPad() float32 {
	if runtime.GOOS == "windows" {
		return 150
	}
	return 16
}

// panelToggle opens and closes the panel. It shows in the header while the
// panel is shut, and in the panel's own header while it is open: the same
// place either way, just before the window's controls.
func (a *app) panelToggle() {
	ui.ButtonBase().
		Label(func() string {
			if a.panel.Get() {
				return tr("Close panel", "关闭面板")
			}
			return tr("Open panel", "打开面板")
		}).
		Tooltip(tr("A web page, the files, an editor, the changes, and a terminal", "网页、文件、编辑器、改动与终端")).
		OnClick(a.togglePanel).
		Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(panelRightIcon).Style(s.FontSize(17), s.TextColor(fgMuted)) })
}

// togglePanel shows or hides the panel.
func (a *app) togglePanel() {
	a.panel.Update(func(v bool) bool { return !v })
}

// tabButton is one of the panel's tabs, the tool on show marked.
func (a *app) tabButton(label string, ic *ui.SVG, tab int) {
	active := func() bool { return a.panelTab.Get() == tab }
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() {
		if tab == tabTerm {
			a.showTerminal()
			return
		}
		a.panelTab.Set(tab)
	}).
		Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if active() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Icon(ic).Style(s.FontSize(16), s.TextColor(func() s.Color {
				if active() {
					return fgText
				}
				return fgMuted
			}))
		})
}

// homeDir is where the explorer opens, and where a new document saves by
// default.
func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

// defaultWorkspace is the folder a chat without a project works in:
// %USERPROFILE%\.yy\workspace, kept apart from yy's own data folders. It is
// made when missing, so a file the agent writes lands in a folder that
// exists. A chat under a project works in the project's folder instead.
func defaultWorkspace() string {
	dir := filepath.Join(homeDir(), ".yy", "workspace")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return homeDir()
	}
	return dir
}
