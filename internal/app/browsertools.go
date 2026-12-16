package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"yy/internal/tools"
)

// errNoBrowserWindow is what the browser tools report when there is no window
// with a right-panel browser to drive: headless runs and tests have none.
var errNoBrowserWindow = errors.New("the right-panel browser is only available in the yy window; this run has no window to show it in")

// browserOpen shows a web address or a local HTML file in the right-panel
// browser, making the browser the first time, and waits until the page has
// loaded. It is the browser tools' way in: the model calls it before reading
// or acting on a page.
func (a *app) browserOpen(ctx context.Context, in tools.BrowserOpenInput) (string, error) {
	raw := strings.TrimSpace(in.URL)
	if raw == "" {
		return toolText("", errors.New("browser_open needs a url"))
	}
	local := isLocalPage(raw)
	addr := raw
	if !local {
		addr = normalizeURL(raw)
		if addr == "" {
			return toolText("", fmt.Errorf("%q is not an address", raw))
		}
	}
	page, err := a.browserPage()
	if err != nil {
		return toolText("", err)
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
		return toolText("", err)
	}
	a.post(func() {
		a.webAddr.Set(addr)
		a.webNote.Set("")
		a.panel.Set(true)
		a.panelTab.Set(tabWeb)
	})
	if err := waitDOMReady(ctx, ready, 30*time.Second); err != nil {
		return toolText("", fmt.Errorf("could not load %s: %w", addr, err))
	}
	if err := waitLoaded(ctx, page, 10*time.Second); err != nil {
		return toolText("", fmt.Errorf("could not load %s: %w", addr, err))
	}
	out := "Opened " + addr + a.pageSummary(ctx, page)
	return out + "\nUse browser_snapshot to read the page's text and elements.", nil
}

// browserSnapshot reads the right-panel browser page: its title and address,
// the numbered interactive elements that browser_click and browser_type take
// as ref, and the visible text.
func (a *app) browserSnapshot(ctx context.Context, in tools.BrowserSnapshotInput) (string, error) {
	page, err := a.browserPage()
	if err != nil {
		return toolText("", err)
	}
	if isBlankPage(page) {
		return "No page is open in the right-panel browser; call browser_open first.", nil
	}
	raw, err := evalPage(ctx, page, snapshotJS, 15*time.Second)
	if err != nil {
		return toolText("", err)
	}
	s, ok := raw.(string)
	if !ok {
		return toolText("", fmt.Errorf("unexpected snapshot from the page: %v", raw))
	}
	var data snapshotData
	if err := json.Unmarshal([]byte(s), &data); err != nil {
		return toolText("", fmt.Errorf("unexpected snapshot from the page: %w", err))
	}
	return formatSnapshot(data, in.MaxChars), nil
}

// browserClick clicks an element in the right-panel browser page, named by
// its snapshot ref or by a CSS selector, and reports the page it ends up on.
func (a *app) browserClick(ctx context.Context, in tools.BrowserClickInput) (string, error) {
	target, err := targetExpr(in.Ref, in.Selector)
	if err != nil {
		return toolText("", err)
	}
	page, err := a.browserPage()
	if err != nil {
		return toolText("", err)
	}
	before := page.URL()
	raw, err := evalPage(ctx, page, clickJS(target), 15*time.Second)
	if err != nil {
		if isNavigated(err) {
			if werr := waitLoaded(ctx, page, 20*time.Second); werr != nil {
				return toolText("", werr)
			}
			return "Clicked the element" + a.pageSummary(ctx, page), nil
		}
		return toolText("", err)
	}
	res, err := parseActionResult(raw)
	if err != nil {
		return toolText("", err)
	}
	a.waitSettle(ctx, page, before)
	return "Clicked " + describeTarget(res) + a.pageSummary(ctx, page), nil
}

// browserType types text into an input in the right-panel browser page,
// optionally pressing Enter (or submitting its form) afterwards.
func (a *app) browserType(ctx context.Context, in tools.BrowserTypeInput) (string, error) {
	if in.Text == "" {
		return toolText("", errors.New("browser_type needs text to type"))
	}
	target, err := targetExpr(in.Ref, in.Selector)
	if err != nil {
		return toolText("", err)
	}
	page, err := a.browserPage()
	if err != nil {
		return toolText("", err)
	}
	before := page.URL()
	raw, err := evalPage(ctx, page, typeJS(target, in.Text, in.Submit), 15*time.Second)
	if err != nil {
		if isNavigated(err) {
			if werr := waitLoaded(ctx, page, 20*time.Second); werr != nil {
				return toolText("", werr)
			}
			return "Typed into the field" + a.pageSummary(ctx, page), nil
		}
		return toolText("", err)
	}
	res, err := parseActionResult(raw)
	if err != nil {
		return toolText("", err)
	}
	if in.Submit {
		a.waitSettle(ctx, page, before)
	}
	verb := "Typed into "
	if in.Submit {
		verb = "Typed into and submitted "
	}
	return verb + describeTarget(res) + a.pageSummary(ctx, page), nil
}

