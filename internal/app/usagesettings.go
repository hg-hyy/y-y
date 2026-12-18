// The usage page of the settings: the totals of every chat, the chart of
// the largest users and the list of chats, the largest use first.
package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/session"
)

// usageDetailFold is how many chats the usage list shows in full before
// its card folds; usageDetailPreview is how many it shows while folded.
const (
	usageDetailFold    = 5
	usageDetailPreview = 10
)

// usageRow is one chat's token use, as the usage page lists it.
type usageRow struct {
	Title           string
	Model           string
	InputTokens     int64
	OutputTokens    int64
	CachedTokens    int64
	ReasoningTokens int64
	CostMicros      int64
	CostKnown       bool
	Turns           int
	UpdatedAt       time.Time
}

// tokens is what the chat used: the tokens sent plus the tokens generated.
func (r usageRow) tokens() int64 { return r.InputTokens + r.OutputTokens }

// usageTotals adds up the rows the usage page shows.
type usageTotals struct {
	Chats           int
	InputTokens     int64
	OutputTokens    int64
	CachedTokens    int64
	ReasoningTokens int64
	CostMicros      int64
	UnknownCost     bool
}

// collectUsage reads every chat's meta.json and returns one row per chat
// that has used tokens, the chats that used the most first.
func collectUsage(root string) []usageRow {
	infos, err := session.List(root)
	if err != nil {
		applog.Printf("usage: sessions unreadable: %v", err)
		return nil
	}
	rows := make([]usageRow, 0, len(infos))
	for _, info := range infos {
		m := info.Meta
		if m.InputTokens == 0 && m.OutputTokens == 0 && m.CachedTokens == 0 && m.ReasoningTokens == 0 {
			continue
		}
		title := m.Title
		if title == "" {
			title = "New chat"
		}
		updated := m.UpdatedAt
		if updated.IsZero() {
			updated = m.CreatedAt
		}
		cost := m.CostMicros
		if cost == 0 && m.CostKnown && m.CostUSD > 0 {
			cost = int64(math.Round(m.CostUSD * 1e6))
		}
		rows = append(rows, usageRow{
			Title:           title,
			Model:           m.Model,
			InputTokens:     m.InputTokens,
			OutputTokens:    m.OutputTokens,
			CachedTokens:    m.CachedTokens,
			ReasoningTokens: m.ReasoningTokens,
			CostMicros:      cost,
			CostKnown:       m.CostKnown,
			Turns:           m.Turn,
			UpdatedAt:       updated,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].tokens() != rows[j].tokens() {
			return rows[i].tokens() > rows[j].tokens()
		}
		return rows[i].UpdatedAt.After(rows[j].UpdatedAt)
	})
	return rows
}

// totalUsage adds up the rows.
func totalUsage(rows []usageRow) usageTotals {
	var t usageTotals
	t.Chats = len(rows)
	for _, r := range rows {
		t.InputTokens += r.InputTokens
		t.OutputTokens += r.OutputTokens
		t.CachedTokens += r.CachedTokens
		t.ReasoningTokens += r.ReasoningTokens
		if r.CostKnown {
			t.CostMicros += r.CostMicros
		} else {
			t.UnknownCost = true
		}
	}
	return t
}

// refreshUsage loads the chats' token use for the usage page.
func (a *app) refreshUsage() {
	if a.usageRows == nil {
		return
	}
	a.usageRows.Set(collectUsage(a.sessionRoot()))
	if a.usageMetrics != nil {
		a.usageMetrics.Set(collectMetrics(a.sessionRoot(), countViolations()))
	}
}

