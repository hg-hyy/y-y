package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"yy/internal/ui/kit"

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

// isImagePath reports whether a path names an image file the preview decodes.
func isImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

// loadImageTab opens an image in a tab of the editor panel, or switches to
// the tab already showing it, keeping the text document on show current. A
// file image has its path; a pasted image has no path and is named by title.
func (a *app) loadImageTab(path, title string, bmp *ui.Bitmap, w, h int) {
	if path != "" {
		for _, t := range a.docTabs.Peek() {
			if t.path != "" && sameDocPath(t.path, path) {
				a.activateDoc(t.id)
				return
			}
		}
	} else if title != "" {
		for _, t := range a.docTabs.Peek() {
			if t.img != nil && t.path == "" && t.title == title {
				a.activateDoc(t.id)
				return
			}
		}
	}
	a.syncDocToActive()
	var reuse *docTab
	if cur := a.activeDoc(); cur != nil && cur.path == "" && cur.text == "" && cur.img == nil && cur.title == "" {
		reuse = cur
	}
	if reuse != nil {
		reuse.path, reuse.title = path, title
		reuse.saved, reuse.text = "", ""
		reuse.img, reuse.imgW, reuse.imgH = bmp, w, h
		a.docSel.Set(reuse.id)
		a.applyDocTab(reuse)
		a.refreshDocTabs()
		return
	}
	a.docSeq++
	t := &docTab{id: a.docSeq, path: path, title: title, img: bmp, imgW: w, imgH: h}
	a.docTabs.Update(func(ts []*docTab) []*docTab { return append(ts, t) })
	a.docSel.Set(t.id)
	a.applyDocTab(t)
}

// docZoomSteps are the zoom levels of the image preview, in percent of the
// image's own size; 0 shows the image fitted to the panel.
var docZoomSteps = []int{25, 50, 75, 100, 125, 150, 200, 300, 400}

// docZoomIn steps the image preview up one level: from the fitted view to
// 100% and then through the steps, stopping at the largest.
func (a *app) docZoomIn() {
	cur := a.docZoom.Peek()
	if cur <= 0 {
		a.docZoom.Set(100)
		return
	}
	for _, z := range docZoomSteps {
		if z > cur {
			a.docZoom.Set(z)
			return
		}
	}
	a.docZoom.Set(docZoomSteps[len(docZoomSteps)-1])
}

// docZoomOut steps the image preview down one level: from the fitted view to
// 75% and then through the steps, stopping at the smallest.
func (a *app) docZoomOut() {
	cur := a.docZoom.Peek()
	if cur <= 0 {
		a.docZoom.Set(75)
		return
	}
	prev := 0
	for _, z := range docZoomSteps {
		if z >= cur {
			break
		}
		prev = z
	}
	if prev == 0 {
		prev = docZoomSteps[0]
	}
	a.docZoom.Set(prev)
}

// docImageState is what the image preview shows: the bitmap and its zoom in
// percent, 0 when fitted to the panel.
type docImageState struct {
	bmp  *ui.Bitmap
	zoom int
}

// docImageView shows the image the editor panel is previewing: zoom controls
// above it, and the image fitted inside the panel or at its zoomed size in a
// canvas that scrolls both ways.
func (a *app) docImageView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8, 8, 8), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
			a.iconButton(tr("Zoom out", "缩小"), kit.MinusIcon, a.docZoomOut)
			ui.Text(func() string {
				z := a.docZoom.Get()
				if z <= 0 {
					return tr("Fit", "适应")
				}
				return fmt.Sprintf("%d%%", z)
			}).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			a.iconButton(tr("Zoom in", "放大"), kit.PlusIcon, a.docZoomIn)
			ui.Show(func() bool { return a.docZoom.Get() > 0 }, func() {
				ui.ButtonBase().Label(tr("Fit to panel", "适应窗口")).Tooltip(tr("Fit to panel", "适应窗口")).
					OnClick(func() { a.docZoom.Set(0) }).
					Style(s.Height(22), s.Padding(0, 8), s.Radius(6), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(bgField))).
					Children(func() {
						ui.Text(tr("Fit", "适应窗口")).Style(s.FontSize(11), s.TextColor(fgMuted))
					})
			}, nil)
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(func() docImageState {
				return docImageState{bmp: a.docImg.Get(), zoom: a.docZoom.Get()}
			}, func(st docImageState) {
				if st.bmp == nil {
					return
				}
				if st.zoom <= 0 {
					ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
						s.Align(s.Center), s.Justify(s.Center), s.Padding(10)).Children(func() {
						ui.Image(st.bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
					})
					return
				}
				w, h := st.bmp.Size()
				scale := float32(st.zoom) / 100
				ui.ScrollView().Style(s.Overflow(s.ScrollBoth), s.Grow(1), s.Width(s.Fill), s.Height(s.Fill),
					s.MinHeight(0), s.Padding(10)).Children(func() {
					ui.Image(st.bmp).Fit(ui.Contain).
						Style(s.Width(float32(w)*scale), s.Height(float32(h)*scale))
				})
			})
		})
	})
}
