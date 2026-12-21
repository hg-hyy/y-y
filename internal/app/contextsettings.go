// The model controls of the context panel: the context window the meter and
// compaction measure against, and how hard the model thinks before it
// answers.
package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"yy/internal/applog"
	"yy/internal/compact"
)

// cfgCopy returns a snapshot of the config a run's goroutine can read
// without racing the window's writes.
func (a *app) cfgCopy() config {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return a.cfg
}

// contextWindow is the window the meter and compaction measure against: the
// configured override when set, else the model table's window (0 when the
// model is not listed).
func (c config) contextWindow() int {
	if c.ContextWindow > 0 {
		return c.ContextWindow
	}
	return modelWindow(c.Model)
}

// The bounds of a configured context window override, in tokens.
const (
	minContextWindow = 4000
	maxContextWindow = 10_000_000
)

// normalizeContextWindow keeps a window override in the accepted range, else
// 0, which uses the model's own window.
func normalizeContextWindow(n int) int {
	if n < minContextWindow || n > maxContextWindow {
		return 0
	}
	return n
}

// effortValues are the reasoning efforts a request may ask for, in the order
// the panel offers them.
var effortValues = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}

// normalizeEffort keeps a reasoning effort in the accepted set, else ""
// (send none and leave the choice to the model).
func normalizeEffort(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	for _, e := range effortValues {
		if v == e {
			return v
		}
	}
	return ""
}

// modelContextWindow is the window the model itself has: the price table's,
// or the 128K fallback when the model is not listed, ignoring any override.
func (a *app) modelContextWindow() int {
	if w := modelWindow(a.cfg.Model); w > 0 {
		return w
	}
	return compact.DefaultWindowTokens
}

// windowSizeText is the text the context size field shows for an override:
// "" when the model's own window is used, else 128K, 1M and the like.
func windowSizeText(override int) string {
	if override <= 0 {
		return ""
	}
	return fmtWindow(override)
}

// parseWindowSize reads a context window size: empty for the model's own
// window, or a token count with an optional K or M suffix (128K, 1.5M,
// 128000). ok is false for text that is not a size in the accepted range.
func parseWindowSize(text string) (n int, ok bool) {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, cut := range []string{",", "_", " ", "\u00a0"} {
		t = strings.ReplaceAll(t, cut, "")
	}
	if t == "" || t == "auto" || t == "default" {
		return 0, true
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(t, "k"):
		mult, t = 1e3, t[:len(t)-1]
	case strings.HasSuffix(t, "m"):
		mult, t = 1e6, t[:len(t)-1]
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, false
	}
	n = int(math.Round(v * mult))
	if n < minContextWindow || n > maxContextWindow {
		return 0, false
	}
	return n, true
}

// applyContextWindow sets the context window the meter and automatic
// compaction measure against, as the context panel's size field does: 0
// (empty) goes back to the model's own window. The next run rebuilds the
// compactor at the new size, the chats keep their sessions, and the config
// is saved.
func (a *app) applyContextWindow(text string) {
	n, ok := parseWindowSize(text)
	if !ok {
		a.fCtxSize.Set(windowSizeText(a.cfg.ContextWindow))
		if a.c != nil {
			a.c.Toast(fmt.Sprintf(tr("Context size must be between %s and %s tokens, like 128K or 1M",
				"上下文大小需在 %s 到 %s 之间，例如 128K 或 1M"),
				fmtWindow(minContextWindow), fmtWindow(maxContextWindow)))
		}
		return
	}
	if n == a.cfg.ContextWindow {
		a.fCtxSize.Set(windowSizeText(n))
		return
	}
	prev := a.cfg.ContextWindow
	a.cfgMu.Lock()
	a.cfg.ContextWindow = n
	a.cfgMu.Unlock()
	a.model.setContextWindow(n)
	if err := a.cfg.save(); err != nil {
		a.cfgMu.Lock()
		a.cfg.ContextWindow = prev
		a.cfgMu.Unlock()
		a.model.setContextWindow(prev)
		a.ctxWin.Set(a.model.getWindow())
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return
	}
	a.fCtxSize.Set(windowSizeText(n))
	a.ctxWin.Set(a.model.getWindow())
	window, _ := a.contextWindow()
	applog.Printf("context window set to %d", window)
	if a.c == nil {
		return
	}
	if n > 0 {
		a.c.Toast(fmt.Sprintf(tr("Context window set to %s", "上下文大小已设为 %s"), fmtWindow(window)))
	} else {
		a.c.Toast(fmt.Sprintf(tr("Context window back to the model's own (%s)", "上下文大小恢复为模型自带（%s）"), fmtWindow(window)))
	}
}

// effortOptions are the reasoning efforts the context panel offers, the
// model's own default ("") first.
var effortOptions = append([]string{""}, effortValues...)

// effortName is how the panel names a reasoning effort.
func effortName(v string) string {
	switch v {
	case "none":
		return tr("None", "不思考")
	case "minimal":
		return tr("Minimal", "极低")
	case "low":
		return tr("Low", "低")
	case "medium":
		return tr("Medium", "中")
	case "high":
		return tr("High", "高")
	case "xhigh":
		return tr("Extra high", "极高")
	case "max":
		return tr("Max", "最高")
	}
	return tr("Model default", "模型默认")
}

// applyEffort sets the reasoning effort sent with each request, as the
// context panel's drop-down does: "" sends no effort and leaves the choice
// to the model. The next run rebuilds the agent with it, the chats keep
// their sessions, and the config is saved.
func (a *app) applyEffort(effort string) {
	effort = normalizeEffort(effort)
	if effort == a.cfg.ReasoningEffort {
		return
	}
	prev := a.cfg.ReasoningEffort
	a.cfgMu.Lock()
	a.cfg.ReasoningEffort = effort
	a.cfgMu.Unlock()
	a.model.setEffort(effort)
	if err := a.cfg.save(); err != nil {
		a.cfgMu.Lock()
		a.cfg.ReasoningEffort = prev
		a.cfgMu.Unlock()
		a.model.setEffort(prev)
		a.fEffort.Set(prev)
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return
	}
	applog.Printf("reasoning effort set to %q", effort)
	if a.c == nil {
		return
	}
	if effort == "" {
		a.c.Toast(tr("Reasoning effort follows the model", "思考强度已设为跟随模型默认"))
	} else {
		a.c.Toast(tr("Reasoning effort: ", "思考强度：") + effortName(effort))
	}
}
