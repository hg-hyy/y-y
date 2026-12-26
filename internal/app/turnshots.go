// Screenshots: pictures the browser and desktop screenshot tools take are
// shown in the chat under the reply, so the person sees what the agent saw.
package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// reportShot hands a screenshot a tool took to the turn's chat card. Headless
// runs have no onShot and leave it out.
func (a *app) reportShot(ctx context.Context, sh *shot) {
	rc := runFrom(ctx)
	if rc == nil || rc.onShot == nil || sh == nil || len(sh.Data) == 0 {
		return
	}
	rc.onShot(sh)
}

// addTurnShot puts a screenshot under the reply as a thumbnail that opens its
// preview in the panel. Screenshots of one turn keep distinct names, so each
// opens its own tab.
func (a *app) addTurnShot(t *turn, sh *shot) {
	if t == nil || sh == nil || len(sh.Data) == 0 {
		return
	}
	bmp, err := ui.DecodeBitmap(sh.Data)
	if err != nil || bmp == nil {
		return
	}
	if t.shots == nil {
		t.shots = ui.NewSignalFunc[[]*attachment](nil, nil)
	}
	a.ids++
	at := &attachment{
		id:        a.ids,
		name:      uniqueShotName(t.shots.Peek(), sh.Name),
		mediaType: sh.MediaType,
		data:      sh.Data,
		bmp:       bmp,
		w:         sh.W,
		h:         sh.H,
	}
	if at.w <= 0 || at.h <= 0 {
		at.w, at.h = bmp.Size()
	}
	t.shots.Update(func(list []*attachment) []*attachment { return append(list, at) })
	a.pinToEndFor(t)
}

// uniqueShotName names a screenshot so it does not collide with one already
// in the turn: browser.png, then browser-2.png, browser-3.png…
func uniqueShotName(list []*attachment, name string) string {
	if name == "" {
		name = "screenshot.png"
	}
	taken := func(n string) bool {
		for _, at := range list {
			if at.name == n {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s-%d%s", base, i, ext); !taken(n) {
			return n
		}
	}
}

// turnShots shows the screenshots the turn's tools took, as thumbnails under
// the answer. A press opens the picture in the panel's preview tab.
func (a *app) turnShots(t *turn) {
	if t == nil || t.shots == nil {
		return
	}
	ui.Show(func() bool { return len(t.shots.Get()) > 0 }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.For(t.shots, func(at *attachment) int { return at.id }, func(at *attachment) {
				if at.bmp == nil {
					return
				}
				ui.ButtonBase().Label(tr("Preview ", "预览 ")+at.name).
					Tooltip(fmt.Sprintf("%s · %d × %d", at.name, at.w, at.h)).
					OnClick(func() { a.previewAttachment(at) }).
					Style(s.Radius(10), s.Cursor(s.CursorPointer), s.BorderWidth(1),
						s.BorderColor(fgBorder), s.Overflow(s.Clip)).
					Children(func() {
						ui.Image(at.bmp).Fit(ui.Cover).Style(s.Width(160), s.Height(110), s.Radius(9))
					})
			})
		})
	}, nil)
}
