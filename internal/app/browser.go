package app

import (
	"os"
	"path/filepath"
	"strings"
	"yy/internal/applog"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// webStarts are the pages the empty browser offers.
var webStarts = []string{"go.dev", "github.com", "developer.mozilla.org", "news.ycombinator.com"}

// webPanel is the page the panel shows, under its address bar.
func (a *app) webPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(1),
			s.Padding(0, 5)).Children(func() {
			a.iconButton(tr("Back", "后退"), kit.ChevronLeftIcon, a.webBack)
			a.iconButton(tr("Forward", "前进"), kit.ChevronRightIcon, a.webForward)
			a.iconButton(tr("Reload", "刷新"), kit.RefreshIcon, a.webReload)
			field := ui.TextInput(a.webAddr).Placeholder(tr("go.dev or a search", "输入网址或搜索内容"))
			field.OnSubmit(func() { a.openPage(a.webAddr.Peek()) })
			field.Style(s.Grow(1), s.Height(28), s.Padding(4, 8), s.Radius(8),
				s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
				s.FontSize(12), s.TextColor(fgText))
		})
		// The page fills the panel once the web view is made; before that,
		// the start page. Show builds the branch as the flag turns over, so
		// the page appears the moment the engine has one.
		ui.Show(func() bool { return a.webOn.Get() }, func() {
			if v := a.currentBrowser(); v != nil && !v.IsDestroyed() {
				ui.WebView(v).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		}, a.webStart)
	})
}

// webStart is what the browser shows before a page: the address bar, and what
// to try in it.
func (a *app) webStart() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(9), s.Padding(24)).Children(func() {
		ui.Icon(kit.WebIcon).Style(s.FontSize(24), s.TextColor(fgFaint))
		ui.Text(tr("Open a web page", "打开网页")).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(fgText))
		ui.Text(tr("Type an address above, and the page shows here beside the chat.", "在上方输入地址，网页会显示在聊天旁边。")).
			Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3), s.TextAlign(s.Center))
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.Justify(s.Center), s.PaddingTop(4)).Children(func() {
			for _, addr := range webStarts {
				a.webChip(addr)
			}
		})
		ui.Show(func() bool { return a.webNote.Get() != "" }, func() {
			ui.Text(func() string { return a.webNote.Get() }).
				Style(s.FontSize(11), s.TextColor(fgDanger), s.MaxLines(3), s.TextAlign(s.Center), s.PaddingTop(4))
		}, nil)
	})
}

// webChip opens one of the pages the empty browser offers.
func (a *app) webChip(addr string) {
	ui.ButtonBase().Label(addr).OnClick(func() { a.openPage(addr) }).
		Style(s.Padding(5, 10), s.Radius(999), s.Background(bgField), s.BorderWidth(1),
			s.BorderColor(fgBorder), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(addr).Style(s.FontSize(11.5), s.TextColor(fgMuted))
		})
}

// openPage loads a page in the panel's browser, making the web view the first
// time and keeping it after, so that going back and forth costs nothing.
func (a *app) openPage(raw string) {
	raw = strings.TrimSpace(raw)
	if isLocalPage(raw) {
		a.openLocalPage(raw)
		return
	}
	addr := normalizeURL(raw)
	if addr == "" {
		a.webNote.Set(tr("Enter an address, such as go.dev", "请输入网址，例如 go.dev"))
		return
	}
	a.webAddr.Set(addr)
	a.webNote.Set("")
	a.loadInWebView(addr, func(p *mygo.Page) error { return p.LoadURL(addr) })
}

// openLocalPage shows a local HTML file typed into the address bar in the
// panel's browser, as a file:// page. Model-written pages never come here:
// they open in the untrusted preview through isPreviewPage.
func (a *app) openLocalPage(path string) {
	a.panelTab.Set(tabWeb)
	a.webAddr.Set(path)
	a.webNote.Set("")
	a.loadInWebView(path, func(p *mygo.Page) error { return p.LoadFile(path) })
}

