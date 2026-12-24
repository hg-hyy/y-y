package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dirtyDocs lists the open tabs with unsaved edits, syncing the active tab
// with the editor buffer first.
func (a *app) dirtyDocs() []*docTab {
	a.syncDocToActive()
	var out []*docTab
	for _, t := range a.docTabs.Peek() {
		if t.dirty() {
			out = append(out, t)
		}
	}
	return out
}

// askDiscardDocs asks before unsaved edits are dropped, and runs then once
// the person agrees to discard them. The window is brought up first: a quit
// from the tray or a switch from a notification can ask while it is hidden.
func (a *app) askDiscardDocs(dirty []*docTab, then func()) {
	if len(dirty) == 0 {
		if then != nil {
			then()
		}
		return
	}
	a.showWindow()
	names := make([]string, 0, len(dirty))
	for _, t := range dirty {
		names = append(names, t.name())
	}
	a.docCloseFor = nil
	a.docCloseThen = then
	a.docCloseName.Set(strings.Join(names, ", "))
	a.docCloseOpen.Set(true)
}

// discardDocs puts every dirty tab back to its saved text: the unsaved edits
// are dropped and the editor reads clean again. Every tab goes back to its
// saved copy, and the editor buffer with it even when no tab is selected,
// so nothing the editor still holds can mark a tab dirty again.
func (a *app) discardDocs() {
	a.syncDocToActive()
	active := a.activeDoc()
	for _, t := range a.docTabs.Peek() {
		if t.dirty() {
			t.text = normalizeNewlines(t.saved)
		}
	}
	if active != nil {
		a.applyDocTab(active)
	} else {
		a.docEd.Buffer.Reset("")
		a.docText.Set("")
		a.docDirty.Set(false)
	}
	a.refreshDocTabs()
}

// docCloseDialog confirms losing unsaved edits: closing one dirty tab, or
// leaving the chat or the app with dirty tabs still open.
func (a *app) docCloseDialog() {
	ui.Dialog(a.docCloseOpen, func(panel ui.Element) {
		panel.Style(s.Width(400), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(func() string {
			if a.docCloseFor == nil {
				return tr("Discard unsaved changes?", "丢弃未保存的修改？")
			}
			return tr("Close without saving?", "不保存就关闭？")
		}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string {
			if a.docCloseFor == nil {
				return tr("Changes to ", "文件 ") + a.docCloseName.Get() + tr(" have not been saved. Continuing discards them.", " 的修改尚未保存，继续操作会丢弃这些修改。")
			}
			return tr("Changes to ", "文件 ") + a.docCloseName.Get() + tr(" have not been saved. Closing the tab discards them.", " 的修改尚未保存，关闭标签会丢弃这些修改。")
		}).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(3))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() {
				a.docCloseFor = nil
				a.docCloseThen = nil
				a.docCloseOpen.Set(false)
			})
			ui.PrimaryButton(func() string {
				if a.docCloseFor == nil {
					return tr("Discard and continue", "丢弃并继续")
				}
				return tr("Discard and close", "丢弃并关闭")
			}).OnClick(func() {
				t := a.docCloseFor
				then := a.docCloseThen
				a.docCloseFor = nil
				a.docCloseThen = nil
				a.docCloseOpen.Set(false)
				if t != nil {
					a.closeDocTab(t)
				}
				if then != nil {
					a.discardDocs()
					then()
				}
			})
		})
	})
}
