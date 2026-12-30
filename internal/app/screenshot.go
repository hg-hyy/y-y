// Taking a screenshot into the composer: the Screenshot shortcut captures
// the screen with the desktop package and attaches the image to the
// message being written, like a pasted picture.
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/desktop"
)

// screenshotTimeout bounds one capture.
const screenshotTimeout = 10 * time.Second

// takeScreenshot captures the screen off the main thread and attaches it
// to the composer. A platform without desktop capture says so in a toast.
func (a *app) takeScreenshot() {
	if a.c == nil {
		return
	}
	if err := desktopReady(); err != nil {
		a.c.Toast(tr("Screenshots are not available on this system.", "当前系统不支持截图。"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), screenshotTimeout)
	go func() {
		defer cancel()
		data, w, h, err := desktop.Screenshot(ctx)
		if err != nil {
			a.post(func() {
				if a.c != nil {
					a.c.Toast(tr("Could not take a screenshot: ", "无法截图：") + err.Error())
				}
			})
			return
		}
		if len(data) == 0 {
			a.post(func() {
				if a.c != nil {
					a.c.Toast(tr("Could not take a screenshot: the capture was empty.", "无法截图：截图为空。"))
				}
			})
			return
		}
		if len(data) > maxPastedImage {
			a.post(func() {
				if a.c != nil {
					a.c.Toast(tr("The screenshot is too large (over 12 MB).", "截图太大（超过 12 MB）。"))
				}
			})
			return
		}
		data, w, h = shrinkShot(data, w, h)
		a.post(func() { a.attachScreenshot(data, w, h) })
	}()
}

// attachScreenshot adds a captured PNG to the composer's attachments on the
// main thread, named like a pasted picture.
func (a *app) attachScreenshot(data []byte, w, h int) {
	if a.c == nil {
		return
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		a.c.Toast(tr("Could not read the screenshot: ", "无法读取截图：") + err.Error())
		return
	}
	id := a.nextID()
	at := &attachment{id: id, name: fmt.Sprintf("screenshot-%d.png", id), mediaType: "image/png", data: data, bmp: bmp, w: w, h: h}
	if at.w <= 0 || at.h <= 0 {
		at.w, at.h = bmp.Size()
	}
	a.atts.Update(func(list []*attachment) []*attachment { return append(list, at) })
	a.c.Toast(tr("Screenshot attached", "已添加截图"))
}