// isLocalPage reports whether what was typed into the address bar is an HTML
// page file on disk, which the browser shows as a file:// page.
func isLocalPage(raw string) bool {
	if raw == "" || strings.Contains(raw, "://") || !filepath.IsAbs(raw) || !isHTMLPage(raw) {
		return false
	}
	info, err := os.Stat(raw)
	return err == nil && !info.IsDir()
}

// isHTMLPage reports whether a file is an HTML page, the kind the trusted
// browser may open from disk.
func isHTMLPage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".xhtml":
		return true
	}
	return false
}

// loadInWebView loads target in the panel's web view, making the view the
// first time and reusing it after.
func (a *app) loadInWebView(target string, load func(p *mygo.Page) error) {
	if v := a.currentBrowser(); v != nil && !v.IsDestroyed() {
		go func() {
			if err := load(v.Page()); err != nil {
				msg := err.Error()
				a.post(func() { a.webNote.Set(tr("Could not load ", "无法加载 ") + target + tr(": ", "：") + msg) })
			}
		}()
		return
	}
	if a.webMaking {
		return
	}
	if a.win == nil {
		a.webNote.Set(tr("The window is not ready for a page yet.", "窗口尚未就绪，暂时无法显示网页。"))
		return
	}
	a.webMaking = true
	go func() {
		defer a.post(func() { a.webMaking = false })
		made, err := a.newBrowserView()
		if err != nil {
			msg := err.Error()
			a.post(func() { a.webNote.Set(tr("Could not make a web view: ", "无法创建网页视图：") + msg) })
			return
		}
		if err := load(made.Page()); err != nil {
			msg := err.Error()
			a.post(func() { a.webNote.Set(tr("Could not load ", "无法加载 ") + target + tr(": ", "：") + msg) })
		}
	}()
}

// currentBrowser returns the panel's web view when it has been made, and nil
// before. Safe from any goroutine.
func (a *app) currentBrowser() *mygo.WebView {
	a.webMu.Lock()
	defer a.webMu.Unlock()
	return a.browser
}

// setBrowser records the panel's web view. Safe from any goroutine.
func (a *app) setBrowser(v *mygo.WebView) {
	a.webMu.Lock()
	a.browser = v
	a.webMu.Unlock()
}

// newBrowserView returns the panel's web view, making it when there is none.
// It is safe to call from any goroutine: the web view is made on the main
// thread, and the panel switches to its page once it exists.
func (a *app) newBrowserView() (*mygo.WebView, error) {
	if v := a.currentBrowser(); v != nil && !v.IsDestroyed() {
		return v, nil
	}
	if a.win == nil {
		return nil, errNoBrowserWindow
	}
	a.webMakeMu.Lock()
	defer a.webMakeMu.Unlock()
	if v := a.currentBrowser(); v != nil && !v.IsDestroyed() {
		return v, nil
	}
	made, err := a.win.NewWebView(mygo.WebViewOptions{BackgroundColor: a.backgroundHex()})
	if err != nil {
		return nil, err
	}
	a.setBrowser(made)
	a.post(func() {
		a.webOn.Set(true)
		a.panel.Set(true)
		a.panelTab.Set(tabWeb)
	})
	return made, nil
}

func (a *app) webBack() {
	if v := a.currentBrowser(); v != nil && !v.IsDestroyed() && v.Page().CanGoBack() {
		v.Page().GoBack()
	}
}

func (a *app) webForward() {
	if v := a.currentBrowser(); v != nil && !v.IsDestroyed() && v.Page().CanGoForward() {
		v.Page().GoForward()
	}
}

// webReload reloads the page in the panel's web view. When the view is not
// there (it was never made, or it was destroyed), the address is loaded
// again, which makes the view.
func (a *app) webReload() {
	addr := strings.TrimSpace(a.webAddr.Peek())
	v := a.currentBrowser()
	if v == nil || v.IsDestroyed() {
		applog.Printf("web reload: no live view, reopening %q", addr)
		if addr != "" {
			a.openPage(addr)
		}
		return
	}
	applog.Printf("web reload: %s", addr)
	go v.Page().Reload()
}

// backgroundHex is the window's own background, which fills a web view until
// its page paints.
func (a *app) backgroundHex() string {
	if a.c != nil && a.c.Theme().Dark {
		return "#08080A"
	}
	return "#EFEFF2"
}
