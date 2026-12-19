// The browser tools' logic: open a page in the right-panel browser, read its
// text and numbered elements, click, type and evaluate script. The window
// side is behind the Page interface, so headless runs and tests pass a Page
// factory that reports there is no window, and the logic stays testable
// without one.

package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Page is what the browser tools need from the right-panel web view. The
// window's page satisfies it; headless runs have none.
type Page interface {
	URL() string
	IsLoading() bool
	EvalContext(ctx context.Context, code string) (any, error)
	OnDOMReady(fn func()) func()
	LoadURL(url string) error
	LoadFile(path string) error
}

// Browser drives the right-panel page for the browser tools: Page makes the
// view (or reports there is no window), Show tells the window which address
// is loading so the panel opens on its Web tab.
type Browser struct {
	Page func() (Page, error)
	Show func(addr string)
}

func (b *Browser) page() (Page, error) {
	if b == nil || b.Page == nil {
		return nil, errors.New("the right-panel browser is only available in the yy window; this run has no window to show it in")
	}
	return b.Page()
}

// Open shows a web address or a local HTML file in the right-panel browser,
// making the browser the first time, and waits until the page has loaded. It
// is the browser tools' way in: the model calls it before reading or acting
// on a page. local says the address is a web page file on disk.
func (b *Browser) Open(ctx context.Context, raw string, local bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("browser_open needs a url")
	}
	addr := raw
	if !local {
		var err error
		if addr, err = BrowserAddress(raw); err != nil {
			return "", err
		}
	}
	page, err := b.page()
	if err != nil {
		return "", err
	}
	// Listen for DOM ready before loading, so a fast load cannot finish
	// before the subscription exists.
	ready := make(chan struct{}, 1)
	off := page.OnDOMReady(func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	})
	defer off()
	if local {
		err = page.LoadFile(addr)
	} else {
		err = page.LoadURL(addr)
	}
	if err != nil {
		return "", err
	}
	if b.Show != nil {
		b.Show(addr)
	}
	if err := waitDOMReady(ctx, ready, 30*time.Second); err != nil {
		return "", fmt.Errorf("could not load %s: %w", addr, err)
	}
	if err := waitLoaded(ctx, page, 10*time.Second); err != nil {
		return "", fmt.Errorf("could not load %s: %w", addr, err)
	}
	out := "Opened " + addr + PageSummary(ctx, page)
	return out + "\nUse browser_snapshot to read the page's text and elements.", nil
}

// Snapshot reads the right-panel browser page: its title and address, the
// numbered interactive elements that Click and Type take as ref, and the
// visible text.
func (b *Browser) Snapshot(ctx context.Context, maxChars int) (string, error) {
	page, err := b.page()
	if err != nil {
		return "", err
	}
	if IsBlankPage(page) {
		return "No page is open in the right-panel browser; call browser_open first.", nil
	}
	raw, err := evalPage(ctx, page, snapshotJS, 15*time.Second)
	if err != nil {
		return "", err
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("unexpected snapshot from the page: %v", raw)
	}
	var data SnapshotData
	if err := json.Unmarshal([]byte(s), &data); err != nil {
		return "", fmt.Errorf("unexpected snapshot from the page: %w", err)
	}
	return FormatSnapshot(data, maxChars), nil
}

// Click clicks an element in the right-panel browser page, named by its
// snapshot ref or by a CSS selector, and reports the page it ends up on.
func (b *Browser) Click(ctx context.Context, ref int, selector string) (string, error) {
	target, err := TargetExpr(ref, selector)
	if err != nil {
		return "", err
	}
	page, err := b.page()
	if err != nil {
		return "", err
	}
	before := page.URL()
	raw, err := evalPage(ctx, page, ClickJS(target), 15*time.Second)
	if err != nil {
		if isNavigated(err) {
			if werr := waitLoaded(ctx, page, 20*time.Second); werr != nil {
				return "", werr
			}
			return "Clicked the element" + PageSummary(ctx, page), nil
		}
		return "", err
	}
	res, err := parseActionResult(raw)
	if err != nil {
		return "", err
	}
	waitSettle(ctx, page, before)
	return "Clicked " + describeTarget(res) + PageSummary(ctx, page), nil
}

