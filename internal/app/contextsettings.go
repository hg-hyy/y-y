// The model controls of the context panel: the context window the meter and
// compaction measure against, and how hard the model thinks before it
// answers.
package app

import (
	"fmt"
	"math"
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

// contextSizeStops are the sizes the context panel's slider offers, in
// tokens: 128K, 200K, 300K and 1M.
var contextSizeStops = []int{128_000, 200_000, 300_000, 1_000_000}

// contextStopIndex returns the stop nearest to n tokens.
func contextStopIndex(n int) int {
	best := 0
	for i, size := range contextSizeStops {
		if math.Abs(float64(size-n)) < math.Abs(float64(contextSizeStops[best]-n)) {
			best = i
		}
	}
	return best
}

// contextStop is the slider's value clamped to the stops it offers.
func contextStop(v float64) int {
	i := int(math.Round(v))
	if i < 0 {
		return 0
	}
	if i >= len(contextSizeStops) {
		return len(contextSizeStops) - 1
	}
	return i
}

// contextStopForConfig is the stop the slider shows for cfg: the override
// when set, else the model's own window (or the 128K fallback), rounded to
// the nearest stop.
func contextStopForConfig(cfg config) int {
	n := cfg.ContextWindow
	if n <= 0 {
		n = cfg.contextWindow()
	}
	if n <= 0 {
		n = compact.DefaultWindowTokens
	}
	return contextStopIndex(n)
}

// syncContextStop moves the context size slider to the stop of the window
// in force without applying it, as when the model changes under a window
// that is the model's own.
func (a *app) syncContextStop() {
	a.ctxStopIdx = contextStopForConfig(a.cfg)
	a.fCtxStop.Set(float64(a.ctxStopIdx))
}

// applyContextStop sets the context window to the stop at idx, as the
// context panel's slider does: a stop that is the model's own window goes
// back to the model's own (no override). The next run rebuilds the
// compactor at the new size, the chats keep their sessions, and the
// config is saved. It reports false when the config could not be saved.
func (a *app) applyContextStop(idx int) bool {
	idx = contextStop(float64(idx))
	n := contextSizeStops[idx]
	c := a.cur
	cur := a.chatConfig(c)
	target := n
	own := modelWindow(cur.Model)
	if own <= 0 {
		own = compact.DefaultWindowTokens
	}
	if n == own {
		target = 0
	}
	if target == cur.ContextWindow {
		return true
	}
	id := cur.ActiveModel
	prev := a.cfgCopy()
	a.cfgMu.Lock()
	next := a.cfg.cloneModels()
	if i := next.modelIndex(id); i >= 0 {
		next.Models[i].ContextWindow = target
		if next.ActiveModel == id || next.ActiveModel == "" {
			next.ContextWindow = target
		}
	} else {
		next.setActiveContextWindow(target)
	}
	a.cfg = next
	a.cfgMu.Unlock()
	md := a.chatModel(c)
	md.setContextWindow(target)
	if err := next.save(); err != nil {
		a.cfgMu.Lock()
		a.cfg = prev
		a.cfgMu.Unlock()
		md.setContextWindow(cur.ContextWindow)
		a.ctxWin.Set(md.getWindow())
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return false
	}
	a.ctxWin.Set(md.getWindow())
	window, _ := a.contextWindow()
	applog.Printf("context window set to %d", window)
	if a.c != nil {
		a.c.Toast(fmt.Sprintf(tr("Context window set to %s", "上下文大小已设为 %s"), fmtWindow(window)))
	}
	return true
}

// effortChoices are the efforts the context panel offers: the model's own
// default (""), off, low, high and max.
var effortChoices = []string{"", "none", "low", "high", "max"}

// effortName is how the panel names a reasoning effort.
func effortName(v string) string {
	switch v {
	case "none":
		return tr("Off", "关闭")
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
		return tr("Max", "极致")
	}
	return tr("Model default", "模型默认")
}

// applyEffort sets the reasoning effort sent with each request, as the
// context panel's drop-down does: "" sends no effort and leaves the choice
// to the model. The next run rebuilds the agent with it, the chats keep
// their sessions, and the config is saved.
func (a *app) applyEffort(effort string) {
	effort = normalizeEffort(effort)
	c := a.cur
	cur := a.chatConfig(c)
	if effort == cur.ReasoningEffort {
		return
	}
	id := cur.ActiveModel
	prev := a.cfgCopy()
	a.cfgMu.Lock()
	next := a.cfg.cloneModels()
	if i := next.modelIndex(id); i >= 0 {
		next.Models[i].ReasoningEffort = effort
		if next.ActiveModel == id || next.ActiveModel == "" {
			next.ReasoningEffort = effort
		}
	} else {
		next.setActiveEffort(effort)
	}
	a.cfg = next
	a.cfgMu.Unlock()
	md := a.chatModel(c)
	md.setEffort(effort)
	if err := next.save(); err != nil {
		a.cfgMu.Lock()
		a.cfg = prev
		a.cfgMu.Unlock()
		md.setEffort(cur.ReasoningEffort)
		a.fEffort.Set(cur.ReasoningEffort)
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
