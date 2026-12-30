package main

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/remoteclient"
	"yy/internal/ui/kit"
)

// titlePart is a piece of a chat title: a hit of the search text, or the
// plain text around it.
type titlePart struct {
	Text string
	Hit  bool
}

// splitHighlight cuts title into plain pieces and the pieces that match
// query, ignoring case. The match works on runes so a Chinese title is
// highlighted correctly.
func splitHighlight(title, query string) []titlePart {
	q := []rune(strings.ToLower(strings.TrimSpace(query)))
	if len(q) == 0 {
		return []titlePart{{Text: title}}
	}
	rs := []rune(title)
	low := make([]rune, len(rs))
	for i, r := range rs {
		low[i] = unicode.ToLower(r)
	}
	var out []titlePart
	start := 0
	for i := 0; i+len(q) <= len(low); {
		if runesEqual(low[i:i+len(q)], q) {
			if i > start {
				out = append(out, titlePart{Text: string(rs[start:i])})
			}
			out = append(out, titlePart{Text: string(rs[i : i+len(q)]), Hit: true})
			i += len(q)
			start = i
			continue
		}
		i++
	}
	if start < len(rs) {
		out = append(out, titlePart{Text: string(rs[start:])})
	}
	if len(out) == 0 {
		out = append(out, titlePart{Text: title})
	}
	return out
}

