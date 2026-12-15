package main

import (
	"os"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The tools the panel shows, as its tabs number them.
const (
	tabWeb = iota
	tabFiles
	tabDoc
)

// panelView is the panel at the window's right: its tabs, and the tool chosen
// of them.
func (a *app) panelView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Background(bgSidebar)).Children(func() {
		ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Align(s.Center), s.Gap(2),
			s.PaddingLeft(12), s.PaddingRight(controlPad)).DragWindow().Children(func() {
			a.tabButton("Web page", globeIcon, tabWeb)
			a.tabButton("Files", folderIcon, tabFiles)
			a.tabButton("Markdown", docIcon, tabDoc)
			ui.Spacer()
			a.panelToggle()
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.panelTab.Get() == tabWeb }, a.webPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabFiles }, a.filesPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabDoc }, a.docPanel, nil)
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
				return "Close panel"
			}
			return "Open panel"
		}).
		Tooltip("A web page, the files, and a Markdown editor").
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