// settingsUsage is the page of token consumption: the totals of every chat,
// the chart of the largest users, and the list of chats.
func (a *app) settingsUsage() {
	open := ui.NewSignal(false)
	showAll := ui.NewSignal(false)
	settingsPage(func() {
		ui.Dynamic(func() {
			rows := a.usageRows.Get()
			if len(rows) == 0 {
				settingsCard(tr("Token usage", "Token 消耗"), func() {
					ui.Text(tr("No token usage recorded yet.", "暂无 Token 消耗记录。")).
						Style(s.FontSize(11.5), s.TextColor(fgFaint))
				})
				return
			}
			totals := totalUsage(rows)
			settingsCard(tr("Overview", "总览"), func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Total tokens", "总 Token")).Style(s.FontSize(12), s.TextColor(fgMuted))
					ui.Spacer()
					ui.Text(fmtTokens(totals.InputTokens+totals.OutputTokens)+tr(" tokens", " Token")).
						Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText))
				})
				ui.Text(usageTotalsLine(totals)).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
			})
			settingsCard(tr("Discipline metrics", "纪律度量"), func() {
				usageMetricsCard(a.usageMetrics.Get())
			})
			settingsCard(tr("Top chats", "用量排行"), func() {
				usageChart(rows, totals)
			})
			detail := func() {
				ui.Dynamic(func() {
					rows := a.usageRows.Get()
					shown := rows
					if !showAll.Get() && len(shown) > usageDetailPreview {
						shown = shown[:usageDetailPreview]
					}
					for _, row := range shown {
						usageRowView(row)
					}
					if len(rows) > usageDetailPreview {
						label := tr("Show all ", "显示全部 ") + itoa(len(rows)) + tr(" chats", " 个聊天")
						if showAll.Get() {
							label = tr("Show less", "收起")
						}
						ui.Button(label).OnClick(func() { showAll.Set(!showAll.Peek()) })
					}
				})
			}
			if len(rows) > usageDetailFold {
				settingsCardOpen(tr("Chats", "聊天明细"), recordCountText(len(rows)), nil, open, detail)
			} else {
				settingsCard(tr("Chats", "聊天明细"), detail)
			}
		})
	})
}

// usageRowView is one chat's line in the usage list.
func usageRowView(row usageRow) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(8, 10), s.Radius(10),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(convTitle(row.Title)).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
			ui.Spacer()
			ui.Text(fmtTokens(row.tokens())+tr(" tok", " Token")).Style(s.FontSize(11.5), s.TextColor(fgText))
		})
		ui.Text(usageRowTokens(row)).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
		ui.Text(usageRowMeta(row)).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
	})
}

// usageRowTokens is the in/out/cached line of a usage row.
func usageRowTokens(row usageRow) string {
	parts := []string{
		tr("in ", "输入 ") + fmtTokens(row.InputTokens),
		tr("out ", "输出 ") + fmtTokens(row.OutputTokens),
		tr("cached ", "缓存 ") + fmtTokens(row.CachedTokens),
	}
	if row.ReasoningTokens > 0 {
		parts = append(parts, tr("reasoning ", "推理 ")+fmtTokens(row.ReasoningTokens))
	}
	return strings.Join(parts, " · ")
}

// usageRowMeta is the cost, model, turns and time line of a usage row.
func usageRowMeta(row usageRow) string {
	parts := []string{tr("cost unknown", "费用未知")}
	if row.CostKnown {
		parts[0] = fmtUsageCost(row.CostMicros)
	}
	if row.Model != "" {
		parts = append(parts, row.Model)
	}
	if row.Turns > 0 {
		parts = append(parts, turnsText(row.Turns))
	}
	if !row.UpdatedAt.IsZero() {
		parts = append(parts, row.UpdatedAt.Local().Format("2006-01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}

// usageTotalsLine is the breakdown under the total.
func usageTotalsLine(t usageTotals) string {
	parts := []string{
		tr("in ", "输入 ") + fmtTokens(t.InputTokens),
		tr("out ", "输出 ") + fmtTokens(t.OutputTokens),
		tr("cached ", "缓存 ") + fmtTokens(t.CachedTokens),
	}
	if t.ReasoningTokens > 0 {
		parts = append(parts, tr("reasoning ", "推理 ")+fmtTokens(t.ReasoningTokens))
	}
	switch {
	case t.UnknownCost && t.CostMicros > 0:
		parts = append(parts, fmtUsageCost(t.CostMicros)+tr(" + unknown", " + 未知"))
	case t.UnknownCost:
		parts = append(parts, tr("cost unknown", "费用未知"))
	default:
		parts = append(parts, fmtUsageCost(t.CostMicros))
	}
	parts = append(parts, chatsText(t.Chats))
	return strings.Join(parts, " · ")
}

// fmtUsageCost formats a cost in micro-dollars as the meter shows it.
func fmtUsageCost(micros int64) string {
	usd := float64(micros) / 1e6
	if usd > 0 && usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}

// turnsText names a turn count.
func turnsText(n int) string {
	if n == 1 {
		return tr("1 turn", "1 轮")
	}
	return itoa(n) + tr(" turns", " 轮")
}

// chatsText names a chat count.
func chatsText(n int) string {
	if n == 1 {
		return tr("1 chat", "1 个聊天")
	}
	return itoa(n) + tr(" chats", " 个聊天")
}