func runesEqual(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// spanHighlight cuts snippet into plain pieces and the pieces the desktop's
// rune spans mark as search hits. Out-of-range or overlapping spans are
// clamped and merged, and adjacent pieces of the same kind join, so the
// highlight never splits a rune.
func spanHighlight(text string, spans []remoteclient.SearchSpan) []titlePart {
	rs := []rune(text)
	if len(rs) == 0 {
		return []titlePart{{Text: text}}
	}
	clean := make([]remoteclient.SearchSpan, 0, len(spans))
	for _, sp := range spans {
		a, b := sp.Start, sp.End
		if a < 0 {
			a = 0
		}
		if b > len(rs) {
			b = len(rs)
		}
		if a < b {
			clean = append(clean, remoteclient.SearchSpan{Start: a, End: b})
		}
	}
	sort.Slice(clean, func(i, j int) bool {
		if clean[i].Start != clean[j].Start {
			return clean[i].Start < clean[j].Start
		}
		return clean[i].End < clean[j].End
	})
	var parts []titlePart
	at := 0
	for _, sp := range clean {
		start := sp.Start
		if start < at {
			start = at
		}
		if sp.End <= start {
			continue
		}
		if start > at {
			parts = append(parts, titlePart{Text: string(rs[at:start])})
		}
		parts = append(parts, titlePart{Text: string(rs[start:sp.End]), Hit: true})
		at = sp.End
	}
	if at < len(rs) {
		parts = append(parts, titlePart{Text: string(rs[at:])})
	}
	var merged []titlePart
	for _, p := range parts {
		if p.Text == "" {
			continue
		}
		if n := len(merged); n > 0 && merged[n-1].Hit == p.Hit {
			merged[n-1].Text += p.Text
			continue
		}
		merged = append(merged, p)
	}
	if len(merged) == 0 {
		return []titlePart{{Text: text}}
	}
	return merged
}

// turnsLabel names a chat's turn count the way the phone reads it: the
// desktop's "3 turns" becomes "3 个回合".
func turnsLabel(turns string) string {
	turns = strings.TrimSpace(turns)
	if turns == "" {
		return ""
	}
	first := strings.Fields(turns)[0]
	if n, err := strconv.Atoi(first); err == nil {
		return strconv.Itoa(n) + " 个回合"
	}
	return remoteclient.FormatTurns(turns)
}

// sessionMeta is the small line under a chat's title: its updated time and
// turn count, joined by a dot.
func sessionMeta(item remoteclient.Session) string {
	meta := strings.TrimSpace(item.Updated)
	if t := turnsLabel(item.Turns); t != "" {
		if meta != "" {
			meta += " · "
		}
		meta += t
	}
	return meta
}

// sessionsView lists the chats of the remote workspace: the title bar with
// the settings entry, the search field with the ink new-chat button, the
// filter chips (all, running, waiting), the chats grouped by day or flat
// under a match heading while searching, the device card and the
// re-pair/remove actions.
func (a *app) sessionsView() {
	// Typing a search opens every day, so a match is never hidden inside a
	// folded group; the person can fold days again while searching.
	ui.Watch(func() string { return strings.TrimSpace(a.query.Get()) }, func(q, prev string) {
		if q == prev {
			return
		}
		if q != "" && prev == "" {
			a.foldedGroups.Set(nil)
		}
		a.scheduleSearch(q)
	})
	ui.Column().Style(fillStyle, s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(14, 14, 8, 14)).Children(func() {
			ui.Text("会话").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Spacer()
			ui.ButtonBase().Label("打开设置").OnClick(a.openSettings).
				Style(s.Width(38), s.Height(38), s.Radius(11), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Cursor(s.CursorPointer)).Children(func() {
				ui.Icon(kit.SettingsIcon).Style(s.FontSize(18), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Padding(0, 14, 0, 14), s.Gap(8)).Children(func() {
			a.sessionSearchRow()
			ui.Dynamic(func() {
				all, running, waiting := a.sessionCounts()
				ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					a.filterChip("全部", "all", all)
					a.filterChip("运行中", "running", running)
					a.filterChip("待处理", "waiting", waiting)
				})
			})
			ui.Dynamic(func() {
				if txt := a.status.Get(); txt != "" {
					ui.Text(txt).Style(mutedText)
				}
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).PullToRefresh(a.refreshing, a.refreshSessions).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Dynamic(func() {
						ss := a.visibleSessions()
						q := strings.TrimSpace(a.query.Get())
						if len(a.sessions.Get()) == 0 {
							ui.Text("还没有会话。在电脑上发一条消息后，这里会出现；也可以点「新对话」直接开始，或下拉刷新。").Style(mutedText)
							return
						}
						total, hits := a.contentHits(q)
						if len(ss) == 0 && len(hits) == 0 {
							if q != "" {
								ui.Text("没有匹配的会话").Style(mutedText)
							} else {
								ui.Text("没有符合条件的会话。").Style(mutedText)
							}
							return
						}
						cur := a.sessionID.Get()
						if q != "" {
							if len(ss) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Padding(4, 4, 0, 4)).Children(func() {
									ui.Text("匹配 "+itoa(len(ss))+" 个会话").Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
									ui.Text("标题").Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
								})
								for _, item := range ss {
									item := item
									a.sessionCard(item, cur)
								}
							}
							if len(hits) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Padding(4, 4, 0, 4)).Children(func() {
									ui.Text("消息内容命中 "+itoa(total)+" 处").Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
									ui.Text("全文检索").Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
								})
								for _, h := range hits {
									h := h
									a.contentHitCard(h, cur)
								}
							}
							return
						}
						folded := a.foldedGroups.Get()
						for _, g := range groupSessions(ss, time.Now()) {
							g := g
							closed := folded[g.Key]
							ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								a.dateHeader(g, closed)
								if closed {
									return
								}
								for _, item := range g.Items {
									item := item
									a.sessionCard(item, cur)
								}
							})
						}
					})
				})
			})
			a.deviceCard()
			a.sessionActions()
		})
	})
}

