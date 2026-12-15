package main

import (
	"net/url"
	"strings"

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
			a.iconButton("Back", chevronLeftIcon, a.webBack)
			a.iconButton("Forward", chevronRightIcon, a.webForward)
			a.iconButton("Reload", refreshIcon, a.webReload)
			field := ui.TextInput(a.webAddr).Placeholder("go.dev or a search")
			field.OnSubmit(func() { a.openPage(a.webAddr.Peek()) })
			field.Style(s.Grow(1), s.Height(28), s.Padding(4, 8), s.Radius(8),
				s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
				s.FontSize(12), s.TextColor(fgText))
		})
		// The page fills the panel once the web view is made; before that,
		// the start page. Show builds the branch as the flag turns over, so
		// the page appears the moment the engine has one.
		ui.Show(func() bool { return a.webOn.Get() }, func() {
			if v := a.browser; v != nil && !v.IsDestroyed() {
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
		ui.Icon(globeIcon).Style(s.FontSize(24), s.TextColor(fgFaint))
		ui.Text("Open a web page").Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(fgText))
		ui.Text("Type an address above, and the page shows here beside the chat.").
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
	addr := normalizeURL(raw)
	if addr == "" {
		a.webNote.Set("Enter an address, such as go.dev")
		return
	}
	a.webAddr.Set(addr)
	a.webNote.Set("")
	v := a.browser
	if v != nil && !v.IsDestroyed() {
		a.loadPage(v, addr)
		return
	}
	if a.webMaking {
		return
	}
	a.webMaking = true
	win := a.win
	go func() {
		defer func() { a.post(func() { a.webMaking = false }) }()
		if win == nil {
			a.post(func() { a.webNote.Set("The window is not ready for a page yet.") })
			return
		}
		made, err := win.NewWebView(mygo.WebViewOptions{BackgroundColor: a.backgroundHex()})
		if err != nil {
			msg := err.Error()
			a.post(func() { a.webNote.Set("Could not make a web view: " + msg) })
			return
		}
		a.post(func() {
			a.browser = made
			a.webOn.Set(true)
		})
		if err := made.Page().LoadURL(addr); err != nil {
			msg := err.Error()
			a.post(func() { a.webNote.Set("Could not load " + addr + ": " + msg) })
		}
	}()
}

// loadPage puts a page in a web view made already.
func (a *app) loadPage(v *mygo.WebView, addr string) {
	go func() {
		if err := v.Page().LoadURL(addr); err != nil {
			msg := err.Error()
			a.post(func() { a.webNote.Set("Could not load " + addr + ": " + msg) })
		}
	}()
}

func (a *app) webBack() {
	if v := a.browser; v != nil && !v.IsDestroyed() && v.Page().CanGoBack() {
		v.Page().GoBack()
	}
}

func (a *app) webForward() {
	if v := a.browser; v != nil && !v.IsDestroyed() && v.Page().CanGoForward() {
		v.Page().GoForward()
	}
}

func (a *app) webReload() {
	if v := a.browser; v != nil && !v.IsDestroyed() {
		v.Page().Reload()
	}
}

// backgroundHex is the window's own background, which fills a web view until
// its page paints.
func (a *app) backgroundHex() string {
	if a.c != nil && a.c.Theme().Dark {
		return "#08080A"
	}
	return "#EFEFF2"
}

// normalizeURL turns what the user typed into an address: one already, or a
// search of what reads as words.
func normalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "about:") {
		return raw
	}
	if strings.HasPrefix(raw, "localhost") || strings.HasPrefix(raw, "127.") {
		return "http://" + raw
	}
	host := raw
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if strings.ContainsAny(host, " ") || !strings.Contains(host, ".") {
		return "https://duckduckgo.com/?q=" + url.QueryEscape(raw)
	}
	return "https://" + raw
}
