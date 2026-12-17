package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// decodeImageFile decodes an image file the editor panel previews: PNG,
// JPEG and GIF, shrunk to fit a preview so a huge photo does not hold all its
// pixels. It reports false for anything else, which is opened as text.
func decodeImageFile(data []byte) (*ui.Bitmap, bool) {
	bmp, err := ui.DecodeBitmapScaled(data, 2048)
	if err != nil || bmp == nil {
		return nil, false
	}
	return bmp, true
}

// loadImageTab opens an image in a tab of the editor panel, or switches to
// the tab already showing it, keeping the text document on show current.
func (a *app) loadImageTab(path string, bmp *ui.Bitmap, w, h int) {
	if path != "" {
		for _, t := range a.docTabs.Peek() {
			if t.path != "" && sameDocPath(t.path, path) {
				a.activateDoc(t.id)
				return
			}
		}
	}
	a.syncDocToActive()
	var reuse *docTab
	if cur := a.activeDoc(); cur != nil && cur.path == "" && cur.text == "" && cur.img == nil {
		reuse = cur
	}
	if reuse != nil {
		reuse.path = path
		reuse.saved, reuse.text = "", ""
		reuse.img, reuse.imgW, reuse.imgH = bmp, w, h
		a.docSel.Set(reuse.id)
		a.applyDocTab(reuse)
		a.refreshDocTabs()
		return
	}
	a.docSeq++
	t := &docTab{id: a.docSeq, path: path, img: bmp, imgW: w, imgH: h}
	a.docTabs.Update(func(ts []*docTab) []*docTab { return append(ts, t) })
	a.docSel.Set(t.id)
	a.applyDocTab(t)
}

// docImageView shows the image the editor panel is previewing, fitted inside
// the panel with its aspect ratio kept.
func (a *app) docImageView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8, 8, 8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder), s.Padding(10),
			s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(func() *ui.Bitmap { return a.docImg.Get() }, func(bmp *ui.Bitmap) {
				if bmp == nil {
					return
				}
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
			})
		})
	})
}
