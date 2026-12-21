// The editor panel's top bar: the open files as tabs on the left and, on the
// same row, the actions for the file on show at the right.
package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// docTopRow is the editor's one bar: the open files as tabs on the left,
// and the actions for the file on show at the right — the text's preview
// toggle and save, or the image's pixel size and zoom controls. Keeping them
// on one row leaves the whole height under it to the document.
func (a *app) docTopRow() {
	ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Gap(4),
		s.Padding(0, 5)).Children(func() {
		ui.Show(func() bool { return len(a.docTabs.Get()) > 0 }, a.docTabBar, func() {
			// No file is open yet: the bar still names the blank document.
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(0, 4)).Children(func() {
				ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
				ui.Text(func() string { return a.docName() }).
					Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
				ui.Show(func() bool { return a.docDirty.Get() }, func() {
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(fgAccent))
				}, nil)
			})
		})
		ui.Show(func() bool { return a.docImg.Get() != nil }, a.docImageTools, func() {
			a.iconToggleButton(func() string {
				if a.docView.Get() == 0 {
					return tr("Preview", "预览")
				}
				return tr("Edit", "编辑")
			}, func() *ui.SVG {
				if a.docView.Get() == 0 {
					return kit.RevealIcon
				}
				return kit.EditIcon
			}, func() {
				if a.docView.Peek() == 0 {
					a.docView.Set(1)
				} else {
					a.docView.Set(0)
				}
			})
			a.iconButton(tr("Save", "保存"), kit.SaveIcon, a.saveDoc)
		})
		a.iconButton(tr("Open a file", "打开文件"), kit.FolderIcon, a.openDoc)
	})
}

// docImageTools is what the bar offers beside an image: its pixel size and
// the zoom controls, which used to sit in a row of their own above it.
func (a *app) docImageTools() {
	ui.Text(func() string {
		b := a.docImg.Get()
		if b == nil {
			return ""
		}
		w, h := b.Size()
		return fmt.Sprintf("%d × %d", w, h)
	}).Style(s.FontSize(11.5), s.TextColor(fgMuted))
	a.iconButton(tr("Zoom out", "缩小"), kit.RemoveIcon, a.docZoomOut)
	// The percentage doubles as the way back to the fitted view: it reads
	// "Fit" while fitted and the percent when zoomed, and pressing it resets.
	ui.ButtonBase().Label(tr("Fit to panel", "适应窗口")).Tooltip(tr("Fit to panel", "适应窗口")).
		OnClick(func() { a.docZoom.Set(0) }).
		Style(s.Height(22), s.Padding(0, 6), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Text(func() string {
				z := a.docZoom.Get()
				if z <= 0 {
					return tr("Fit", "适应")
				}
				return fmt.Sprintf("%d%%", z)
			}).Style(s.FontSize(11.5), s.TextColor(fgMuted))
		})
	a.iconButton(tr("Zoom in", "放大"), kit.AddIcon, a.docZoomIn)
}

// docTabBar lists the open files in the bar's left part, the one on show
// marked, each with a close button. It scrolls sideways when the files do
// not fit. A dirty file keeps a dot until it is saved.
func (a *app) docTabBar() {
	ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(28), s.Padding(0, 2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.For(a.docTabs, func(t *docTab) int { return t.id }, func(t *docTab) {
				a.docTabRow(t)
			})
		})
	})
}

func (a *app) docTabRow(t *docTab) {
	ui.Row().Style(s.Align(s.Center), s.Radius(7),
		s.Background(func() s.Color {
			if a.docSel.Get() == t.id {
				return bgFieldHover
			}
			return s.Transparent
		})).Children(func() {
		ui.ButtonBase().Label(t.name()).Tooltip(t.path).
			OnClick(func() { a.activateDoc(t.id) }).
			Style(s.Height(24), s.Padding(0, 8), s.Radius(7), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgField))).Children(func() {
			ui.Text(t.name()).Style(s.FontSize(11.5), s.MaxLines(1), s.TextColor(fgText))
			ui.Show(func() bool { return t.dirty() }, func() {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.MarginLeft(2), s.Background(fgAccent))
			}, nil)
		})
		ui.ButtonBase().Label(tr("Close ", "关闭 ")+t.name()).Tooltip(tr("Close", "关闭")).
			OnClick(func() { a.requestCloseDoc(t) }).
			Style(s.Width(20), s.Height(20), s.Radius(6), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgField))).
			Children(func() { ui.Icon(kit.CloseIcon).Style(s.FontSize(10), s.TextColor(fgMuted)) })
	})
}
