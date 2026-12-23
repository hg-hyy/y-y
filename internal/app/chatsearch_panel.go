// /search results panel: matches grouped by chat with a foldable header per
// chat, the matched words highlighted, and a footer with the totals.
package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// searchPanel lists the matches above the composer, grouped by chat in the
// order the scan found them: each chat has a header with its match count
// that folds its rows, and clicking a row jumps to its turn, as Enter does
// for the selected one. While a scan runs the panel shows "Searching…".
func (a *app) searchPanel() {
	st := a.searchUI()
	if !st.open.Peek() {
		return
	}
	hits := st.hits.Peek()
	scanning := st.scanning.Peek()
	if len(hits) == 0 && !scanning {
		return
	}
	col := st.collapsed.Peek()
	type group struct {
		sid, title string
		count      int
	}
	var groups []group
	at := map[string]int{}
	for _, h := range hits {
		if i, ok := at[h.sid]; ok {
			groups[i].count++
			continue
		}
		at[h.sid] = len(groups)
		groups = append(groups, group{sid: h.sid, title: h.title, count: 1})
	}
	refs := make([]ui.Element, len(hits))
	visible := make([]bool, len(hits))
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6)).Children(func() {
		ui.ScrollView().Style(s.MaxHeight(240)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				if len(hits) == 0 {
					ui.Text(tr("Searching…", "正在搜索…")).
						Style(s.FontSize(12), s.TextColor(fgMuted), s.Padding(6, 10))
					return
				}
				for _, g := range groups {
					g := g
					folded := searchCollapsed(col, g.sid)
					ui.ButtonBase().Label(tr("Toggle search group", "折叠搜索结果分组")).
						OnClick(func() { a.toggleSearchGroup(g.sid) }).
						Style(s.Width(s.Fill), s.Padding(3, 10), s.Radius(7), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(bgFieldHover))).Children(func() {
						arrow := "▾"
						if folded {
							arrow = "▸"
						}
						ui.Text(fmt.Sprintf("%s %s (%d)", arrow, g.title, g.count)).
							Style(s.FontSize(11), s.TextColor(fgMuted), s.NoWrap(true), s.MaxLines(1))
					})
					if folded {
						continue
					}
					for i, h := range hits {
						if h.sid != g.sid {
							continue
						}
						hit, idx := h, i
						visible[idx] = true
						ui.ButtonBase().Label(tr("Open search result", "打开搜索结果")).OnClick(func() {
							a.openSearchHit(idx)
						}).Ref(&refs[idx]).Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(9), s.Cursor(s.CursorPointer),
							s.Background(func() s.Color {
								if idx == st.sel.Get() {
									return bgFieldHover
								}
								return s.Transparent
							}),
							s.Hover(s.Background(bgFieldHover))).Children(func() {
							ui.Spans(func() []ui.Span { return searchHighlight(hit) }).
								Style(s.FontSize(12), s.TextColor(fgText), s.NoWrap(true), s.MaxLines(1))
						})
					}
				}
			})
		})
		ui.Show(func() bool { return st.footer.Get() != "" }, func() {
			ui.Text(func() string { return st.footer.Get() }).
				Style(s.FontSize(11), s.TextColor(fgMuted), s.Padding(4, 10, 2, 10))
		}, nil)
	})
	ui.Watch(func() int { return st.sel.Get() }, func(sel, _ int) {
		if sel >= 0 && sel < len(refs) && visible[sel] {
			refs[sel].ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}