// browserEval runs JavaScript in the right-panel browser page and returns its
// result as text or JSON.
func (a *app) browserEval(ctx context.Context, in tools.BrowserEvalInput) (string, error) {
	script := strings.TrimSpace(in.Script)
	if script == "" {
		return toolText("", errors.New("browser_eval needs a script"))
	}
	page, err := a.browserPage()
	if err != nil {
		return toolText("", err)
	}
	raw, err := evalPage(ctx, page, script, 30*time.Second)
	if err != nil {
		if isNavigated(err) {
			return "The page navigated before the script answered; call browser_snapshot to see the new page.", nil
		}
		return toolText("", err)
	}
	return formatEvalResult(raw), nil
}

// browserPage returns the right-panel browser's page, making the view when
// there is none and showing the panel on its Web page tab.
func (a *app) browserPage() (*mygo.Page, error) {
	v, err := a.newBrowserView()
	if err != nil {
		return nil, err
	}
	a.post(func() {
		a.panel.Set(true)
		a.panelTab.Set(tabWeb)
	})
	return v.Page(), nil
}

// isBlankPage reports whether the browser has no page yet: a fresh web view
// sits on about:blank.
func isBlankPage(page *mygo.Page) bool {
	u := strings.TrimSpace(page.URL())
	return u == "" || u == "about:blank"
}

