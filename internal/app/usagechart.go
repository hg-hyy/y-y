// The usage chart on the settings page: the chats that used the most tokens,
// drawn as stacked bars so the largest users and their input/output split
// stand out at a glance.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// usageChartBars is how many chats the chart draws: five bars leave each
// label room to breathe in the settings sheet.
const usageChartBars = 5

// usageChart draws the top chats' tokens as stacked bars: input below and
// output above, with a legend and the total cost, so the largest users and
// their split stand out at a glance.
func usageChart(rows []usageRow, totals usageTotals) {
	n := len(rows)
	if n > usageChartBars {
		n = usageChartBars
	}
	if n == 0 {
		return
	}
	labels := make([]string, n)
	in := make([]float64, n)
	out := make([]float64, n)
	var maxV float64
	for i := 0; i < n; i++ {
		labels[i] = shortUsageLabel(rows[i].Title)
		in[i] = float64(rows[i].InputTokens)
		out[i] = float64(rows[i].OutputTokens)
		if total := in[i] + out[i]; total > maxV {
			maxV = total
		}
	}
	if maxV <= 0 {
		return
	}
	x := chart.NewBand(labels...).Padding(0.3, 0.1)
	y := chart.NewLinear(0, maxV).Nice(4)
	chart.Plot(chart.Axes{Left: y.Ticks(4), Bottom: x.Ticks(), Gap: 4}, func(area ui.Element) {
		for i := 0; i < n; i++ {
			if in[i] > 0 {
				chart.Rect(x.Band(i), y.Span(0, in[i])).
					Style(s.Background(fgAccent))
			}
			if out[i] > 0 {
				chart.Rect(x.Band(i), y.Span(in[i], in[i]+out[i])).
					Style(s.Background(fgMuted), s.Radius(3))
			}
		}
	}).Style(s.Height(150), s.Width(s.Fill))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(2), s.Background(fgAccent))
		ui.Text(tr("Input", "输入")).Style(s.FontSize(11), s.TextColor(fgMuted))
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(2), s.Background(fgMuted))
		ui.Text(tr("Output", "输出")).Style(s.FontSize(11), s.TextColor(fgMuted))
		ui.Spacer()
		if !totals.UnknownCost {
			ui.Text(fmtUsageCost(totals.CostMicros)).Style(s.FontSize(11), s.TextColor(fgMuted))
		}
	})
}

// shortUsageLabel cuts a chat title for a chart axis label: five
// characters fit under a bar without running into the next label.
func shortUsageLabel(title string) string {
	title = convTitle(title)
	if strings.TrimSpace(title) == "" {
		title = tr("New chat", "新聊天")
	}
	if r := []rune(title); len(r) > 5 {
		return string(r[:5]) + "…"
	}
	return title
}
