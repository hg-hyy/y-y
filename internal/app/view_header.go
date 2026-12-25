// The window frame above the thread: the header, the chat name and the
// small icon buttons.
package app

import (
	"path/filepath"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/ui/kit"
)

// room is the window without its panels: the header, the thread, and the
// composer.
func (a *app) room() {
	ui.Column().Style(s.Height(s.Fill), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		a.header()
		a.sideBanner()
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinHeight(0)).Children(func() { a.thread() })
			a.navRail()
		})
		a.deadLetterPanel()
		a.composer()
	})
}

// header is the top of the chat: the toggle of its list, and the one of the
// panel, which sits just before the window's controls.
func (a *app) header() {
	left := float32(16)
	if runtime.GOOS == "darwin" {
		left = 84
	}
	ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.PaddingLeft(left), s.PaddingRight(controlPad())).DragWindow().Children(func() {
		ui.Show(func() bool { return !a.sidebar.Get() }, func() {
			a.iconButton(tr("Show chats", "显示聊天"), kit.SidebarIcon, a.toggleSidebar)
		}, nil)
		// Unsafe mode is marked in the header as well as in the window title.
		ui.Show(func() bool { return a.modeShown() == approval.Unsafe }, func() {
			ui.Text(tr("UNSAFE", "无限制")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.LetterSpacing(0.6),
				s.TextColor(fgDanger), s.Padding(2, 8), s.Radius(999), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgDanger))
		}, nil)
		// The name of the chat on show sits at the top of the thread, so the
		// reader always knows which one they are in.
		ui.Text(func() string { return a.chatName() }).
			Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
		// The branch the chat's files live on, when its project is a git
		// repository: the worktree's branch, or the project's current one.
		a.branchBadgeView()
		// The folder the chat works in, by name; its full path is in the
		// tooltip and a click opens it in the system's file manager.
		a.folderBadgeView()
		ui.Spacer()
		// The panel carries the button while it shows: the same place, just
		// before the window's controls.
		ui.Show(func() bool { return !a.panel.Get() }, func() {
			a.panelToggle()
		}, nil)
	})
	ui.Box().Style(s.Height(1), s.Background(fgLine))
}

// chatName is the title of the chat on show. It reads the active signal and
// the chat's title, so the header follows a switch to another chat and a
// rename alike.
func (a *app) chatName() string {
	_ = a.active.Get()
	if a.cur == nil || a.cur.title == nil {
		return ""
	}
	return convTitle(a.cur.title.Get())
}

// folderBadgeView is the header pill naming the folder the chat works in:
// the folder's name, its full path in the tooltip; a click opens it in the
// system's file manager.
func (a *app) folderBadgeView() {
	dir := func() string {
		_ = a.active.Get()
		// A new chat gets its folder as its first message is sent, before
		// the turn is added: reading the turns makes the header redraw then.
		_ = a.turns.Get()
		return a.workDir(a.cur)
	}
	ui.Show(func() bool { return dir() != "" }, func() {
		ui.ButtonBase().
			Label(func() string { return filepath.Base(dir()) }).
			Tooltip(func() string { return dir() }).
			OnClick(func() { a.openFolderExternally(dir()) }).
			Style(s.Padding(2, 7), s.Gap(4), s.Radius(999), s.Background(bgField),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(kit.FolderIcon).Style(s.FontSize(11), s.TextColor(fgMuted))
				ui.Text(func() string { return filepath.Base(dir()) }).
					Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1), s.MaxWidth(180))
			})
	}, nil)
}

// iconButton is a square button holding one icon.
func (a *app) iconButton(label string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(ic).Style(s.FontSize(17), s.TextColor(fgMuted)) })
}

// iconToggleButton is an icon button whose name and icon follow what pressing
// it will do, as the editor's Edit and Preview button.
func (a *app) iconToggleButton(label func() string, ic func() *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(ic).Style(s.FontSize(17), s.TextColor(fgMuted)) })
}
