// The context usage popover above the meter: how full the window is, what
// fills it, and the auto-compact controls.
package app

import (
	"fmt"
	"math"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// contextPanel is the context usage popover above the meter: how full the
// window is, what fills it, and the auto-compact controls.
func (a *app) contextPanel(anchor ui.Element) {
	ui.Popover(anchor, a.ctxOpen, func(panel ui.Element) {
		panel.Style(s.Width(320), s.Padding(14, 16), s.Gap(10), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(tr("Context usage", "上下文用量")).Style(s.FontSize(12.5), s.TextColor(fgMuted))
			ui.Show(func() bool { return a.ctxUsage.Get().Estimated }, func() {
				ui.Text(tr("estimated", "估算")).Style(s.FontSize(10.5), s.TextColor(fgFaint), s.PaddingLeft(6))
			})
			ui.Spacer()
			a.messageButton(tr("Close context usage", "关闭上下文用量"), kit.CloseIcon, func() { a.ctxOpen.Set(false) })
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%.1f%%", a.ctxUsage.Get().Percent()) }).
				Style(s.FontSize(24), s.FontWeight(s.Semibold),
					s.TextColor(func() s.Color { return contextToneColor(a.ctxUsage.Get().Percent()) }))
			ui.Text(func() string {
				u := a.ctxUsage.Get()
				return tr("used ", "已用 ") + fmtTokens(u.Used) + " / " + fmtTokens(int64(u.Window))
			}).Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingBottom(4))
		})
		// The bar: one slice per part, as wide as its share of the window.
		ui.DynamicOn(func() string { return contextPartsKey(a.ctxUsage.Get()) }, func(string) {
			u := a.ctxUsage.Get()
			ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(fgLine), s.Overflow(s.Clip)).Children(func() {
				for _, p := range u.Parts {
					if p.Tokens <= 0 {
						continue
					}
					ui.Box().Style(s.Height(6), s.Background(p.Color), s.Width(s.Percent(float32(p.Share(u.Window)))))
				}
			})
		})
		ui.DynamicOn(func() string { return contextPartsKey(a.ctxUsage.Get()) }, func(string) {
			u := a.ctxUsage.Get()
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.PaddingTop(2)).Children(func() {
				for _, p := range u.Parts {
					part := p
					ui.ButtonBase().Label(part.Name).OnClick(func() { a.toggleContextDetail(part.Key) }).
						Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(3, 4), s.Radius(6),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(part.Color))
							ui.Text(part.Name).Style(s.FontSize(12.5), s.TextColor(fgText))
							ui.Spacer()
							ui.Text(fmtTokens(part.Tokens)).Style(s.FontSize(11.5), s.TextColor(fgFaint))
							ui.Text(fmtPercent(part.Share(u.Window))).
								Style(s.FontSize(12), s.TextColor(fgMuted), s.MinWidth(42), s.TextAlign(s.End))
							ui.Show(func() bool { return a.ctxDetail.Get() == part.Key }, func() {
								ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
							})
							ui.Show(func() bool { return a.ctxDetail.Get() != part.Key }, func() {
								ui.Icon(kit.ChevronRightIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
							})
						})
				}
			})
		})
		a.contextDetailView()
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(fgLine))
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Text(func() string { return a.contextFooter(a.ctxUsage.Get()) }).
				Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText))
			ui.Show(func() bool {
				u := a.ctxUsage.Get()
				return u.WindowDefault && !u.Custom
			}, func() {
				ui.Text(tr("No window for this model in models.json · using the default", "models.json 中没有该模型的上下文窗口 · 使用默认值")).
					Style(s.FontSize(10.5), s.TextColor(fgFaint), s.TextAlign(s.Center))
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(fgLine))
		// The model's context window and how hard it thinks: the size is what
		// the meter and automatic compaction measure against, the effort
		// rides on each request.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Context size", "上下文大小")).Style(s.FontSize(12.5), s.TextColor(fgText))
			ui.Spacer()
			ui.Text(func() string { return fmtWindow(a.ctxUsage.Get().Window) }).
				Style(s.FontSize(12), s.TextColor(fgText))
		})
		ui.StepSlider(a.fCtxStop, 0, float64(len(contextSizeStops)-1), 1).
			Label(tr("Context window size", "上下文窗口大小")).
			Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Padding(0, 6)).Children(func() {
			for i, size := range contextSizeStops {
				i, label := i, fmtWindow(size)
				ui.Text(label).Style(s.FontSize(10), s.TextColor(func() s.Color {
					if contextStop(a.fCtxStop.Get()) == i {
						return fgText
					}
					return fgFaint
				}))
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Reasoning effort", "思考强度")).Style(s.FontSize(12.5), s.TextColor(fgText))
			ui.Spacer()
			ui.SelectNamed(a.fEffort, effortChoices, effortName).
				Label(tr("Reasoning effort", "思考强度")).
				Style(s.Width(110), s.Height(28), s.Radius(8), s.Padding(4, 8), s.Background(bgCard),
					s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12), s.Justify(s.Center), s.Gap(6))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(fgLine))
		// Auto-compact: on or off, and the share of the window it runs at.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(tr("Auto-compact", "自动压缩")).Style(s.FontSize(12.5), s.TextColor(fgText))
			ui.Spacer()
			ui.Switch(a.fCompactOn, "").Label(tr("Auto-compact switch", "自动压缩开关"))
		})
		ui.Text(func() string {
			if a.fCompactOn.Get() {
				return fmt.Sprintf(tr("Summarize the chat at %d%% of the window, keeping the last turns", "上下文达到 %d%% 时总结对话，保留最近几轮"),
					int(math.Round(a.fCompactPct.Get())))
			}
			return tr("Off · the context grows until you run /compact", "已关闭 · 上下文会持续增长，直到你运行 /compact")
		}).Style(s.FontSize(10.5), s.TextColor(fgFaint))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.StepSlider(a.fCompactPct, 50, 95, 5).Label(tr("Auto-compact at", "自动压缩阈值")).Style(s.Width(s.Fill))
			ui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(a.fCompactPct.Get()))) }).
				Style(s.FontSize(12), s.TextColor(fgText), s.MinWidth(34), s.TextAlign(s.End))
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

// contextPartsKey tells one set of context parts from another, so the bar and
// the legend are laid out again when the usage or the window changes.
func contextPartsKey(u contextUsage) string {
	key := fmt.Sprintf("%d", u.Window)
	for _, p := range u.Parts {
		key += fmt.Sprintf("|%d", p.Tokens)
	}
	return key
}

// contextFooter names the window the meter measures against: the person's
// override, the model's own, or the default when it has none.
func (a *app) contextFooter(u contextUsage) string {
	if u.Custom {
		return fmtWindow(u.Window) + tr(" context · custom", " 上下文 · 自定义")
	}
	if u.WindowDefault || u.Model == "" {
		return fmtWindow(u.Window) + tr(" context · default", " 上下文 · 默认")
	}
	return fmtWindow(u.Window) + tr(" context · ", " 上下文 · ") + shortModel(u.Model)
}