// Type types text into an input in the right-panel browser page, optionally
// pressing Enter (or submitting its form) afterwards.
func (b *Browser) Type(ctx context.Context, text string, ref int, selector string, submit bool) (string, error) {
	if text == "" {
		return "", errors.New("browser_type needs text to type")
	}
	target, err := TargetExpr(ref, selector)
	if err != nil {
		return "", err
	}
	page, err := b.page()
	if err != nil {
		return "", err
	}
	before := page.URL()
	raw, err := evalPage(ctx, page, TypeJS(target, text, submit), 15*time.Second)
	if err != nil {
		if isNavigated(err) {
			if werr := waitLoaded(ctx, page, 20*time.Second); werr != nil {
				return "", werr
			}
			return "Typed into the field" + PageSummary(ctx, page), nil
		}
		return "", err
	}
	res, err := parseActionResult(raw)
	if err != nil {
		return "", err
	}
	if submit {
		waitSettle(ctx, page, before)
	}
	verb := "Typed into "
	if submit {
		verb = "Typed into and submitted "
	}
	return verb + describeTarget(res) + PageSummary(ctx, page), nil
}

// Eval runs JavaScript in the right-panel browser page and returns its result
// as text or JSON.
func (b *Browser) Eval(ctx context.Context, script string) (string, error) {
	script = strings.TrimSpace(script)
	if script == "" {
		return "", errors.New("browser_eval needs a script")
	}
	page, err := b.page()
	if err != nil {
		return "", err
	}
	raw, err := evalPage(ctx, page, script, 30*time.Second)
	if err != nil {
		if isNavigated(err) {
			return "The page navigated before the script answered; call browser_snapshot to see the new page.", nil
		}
		return "", err
	}
	return FormatEvalResult(raw), nil
}

// IsBlankPage reports whether the browser has no page yet: a fresh web view
// sits on about:blank.
func IsBlankPage(page Page) bool {
	if page == nil {
		return true
	}
	u := strings.TrimSpace(page.URL())
	return u == "" || u == "about:blank"
}

// TargetExpr is the JavaScript expression for the element a click or a type
// names: the snapshot ref when given, else the CSS selector. Both are encoded
// as data, never pasted into the script as code.
func TargetExpr(ref int, selector string) (string, error) {
	selector = strings.TrimSpace(selector)
	if ref > 0 && selector != "" {
		return "", errors.New("give either ref or selector, not both")
	}
	if ref > 0 {
		return fmt.Sprintf(`document.querySelector('[data-yy-ref="%d"]')`, ref), nil
	}
	if selector == "" {
		return "", errors.New("give a ref from browser_snapshot or a CSS selector")
	}
	quoted, err := json.Marshal(selector)
	if err != nil {
		return "", err
	}
	return "document.querySelector(" + string(quoted) + ")", nil
}

// evalPage evaluates code in the page. When the page navigated before it
// answered, it waits for the new page and tries once more.
func evalPage(ctx context.Context, page Page, code string, timeout time.Duration) (any, error) {
	call := func() (any, error) {
		c, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return page.EvalContext(c, code)
	}
	v, err := call()
	if err == nil {
		return v, nil
	}
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, fmt.Errorf("the page did not answer within %s", timeout)
	}
	if !isNavigated(err) {
		return nil, err
	}
	if werr := waitLoaded(ctx, page, 15*time.Second); werr != nil {
		return nil, err
	}
	return call()
}

// isNavigated reports whether err is mygo's answer for a page that navigated
// away before it replied. The error type is not exported, so it is matched by
// its text.
func isNavigated(err error) bool {
	return err != nil && strings.Contains(err.Error(), "navigated away")
}

// waitDOMReady waits for the page's DOM-ready event, bounded by timeout and
// the run's context.
func waitDOMReady(ctx context.Context, ready <-chan struct{}, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return fmt.Errorf("timed out after %s waiting for the page to load", timeout)
	}
}

// waitLoaded polls the page until its document is complete, bounded by timeout
// and the run's context.
func waitLoaded(ctx context.Context, page Page, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		state, err := page.EvalContext(c, "document.readyState")
		cancel()
		if err == nil {
			if s, ok := state.(string); ok && s == "complete" {
				return nil
			}
		} else if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the page did not finish loading within %s", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// waitSettle gives a click or a submit a moment to start a navigation, and
// waits for the new page when one starts. A page that stays put, such as one
// whose script updates it in place, returns after the short window.
func waitSettle(ctx context.Context, page Page, before string) {
	deadline := time.Now().Add(700 * time.Millisecond)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		if page.URL() != before || page.IsLoading() {
			_ = waitLoaded(ctx, page, 20*time.Second)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
