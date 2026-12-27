// Preview web view: loading pages into the untrusted preview view, the
// per-chat preview page ownership checks, and the Preview panel itself.
package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// loadInPreview loads target in the preview page, making it the first time.
func (a *app) loadInPreview(target string) {
	if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
		go func() {
			if err := v.Page().LoadURL(target); err != nil {
				msg := err.Error()
				a.post(func() { a.previewNote.Set(tr("Could not preview: ", "无法预览：") + msg) })
			}
		}()
		return
	}
	a.previewMu.Lock()
	if a.previewMaking {
		// A view is being made: keep the latest target, so a second preview
		// asked for meanwhile is not lost and the last one wins.
		a.previewPending = target
		a.previewMu.Unlock()
		return
	}
	if a.win == nil {
		a.previewMu.Unlock()
		a.previewNote.Set(tr("The window is not ready for a preview yet.", "窗口尚未就绪，暂时无法预览。"))
		return
	}
	a.previewMaking = true
	a.previewMu.Unlock()
	go func() {
		made, err := a.newPreviewView()
		if err != nil {
			msg := err.Error()
			a.post(func() {
				a.previewMu.Lock()
				a.previewMaking = false
				a.previewPending = ""
				a.previewMu.Unlock()
				a.previewNote.Set(tr("Could not make the preview: ", "无法创建预览视图：") + msg)
			})
			return
		}
		load := target
		for {
			a.previewMu.Lock()
			if a.previewPending != "" {
				load = a.previewPending
				a.previewPending = ""
			}
			a.previewMu.Unlock()
			if err := made.Page().LoadURL(load); err != nil {
				msg := err.Error()
				a.post(func() { a.previewNote.Set(tr("Could not preview: ", "无法预览：") + msg) })
			}
			a.previewMu.Lock()
			if a.previewPending == "" {
				a.previewMaking = false
				a.previewMu.Unlock()
				return
			}
			a.previewMu.Unlock()
		}
	}()
}

// previewViewOptions is the page options of the preview web view: untrusted,
// with DevTools off and window.yy.send for sending a message back to the
// chat, so a page the model wrote can only draw in its own view and send
// text.
func previewViewOptions() mygo.PageOptions {
	return mygo.PageOptions{Untrusted: true, DevTools: mygo.DevToolsDisabled, PreloadScript: artifactPreloadScript}
}

// newPreviewView makes the untrusted web view the preview shows.
func (a *app) newPreviewView() (*mygo.WebView, error) {
	if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
		return v, nil
	}
	if a.win == nil {
		return nil, fmt.Errorf("the window is not ready")
	}
	a.previewMakeMu.Lock()
	defer a.previewMakeMu.Unlock()
	if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
		return v, nil
	}
	made, err := a.win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: a.backgroundHex(),
		Page:            previewViewOptions(),
	})
	if err != nil {
		return nil, err
	}
	a.setPreview(made)
	a.post(func() { a.previewOn.Set(true) })
	return made, nil
}

// currentPreview returns the preview page, nil before it is made.
func (a *app) currentPreview() *mygo.WebView {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	return a.preview
}

// setPreview records the preview page.
func (a *app) setPreview(v *mygo.WebView) {
	a.previewMu.Lock()
	a.preview = v
	if v != nil && !v.IsDestroyed() {
		a.previewPg = v.Page()
	} else {
		a.previewPg = nil
	}
	a.previewMu.Unlock()
}

// previewCallerPage is the page of the preview web view, nil before it is
// made or once it is gone: only it may send a message back to the chat.
func (a *app) previewCallerPage() *mygo.Page {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	if a.preview != nil && a.preview.IsDestroyed() {
		return nil
	}
	return a.previewPg
}

// previewShowing reports whether the preview is showing artifact id.
func (a *app) previewShowing(id string) bool {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	return a.previewID == id
}

// previewPanel is the panel's artifact tool: what it shows and the untrusted
// page.
func (a *app) previewPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8),
			s.Padding(0, 12)).Children(func() {
			ui.Icon(kit.FileIcon).Style(s.FontSize(15), s.TextColor(fgAccent))
			ui.Text(func() string {
				addr := a.previewAddr.Get()
				if addr == "" {
					return tr("No artifact", "没有成品")
				}
				return filepath.Base(addr)
			}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			ui.Show(func() bool { return a.previewAddr.Get() != "" }, func() {
				a.iconButton(tr("Reload", "刷新"), kit.RefreshIcon, a.reloadPreview)
			}, nil)
			ui.Text(tr("untrusted", "不受信任")).Style(s.FontSize(10), s.TextColor(fgMuted),
				s.Padding(2, 7), s.Radius(999), s.Background(bgField))
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.previewOn.Get() && a.previewAddr.Get() != "" }, func() {
			if v := a.currentPreview(); v != nil && !v.IsDestroyed() {
				ui.WebView(v).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		}, func() {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
				s.Gap(9), s.Padding(24)).Children(func() {
				ui.Icon(kit.FileIcon).Style(s.FontSize(24), s.TextColor(fgFaint))
				ui.Text(tr("Open an artifact to preview it here", "打开一个成品在这里预览")).
					Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(fgText))
				ui.Text(func() string { return a.previewNote.Get() }).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3))
			})
		})
	})
}
