// The browser tools' page scripts and result formatting: the JavaScript the
// tools run in the page, the data it returns, and how the model reads it.

package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// pageInfo is the title and address PageSummary reads.
type pageInfo struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

const pageInfoJS = `JSON.stringify({title: document.title, url: location.href})`

// PageSummary is the page's title and address, one per line, for the end of
// an action's result.
func PageSummary(ctx context.Context, page Page) string {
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

// SnapshotData is what snapshotJS returns.
type SnapshotData struct {
	Title    string            `json:"title"`
	URL      string            `json:"url"`
	Text     string            `json:"text"`
	Elements []SnapshotElement `json:"elements"`
}

// SnapshotElement is one numbered interactive element.
type SnapshotElement struct {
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
      el.getAttribute("alt") || el.innerText || (type === "password" ? "" : el.value) || el.getAttribute("name") || "", 100);
    elements.push({ref: n, tag: tag, type: type, label: label, href: squash(el.getAttribute("href") || "", 200)});
  }
  const body = document.body ? String(document.body.innerText || "") : "";
  const text = body.replace(/[ \t]+/g, " ").replace(/\n{2,}/g, "\n").trim().slice(0, 20000);
  return {title: document.title, url: location.href, text: text, elements: elements};
})())`

// ClickJS clicks the element target names and returns a JSON string with what
// was clicked.
func ClickJS(target string) string {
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

// TypeJS types text into the element target names, going through the value
// setter and firing input/change events so scripted inputs notice, and
// optionally presses Enter or submits the form.
func TypeJS(target, text string, submit bool) string {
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

// ActionResult is what ClickJS and TypeJS return.
type ActionResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	Tag   string `json:"tag"`
	Label string `json:"label"`
	Value string `json:"value"`
}

func parseActionResult(raw any) (ActionResult, error) {
	s, ok := raw.(string)
	if !ok {
		return ActionResult{}, fmt.Errorf("unexpected result from the page: %v", raw)
	}
	var res ActionResult
	if err := json.Unmarshal([]byte(s), &res); err != nil {
		return ActionResult{}, fmt.Errorf("unexpected result from the page: %w", err)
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
func describeTarget(res ActionResult) string {
	desc := "[" + res.Tag + "]"
	if res.Label != "" {
		desc += " " + strconv.Quote(res.Label)
	}
	return desc
}

// FormatSnapshot renders a snapshot for the model: the page, the numbered
// elements, then the visible text cut to maxChars.
func FormatSnapshot(s SnapshotData, maxChars int) string {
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
		b.WriteString(TruncateChars(text, maxChars))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// FormatEvalResult renders browser_eval's result: a string as itself,
// anything else as JSON, cut to 8000 characters.
func FormatEvalResult(v any) string {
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
	return TruncateChars(text, 8000)
}

// TruncateChars cuts s to max runes and marks the cut.
func TruncateChars(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "\n…[truncated]"
	}
	return s
}