// sessionSearchRow is the search field and the ink new-chat button beside
// it, with a clear button while a search is typed.
func (a *app) sessionSearchRow() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		in := ui.TextInput(a.query)
		in.Placeholder("搜索会话标题…")
		in.Label("搜索会话")
		in.Style(s.Grow(1), s.MinWidth(0), s.Height(40), s.Padding(6, 12), s.Radius(12),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.FontSize(13.5), s.TextColor(s.Palette.Text))
		ui.Show(func() bool { return a.query.Get() != "" }, func() {
			ui.ButtonBase().Label("清除搜索").OnClick(func() { a.query.Set("") }).
				Style(s.Width(32), s.Height(32), s.Radius(16), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Cursor(s.CursorPointer)).Children(func() {
				ui.Icon(kit.CloseIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})
		}, nil)
		ui.ButtonBase().Label("新对话").OnClick(a.startNewChat).
			Style(s.Width(40), s.Height(40), s.Shrink(0), s.Radius(12), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Text), s.BorderWidth(0), s.Cursor(s.CursorPointer)).Children(func() {
			ui.Icon(kit.AddIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Background))
		})
	})
}

// filterChip is one filter of the chat list: its label and how many chats
// it holds; the chosen one is filled with the ink colour.
func (a *app) filterChip(label, key string, n int) {
	on := a.filter.Get() == key
	ui.ButtonBase().Label("筛选"+label).OnClick(func() { a.filter.Set(key) }).
		Style(s.Height(28), s.Padding(0, 11), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.Background(func() s.Color {
				if on {
					return s.Palette.Text
				}
				return s.Palette.Surface
			}),
			s.BorderWidth(1), s.BorderColor(func() s.Color {
				if on {
					return s.Palette.Text
				}
				return s.Palette.Border
			}), s.Cursor(s.CursorPointer)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(func() s.Color {
			if on {
				return s.Palette.Background
			}
			return s.Palette.TextMuted
		}))
		ui.Text(itoa(n)).Style(s.FontSize(10.5), s.TextColor(func() s.Color {
			if on {
				return s.Palette.Background
			}
			return s.Palette.TextMuted
		}))
	})
}

// dateHeader is the tappable date heading of the chat list: tapping it
// folds or unfolds that day's chats, the chevron says which way the next
// tap goes, and the count stays visible while the day is folded.
func (a *app) dateHeader(g sessionGroup, closed bool) {
	ui.ButtonBase().Label("切换 "+g.Label).OnClick(func() { a.toggleSessionGroup(g.Key) }).
		Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 6), s.Radius(8), s.Align(s.Center), s.Justify(s.Start), s.Gap(5),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer)).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if closed {
					return kit.ChevronRightIcon
				}
				return kit.ChevronDownIcon
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text(g.Label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
			ui.Text(itoa(len(g.Items))).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
}

