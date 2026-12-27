package main

import (
	"errors"

	"github.com/egoist/mygo/plugins/camera"
)

// scanState is the QR scanner: the open camera while the scanner screen is
// shown.
type scanState struct {
	cam *camera.Camera // UI thread only
}

func newScanState() *scanState { return &scanState{} }

// startScan opens the scanner screen and starts the camera. A platform
// without a camera (desktop, tests) shows the reason and offers the paste
// fallback instead of failing.
func (a *app) startScan() {
	a.scanNote.Set("")
	if a.win == nil {
		a.scanNote.Set("当前环境无法打开相机扫码；可以点「粘贴配对链接」，粘贴从桌面端复制来的配对链接。")
		a.screen.Set("scan")
		return
	}
	if a.scan.cam != nil {
		a.screen.Set("scan")
		return
	}
	cam, err := camera.New(a.win, camera.Options{OnCode: func(code camera.Code) {
		a.post(func() { a.onScanCode(code.Text) })
	}})
	if err != nil {
		msg := "无法打开相机：" + err.Error()
		if errors.Is(err, errors.ErrUnsupported) {
			msg = "当前平台不支持扫码；可以点「粘贴配对链接」，粘贴从桌面端复制来的配对链接。"
		}
		a.scanNote.Set(msg)
		a.screen.Set("scan")
		return
	}
	a.scan.cam = cam
	a.screen.Set("scan")
}

// stopScan closes the camera, if it is open.
func (a *app) stopScan() {
	if a.scan == nil || a.scan.cam == nil {
		return
	}
	cam := a.scan.cam
	a.scan.cam = nil
	cam.Destroy()
}

// closeScan leaves the scanner screen for the pairing form.
func (a *app) closeScan() {
	a.stopScan()
	a.scanNote.Set("")
	if a.screen.Peek() == "scan" {
		a.screen.Set("pair")
	}
}

// onScanCode handles one QR code the camera read. A valid pairing link fills
// the form and starts pairing; anything else keeps the scanner open with the
// reason.
func (a *app) onScanCode(text string) {
	if a.screen.Peek() != "scan" {
		return
	}
	if _, err := parsePairLink(text); err != nil {
		a.scanNote.Set("这个二维码无法识别：" + err.Error())
		return
	}
	a.stopScan()
	a.scanNote.Set("")
	a.applyPairLink(text)
}

// enqueueScanCode lets a test deliver a scanned code on the window thread as
// the camera would.
func (a *app) enqueueScanCode(text string) {
	a.post(func() { a.onScanCode(text) })
}

// scanning reports whether the scanner screen is showing.
func (a *app) scanning() bool { return a.screen.Peek() == "scan" }
