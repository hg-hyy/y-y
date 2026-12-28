package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"yy/internal/platform"
	"yy/internal/ui/kit"
	"yy/internal/yyhome"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The tools the panel shows, as its tabs number them.
const (
	tabWeb     = platform.TabWeb
	tabFiles   = platform.TabFiles
	tabDoc     = platform.TabDoc
	tabTerm    = platform.TabTerm
	tabDiff    = platform.TabDiff
	tabPreview = platform.TabPreview
	tabTable   = platform.TabTable
	tabSide    = platform.TabSide
)

// panelView is the panel at the window's right: its tabs, and the tool chosen
// of them.
func (a *app) panelView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Background(bgSidebar)).Children(func() {
		ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Align(s.Center), s.Gap(2),
			s.PaddingLeft(10), s.PaddingRight(controlPad)).DragWindow().Children(func() {
			// The tabs scroll sideways when the panel is narrow, so the
			// toggle stays fixed just before the window's controls and
			// never slides under the minimize button.
			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(28)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					a.tabButton(tr("Web page", "网页"), kit.WebIcon, tabWeb)
					a.tabButton(tr("Files", "文件"), kit.FolderIcon, tabFiles)
					a.tabButton(tr("Editor", "编辑器"), kit.FileIcon, tabDoc)
					a.tabButton(tr("Changes", "改动"), kit.DiffIcon, tabDiff)
					a.tabButton(tr("Artifacts", "成品"), kit.FileIcon, tabPreview)
					a.tabButton(tr("Terminal", "终端"), kit.TerminalIcon, tabTerm)
					a.tabButton(tr("Table", "表格"), kit.TableIcon, tabTable)
					a.tabButton(tr("Chat", "聊天"), kit.ChatIcon, tabSide)
				})
			})
			a.panelToggle()
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.panelTab.Get() == tabWeb }, a.webPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabFiles }, a.filesPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabDoc }, a.docPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabDiff }, a.diffPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabPreview }, a.previewPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabTerm }, a.termPanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabTable }, a.tablePanel, nil)
		ui.Show(func() bool { return a.panelTab.Get() == tabSide }, a.sidePanelView, nil)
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
		Tooltip(tr("A web page, the files, an editor, the changes, a terminal, and the side chat", "网页、文件、编辑器、改动、终端与侧聊")).
		OnClick(a.togglePanel).
		Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(kit.RightPanelIcon).Style(s.FontSize(17), s.TextColor(fgMuted)) })
}

// togglePanel shows or hides the panel.
func (a *app) togglePanel() {
	open := !a.panel.Get()
	a.panel.Update(func(bool) bool { return open })
	if !open {
		return
	}
	if a.panelTab.Peek() == tabDiff {
		a.refreshDiffIfStale()
	}
	switch a.panelTab.Peek() {
	case tabSide:
		// Opening on the Chat tab binds the side chat of the chat on show.
		a.openSideTab()
	case tabPreview:
		a.showChatPreview()
	}
}

// tabButton is one of the panel's tabs, the tool on show marked.
func (a *app) tabButton(label string, ic *ui.SVG, tab int) {
	active := func() bool { return a.panelTab.Get() == tab }
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() {
		if tab == tabTerm {
			a.showTerminal()
			return
		}
		if tab == tabSide {
			a.openSideTab()
			return
		}
		if tab == tabDiff {
			a.refreshDiffIfStale()
		}
		a.panelTab.Set(tab)
		if tab == tabPreview {
			a.showChatPreview()
		}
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

// defaultWorkspaceDir makes the folder a chat without a project works in:
// %USERPROFILE%\.yy\workspace (or the low profile's workspace when yy runs at
// low integrity), kept apart from yy's own data folders. It fails closed:
// when the folder cannot be made the caller gets an error and no folder,
// never a fallback to the user's home folder (which would turn .ssh and the
// rest of the profile into "inside the workspace").
func defaultWorkspaceDir() (string, error) {
	root, err := yyhome.Dir()
	if err != nil || root == "" {
		return "", errors.New("the default workspace folder is unavailable: the user's yy folder could not be found")
	}
	if dir, ok := workspaceDirs.Load(root); ok {
		return dir.(string), nil
	}
	dir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("the default workspace folder %s could not be created: %v. Create it, or open the chat under a project folder", dir, err)
	}
	workspaceDirs.Store(root, dir)
	return dir, nil
}

// workspaceDirs remembers the shared workspace folder per yy folder: it is
// made once, and the answer is reused so that resolving a reply's inline
// code does not stat the folder for every code span on every frame.
var workspaceDirs sync.Map

// defaultWorkspace is the folder a chat without a project works in, or "" when
// it cannot be made; callers that run file or shell tools report the failure
// instead of falling back to another folder.
func defaultWorkspace() string {
	dir, _ := defaultWorkspaceDir()
	return dir
}

// defaultWorkspace is the window's copy of defaultWorkspace: the folder does
// not change while the window runs, and resolving a reply's inline code asks
// for it on every code span of every layout pass. A failure is not kept, so a
// folder made later is still picked up.
func (a *app) defaultWorkspace() string {
	a.wsMu.Lock()
	dir := a.wsDefault
	a.wsMu.Unlock()
	if dir != "" {
		return dir
	}
	dir = defaultWorkspace()
	if dir == "" {
		return ""
	}
	a.wsMu.Lock()
	if a.wsDefault == "" {
		a.wsDefault = dir
	}
	dir = a.wsDefault
	a.wsMu.Unlock()
	return dir
}