// sessionCard is one chat row of the list: its title with the search hits
// highlighted, the live badge when the chat is the one on screen and
// working or waiting (else the danger failed badge when turns failed), the
// newest visible text as a one-line preview, and its updated time and turn
// count. The chat on screen gets the accent outline.
func (a *app) sessionCard(item remoteclient.Session, cur string) {
	active := item.ID != "" && item.ID == cur
	st := a.sessionStatus(item)
	ui.Column().Style(cardStyle, s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.BorderColor(func() s.Color {
			if active {
				return s.Palette.Accent
			}
			return s.Palette.Border
		})).OnClick(func() { a.openSession(item) }).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
			if st == "run" {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Shrink(0), s.Background(s.Palette.Accent))
			}
			a.titleRow(item.Title)
			switch st {
			case "run":
				a.statusBadge("运行中", s.Palette.Accent)
			case "wait":
				a.statusBadge("待批准", s.Palette.Warning)
			default:
				if item.Failed > 0 {
					a.statusBadge(itoa(item.Failed)+" 失败", s.Palette.Danger)
				}
			}
		})
		if p := strings.TrimSpace(item.Preview); p != "" {
			ui.Text(p).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		}
		if meta := sessionMeta(item); meta != "" {
			ui.Text(meta).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// contentHitCard is one message-content match of the search: the snippet
// with the hits highlighted on the accent fill and the chat it belongs to
// (its title and updated time). Tapping it opens that chat.
func (a *app) contentHitCard(h contentHit, cur string) {
	active := h.Session.ID != "" && h.Session.ID == cur
	ui.Column().Style(cardStyle, s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.BorderColor(func() s.Color {
			if active {
				return s.Palette.Accent
			}
			return s.Palette.Border
		})).OnClick(func() { a.openSession(h.Session) }).Children(func() {
		ui.RichText(func() {
			for _, p := range spanHighlight(h.Snippet, h.Spans) {
				p := p
				if p.Hit {
					ui.Text(p.Text).Style(s.TextColor(s.Palette.AccentText), s.Background(s.Palette.Accent), s.Radius(4), s.Padding(0, 2))
					continue
				}
				ui.Text(p.Text).Style(s.TextColor(s.Palette.TextMuted))
			}
		}).Style(s.Width(s.Fill), s.FontSize(12.5), s.MaxLines(2))
		meta := strings.TrimSpace(h.Session.Title)
		if t := strings.TrimSpace(h.Session.Updated); t != "" {
			if meta != "" {
				meta += " · "
			}
			meta += t
		}
		if meta != "" {
			ui.Text(meta).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		}
	})
}

// titleRow draws a chat title with the search hits highlighted on the
// accent fill.
func (a *app) titleRow(title string) {
	q := strings.TrimSpace(a.query.Get())
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(0)).Children(func() {
		for _, p := range splitHighlight(title, q) {
			p := p
			if p.Hit {
				ui.Text(p.Text).Style(s.FontSize(14), s.FontWeight(s.Medium), s.MaxLines(1),
					s.TextColor(s.Palette.AccentText), s.Background(s.Palette.Accent), s.Radius(4), s.Padding(0, 2))
				continue
			}
			ui.Text(p.Text).Style(s.FontSize(14), s.FontWeight(s.Medium), s.MaxLines(1), s.TextColor(s.Palette.Text))
		}
	})
}

// statusBadge is the small pill beside a chat title: running or waiting for
// the person.
func (a *app) statusBadge(label string, c s.Color) {
	ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.Shrink(0),
		s.TextColor(c), s.Padding(2, 7), s.Radius(999), s.BorderWidth(1), s.BorderColor(c))
}

// deviceCard is the bottom card of the chat list: the paired computer's
// name, that the phone is connected to the remote workspace, and the
// settings entry.
func (a *app) deviceCard() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9), s.Padding(9, 11), s.Radius(14),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Width(30), s.Height(30), s.Shrink(0), s.Radius(9), s.Background(s.Palette.Background),
			s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(kit.FolderIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(func() string {
				if d := strings.TrimSpace(a.deviceLine.Get()); d != "" {
					if i := strings.Index(d, " · "); i > 0 {
						return d[:i]
					}
					return d
				}
				if strings.TrimSpace(a.save.Name) != "" {
					return a.save.Name
				}
				return "我的手机"
			}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.MaxLines(1))
			ui.Text("已连接 · 远程工作区").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		})
		ui.ButtonBase().Label("设备设置").OnClick(a.openSettings).
			Style(s.Width(36), s.Height(36), s.Shrink(0), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Cursor(s.CursorPointer)).Children(func() {
			ui.Icon(kit.SettingsIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// sessionActions is the row of secondary actions under the device card:
// refresh, re-pair at another address, and remove this device.
func (a *app) sessionActions() {
	btn := s.Of(s.Height(36), s.Padding(0, 12), s.Radius(10), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text), s.FontSize(12.5))
	danger := s.Of(s.Height(36), s.Padding(0, 12), s.Radius(10), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Danger), s.FontSize(12.5))
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
		ui.Button("刷新").OnClick(a.refreshSessions).Style(btn)
		ui.Button("修改地址/重新配对").OnClick(a.reconnectForm).Style(btn)
		ui.Button("移除本设备").OnClick(a.requestRemove).Style(danger)
	})
}