// targetExpr is the JavaScript expression for the element a click or a type
// names: the snapshot ref when given, else the CSS selector. Both are encoded
// as data, never pasted into the script as code.
func targetExpr(ref int, selector string) (string, error) {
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
func evalPage(ctx context.Context, page *mygo.Page, code string, timeout time.Duration) (any, error) {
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
func waitLoaded(ctx context.Context, page *mygo.Page, timeout time.Duration) error {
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
func (a *app) waitSettle(ctx context.Context, page *mygo.Page, before string) {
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

type pageInfo struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

const pageInfoJS = `JSON.stringify({title: document.title, url: location.href})`

// pageSummary is the page's title and address, one per line, for the end of
// an action's result.
func (a *app) pageSummary(ctx context.Context, page *mygo.Page) string {
	raw, err := evalPage(ctx, page, pageInfoJS, 5*time.Second)
	if err == nil {
		if s, ok := raw.(string); ok {
			var info pageInfo
			if json.Unmarshal([]byte(s), &info) == nil {
				title := strings.TrimSpace(info.Title)
				if title == "" {
					title = "(no title)"
				}
				return "\nPage: " + title + "\nURL: " + info.URL
			}
		}
	}
	return "\nURL: " + page.URL()
}

// snapshotData is what snapshotJS returns.
type snapshotData struct {
	Title    string            `json:"title"`
	URL      string            `json:"url"`
	Text     string            `json:"text"`
	Elements []snapshotElement `json:"elements"`
}

// snapshotElement is one numbered interactive element.
type snapshotElement struct {
	Ref   int    `json:"ref"`
	Tag   string `json:"tag"`
	Type  string `json:"type"`
	Label string `json:"label"`
	Href  string `json:"href"`
}

// snapshotJS reads the page: it clears the previous data-yy-ref marks, marks
// up to 120 visible interactive elements with fresh numbers, and returns the
// title, address, visible text and elements as a JSON string.
const snapshotJS = `JSON.stringify((() => {
  const squash = (s, n) => String(s == null ? "" : s).replace(/\s+/g, " ").trim().slice(0, n);
  const visible = (el) => {
    if (!el || !el.getBoundingClientRect) return false;
    const r = el.getBoundingClientRect();
    if (r.width <= 0 && r.height <= 0) return false;
    const st = getComputedStyle(el);
    return !!st && st.visibility !== "hidden" && st.display !== "none";
  };
  document.querySelectorAll("[data-yy-ref]").forEach((el) => el.removeAttribute("data-yy-ref"));
  const sel = 'a[href], button, input:not([type="hidden"]), textarea, select, summary, [role="button"], [role="link"], [role="checkbox"], [role="radio"], [role="tab"], [role="menuitem"], [contenteditable="true"], [onclick]';
  const elements = [];
  let n = 0;
  for (const el of document.querySelectorAll(sel)) {
    if (elements.length >= 120) break;
    if (!visible(el)) continue;
    n += 1;
    el.setAttribute("data-yy-ref", String(n));
    const tag = el.tagName.toLowerCase();
    const type = (el.getAttribute("type") || "").toLowerCase();
    const label = squash(
      el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.getAttribute("title") ||
      el.getAttribute("alt") || el.innerText || el.value || el.getAttribute("name") || "", 100);
    elements.push({ref: n, tag: tag, type: type, label: label, href: squash(el.getAttribute("href") || "", 200)});
  }
  const body = document.body ? String(document.body.innerText || "") : "";
  const text = body.replace(/[ \t]+/g, " ").replace(/\n{2,}/g, "\n").trim().slice(0, 20000);
  return {title: document.title, url: location.href, text: text, elements: elements};
})())`

// clickJS clicks the element target names and returns a JSON string with what
// was clicked.
func clickJS(target string) string {
	return `JSON.stringify((() => {
  const el = ` + target + `;
  if (!el) return {ok: false, error: "no element matches"};
  try { el.scrollIntoView({block: "center", inline: "center"}); } catch (e) {}
  try { if (typeof el.focus === "function") el.focus(); } catch (e) {}
  const tag = el.tagName.toLowerCase();
  const label = String(el.innerText || el.value || el.getAttribute("aria-label") || el.getAttribute("title") || "").replace(/\s+/g, " ").trim().slice(0, 80);
  if (typeof el.click === "function") el.click();
  else el.dispatchEvent(new MouseEvent("click", {bubbles: true, cancelable: true, view: window}));
  return {ok: true, tag: tag, label: label};
})())`
}

// typeJS types text into the element target names, going through the value
// setter and firing input/change events so scripted inputs notice, and
// optionally presses Enter or submits the form.
func typeJS(target, text string, submit bool) string {
	quoted, _ := json.Marshal(text)
	submitJS := "false"
	if submit {
		submitJS = "true"
	}
	return `JSON.stringify((() => {
  const el = ` + target + `;
  if (!el) return {ok: false, error: "no element matches"};
  const text = ` + string(quoted) + `;
  try { el.scrollIntoView({block: "center", inline: "center"}); } catch (e) {}
  try { if (typeof el.focus === "function") el.focus(); } catch (e) {}
  const tag = el.tagName.toLowerCase();
  if (el.isContentEditable) {
    el.innerText = text;
  } else if ("value" in el) {
    const desc = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), "value") ||
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value");
    if (desc && desc.set) desc.set.call(el, text);
    else el.value = text;
  } else {
    el.textContent = text;
  }
  el.dispatchEvent(new Event("input", {bubbles: true}));
  el.dispatchEvent(new Event("change", {bubbles: true}));
  if (` + submitJS + `) {
    const ev = new KeyboardEvent("keydown", {key: "Enter", code: "Enter", keyCode: 13, which: 13, bubbles: true, cancelable: true});
    const notPrevented = el.dispatchEvent(ev);
    if (el.form && notPrevented) {
      if (typeof el.form.requestSubmit === "function") el.form.requestSubmit();
      else el.form.submit();
    }
  }
  const value = String(("value" in el ? el.value : el.innerText) || "").slice(0, 80);
  return {ok: true, tag: tag, label: el.getAttribute("placeholder") || el.getAttribute("aria-label") || "", value: value};
})())`
}

// actionResult is what clickJS and typeJS return.
type actionResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	Tag   string `json:"tag"`
	Label string `json:"label"`
	Value string `json:"value"`
}

func parseActionResult(raw any) (actionResult, error) {
	s, ok := raw.(string)
	if !ok {
		return actionResult{}, fmt.Errorf("unexpected result from the page: %v", raw)
	}
	var res actionResult
	if err := json.Unmarshal([]byte(s), &res); err != nil {
		return actionResult{}, fmt.Errorf("unexpected result from the page: %w", err)
	}
	if !res.OK {
		if res.Error == "" {
			res.Error = "the page refused the action"
		}
		return res, errors.New(res.Error)
	}
	return res, nil
}

// describeTarget names the element an action touched, such as `[button]
// "Sign in"`.
func describeTarget(res actionResult) string {
	desc := "[" + res.Tag + "]"
	if res.Label != "" {
		desc += " " + strconv.Quote(res.Label)
	}
	return desc
}

// formatSnapshot renders a snapshot for the model: the page, the numbered
// elements, then the visible text cut to maxChars.
func formatSnapshot(s snapshotData, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 4000
	}
	if maxChars > 20000 {
		maxChars = 20000
	}
	var b strings.Builder
	title := strings.TrimSpace(s.Title)
	if title == "" {
		title = "(no title)"
	}
	fmt.Fprintf(&b, "Page: %s\nURL: %s\n", title, s.URL)
	if len(s.Elements) == 0 {
		b.WriteString("Elements: none found\n")
	} else {
		fmt.Fprintf(&b, "Elements (%d):\n", len(s.Elements))
		for _, el := range s.Elements {
			name := el.Tag
			if el.Type != "" {
				name += "[" + el.Type + "]"
			}
			line := fmt.Sprintf("[%d] %s", el.Ref, name)
			if el.Label != "" {
				line += " " + strconv.Quote(el.Label)
			}
			if el.Href != "" {
				line += " -> " + el.Href
			}
			b.WriteString(line + "\n")
		}
	}
	if text := strings.TrimSpace(s.Text); text != "" {
		b.WriteString("Text:\n")
		b.WriteString(truncateChars(text, maxChars))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// formatEvalResult renders browser_eval's result: a string as itself, anything
// else as JSON, cut to 8000 characters.
func formatEvalResult(v any) string {
	if v == nil {
		return "(no result)"
	}
	text := ""
	if s, ok := v.(string); ok {
		text = s
	} else if raw, err := json.Marshal(v); err == nil {
		text = string(raw)
	} else {
		text = fmt.Sprint(v)
	}
	if text == "" {
		return "(empty string)"
	}
	return truncateChars(text, 8000)
}

// truncateChars cuts s to max runes and marks the cut.
func truncateChars(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "\n…[truncated]"
	}
	return s
}
