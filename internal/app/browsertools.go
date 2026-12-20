package app

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo"

	"yy/internal/runtime"
	"yy/internal/tools"
)

// errNoBrowserWindow is what the browser tools report when there is no window
// with a right-panel browser to drive: headless runs and tests have none.
var errNoBrowserWindow = errors.New("the right-panel browser is only available in the yy window; this run has no window to show it in")

// mygoPage adapts the window's web page to the runtime kernel's Page, so the
// browser tools' logic lives in the kernel and the window only supplies the
// page.
type mygoPage struct{ p *mygo.Page }

func (m mygoPage) URL() string { return m.p.URL() }

func (m mygoPage) IsLoading() bool { return m.p.IsLoading() }

func (m mygoPage) EvalContext(ctx context.Context, code string) (any, error) {
	return m.p.EvalContext(ctx, code)
}

func (m mygoPage) OnDOMReady(fn func()) func() { return m.p.OnDOMReady(fn) }

func (m mygoPage) LoadURL(url string) error { return m.p.LoadURL(url) }

func (m mygoPage) LoadFile(path string) error { return m.p.LoadFile(path) }

// browser returns the browser tools' way into the right-panel page: it makes
// the view when there is none and shows the panel on its Web page tab.
func (a *app) browserTools() *runtime.Browser {
	return &runtime.Browser{
		Page: func() (runtime.Page, error) {
			v, err := a.newBrowserView()
			if err != nil {
				return nil, err
			}
			return mygoPage{v.Page()}, nil
		},
		Show: func(addr string) {
			a.post(func() {
				a.webAddr.Set(addr)
				a.webNote.Set("")
				a.panel.Set(true)
				a.panelTab.Set(tabWeb)
			})
		},
	}
}

// browserPage returns the right-panel browser's page as the kernel sees it,
// showing the panel on its Web page tab.
func (a *app) browserPage() (runtime.Page, error) {
	b := a.browserTools()
	page, err := b.Page()
	if err != nil {
		return nil, err
	}
	a.post(func() {
		a.panel.Set(true)
		a.panelTab.Set(tabWeb)
	})
	return page, nil
}

// browserOpen shows a web address or a local HTML file in the right-panel
// browser, making the browser the first time, and waits until the page has
// loaded. It is the browser tools' way in: the model calls it before reading
// or acting on a page.
func (a *app) browserOpen(ctx context.Context, in tools.BrowserOpenInput) (string, error) {
	raw := strings.TrimSpace(in.URL)
	if isLocalPage(raw) {
		// A local HTML file never loads in the trusted browser from a tool:
		// model-written pages open in the untrusted preview, and a path from
		// the model must not read files outside the workspace through it.
		return toolText("", errors.New("browser_open opens http and https addresses only; local HTML files open in the untrusted artifact preview"))
	}
	out, err := a.browserTools().Open(ctx, raw, false)
	if err != nil {
		return toolText("", err)
	}
	return out, nil
}

// browserSnapshot reads the right-panel browser page: its title and address,
// the numbered interactive elements that browser_click and browser_type take
// as ref, and the visible text.
func (a *app) browserSnapshot(ctx context.Context, in tools.BrowserSnapshotInput) (string, error) {
	out, err := a.browserTools().Snapshot(ctx, in.MaxChars)
	if err != nil {
		return toolText("", err)
	}
	return out, nil
}

// browserClick clicks an element in the right-panel browser page, named by
// its snapshot ref or by a CSS selector, and reports the page it ends up on.
func (a *app) browserClick(ctx context.Context, in tools.BrowserClickInput) (string, error) {
	out, err := a.browserTools().Click(ctx, in.Ref, in.Selector)
	if err != nil {
		return toolText("", err)
	}
	return out, nil
}

// browserType types text into an input in the right-panel browser page,
// optionally pressing Enter (or submitting its form) afterwards.
func (a *app) browserType(ctx context.Context, in tools.BrowserTypeInput) (string, error) {
	out, err := a.browserTools().Type(ctx, in.Text, in.Ref, in.Selector, in.Submit)
	if err != nil {
		return toolText("", err)
	}
	return out, nil
}

// browserEval runs JavaScript in the right-panel browser page and returns its
// result as text or JSON.
func (a *app) browserEval(ctx context.Context, in tools.BrowserEvalInput) (string, error) {
	out, err := a.browserTools().Eval(ctx, in.Script)
	if err != nil {
		return toolText("", err)
	}
	return out, nil
}

// The snapshot types and formatters live in the runtime kernel; these aliases
// keep the app's tests and call sites reading the same names.
type (
	snapshotData    = runtime.SnapshotData
	snapshotElement = runtime.SnapshotElement
	actionResult    = runtime.ActionResult
)

func targetExpr(ref int, selector string) (string, error) {
	return runtime.TargetExpr(ref, selector)
}

func typeJS(target, text string, submit bool) string {
	return runtime.TypeJS(target, text, submit)
}

func formatSnapshot(s snapshotData, maxChars int) string {
	return runtime.FormatSnapshot(s, maxChars)
}

func formatEvalResult(v any) string {
	return runtime.FormatEvalResult(v)
}

func truncateChars(s string, max int) string {
	return runtime.TruncateChars(s, max)
}
