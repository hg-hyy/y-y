// Sidebar search: the box above the chat lists filters titles as you type
// and, after a short pause, scans every chat's transcript on disk (archived
// turns too) for the words. Matches are listed under the box with the chat
// they belong to and the text around the words; picking one opens that chat
// and lands on the turn.
package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// sidebarSearchDelay is how long typing rests before the transcripts
	// are scanned; a new keystroke cancels the wait and the scan in flight.
	sidebarSearchDelay = 220 * time.Millisecond
	// sidebarSearchShow is how many content matches the sidebar lists; the
	// footer says when the scan found more.
	sidebarSearchShow = 30
)

// sidebarSearchState is the sidebar content search: the signals the view
// reads and the bookkeeping of the wait and the scan in flight. Everything
// on it is touched on the UI thread.
type sidebarSearchState struct {
	once     sync.Once
	hits     *ui.Signal[[]searchHit]
	total    *ui.Signal[int]
	skipped  *ui.Signal[int]
	scanning *ui.Signal[bool]
	errText  *ui.Signal[string]
	footer   *ui.Signal[string]
	// located is the chat the last opened result belongs to: the chat list
	// keeps showing that row even while the query filters titles.
	located *ui.Signal[int]

	gen         int
	query       string
	cancelTimer func()
	cancelScan  context.CancelFunc
}

// sideSearchUI returns the sidebar search's signals, making them on first
// use.
func (a *app) sideSearchUI() *sidebarSearchState {
	st := &a.sideSearch
	st.once.Do(func() {
		st.hits = ui.NewSignalFunc[[]searchHit](nil, nil)
		st.total = ui.NewSignal(0)
		st.skipped = ui.NewSignal(0)
		st.scanning = ui.NewSignal(false)
		st.errText = ui.NewSignal("")
		st.footer = ui.NewSignal("")
		st.located = ui.NewSignal(0)
	})
	return st
}

// sidebarSearchChanged runs when the search box's text changes: it drops
// the last results, cancels a pending wait or scan and starts a new scan of
// every chat's transcript after a short pause.
func (a *app) sidebarSearchChanged() {
	st := a.sideSearchUI()
	if st.cancelTimer != nil {
		st.cancelTimer()
		st.cancelTimer = nil
	}
	if st.cancelScan != nil {
		st.cancelScan()
		st.cancelScan = nil
	}
	st.gen++
	st.query = a.sidebarFilterQuery()
	st.located.Set(0)
	st.hits.Set(nil)
	st.total.Set(0)
	st.skipped.Set(0)
	st.errText.Set("")
	st.footer.Set("")
	if st.query == "" {
		st.scanning.Set(false)
		return
	}
	st.scanning.Set(true)
	gen := st.gen
	q := st.query
	if a.c == nil {
		a.startSidebarScan(gen, q)
		return
	}
	st.cancelTimer = a.c.After(sidebarSearchDelay, func() {
		st.cancelTimer = nil
		a.startSidebarScan(gen, q)
	})
}

// startSidebarScan starts the background scan for query q on snapshot of
// the chats and session folder. The result comes back through a.post.
func (a *app) startSidebarScan(gen int, q string) {
	st := a.sideSearchUI()
	if st.gen != gen {
		return
	}
	if a.sidebarFilterQuery() != q {
		// The box changed without a change event (set by the app): nothing
		// to scan, and the "Searching…" line must not stay up.
		st.scanning.Set(false)
		return
	}
	snap := a.searchSnapshot()
	ctx, cancel := context.WithCancel(context.Background())
	st.cancelScan = cancel
	go func() {
		res, err := a.runSearch(ctx, q, searchOptions{}, snap)
		a.post(func() {
			if st.gen != gen {
				return
			}
			if st.cancelScan != nil {
				st.cancelScan = nil
			}
			a.finishSidebarScan(gen, q, res, err)
		})
	}()
}

// finishSidebarScan puts a finished scan's matches into the sidebar. Title
// hits are left out: the chat list already shows those chats. The totals
// count only the content matches.
func (a *app) finishSidebarScan(gen int, q string, res searchResult, err error) {
	st := a.sideSearchUI()
	if st.gen != gen {
		return
	}
	if a.sidebarFilterQuery() != q {
		st.scanning.Set(false)
		return
	}
	st.scanning.Set(false)
	if errors.Is(err, context.Canceled) {
		return
	}
	if err != nil {
		st.errText.Set(tr("Could not search chat text: ", "无法搜索聊天内容：") + err.Error())
		return
	}
	titleHits := 0
	content := make([]searchHit, 0, len(res.hits))
	for _, h := range res.hits {
		if h.titleHit {
			titleHits++
			continue
		}
		content = append(content, h)
	}
	total := res.total - titleHits
	if total < 0 {
		total = 0
	}
	if len(content) > sidebarSearchShow {
		content = content[:sidebarSearchShow]
	}
	st.hits.Set(content)
	st.total.Set(total)
	st.skipped.Set(res.skipped)
	if total > 0 {
		st.footer.Set(sidebarSearchFooter(total, len(content), res.skipped))
	}
}

// sidebarSearchFooter says how many content matches the scan found and how
// many chats could not be read.
func sidebarSearchFooter(total, shown, skipped int) string {
	var parts []string
	if total > shown {
		parts = append(parts, fmt.Sprintf(tr("Showing first %d of %d chat matches.", "显示前 %d 条，共 %d 条聊天内容匹配。"), shown, total))
	} else {
		parts = append(parts, fmt.Sprintf(tr("%d chat matches.", "共 %d 条聊天内容匹配。"), total))
	}
	if skipped > 0 {
		parts = append(parts, fmt.Sprintf(tr("Skipped %d unreadable chat(s).", "跳过 %d 个无法读取的会话。"), skipped))
	}
	return strings.Join(parts, " ")
}

// cancelSidebarSearch stops the wait and the scan in flight, bumps the
// generation so a late result is dropped, and clears the matches. It is
// called when the box is emptied by the app (Escape, jumping back to the
// current chat) rather than by typing, where OnChange already does this.
func (a *app) cancelSidebarSearch() {
	st := a.sideSearchUI()
	if st.cancelTimer != nil {
		st.cancelTimer()
		st.cancelTimer = nil
	}
	if st.cancelScan != nil {
		st.cancelScan()
		st.cancelScan = nil
	}
	st.gen++
	st.query = ""
	st.located.Set(0)
	st.scanning.Set(false)
	st.hits.Set(nil)
	st.total.Set(0)
	st.skipped.Set(0)
	st.errText.Set("")
	st.footer.Set("")
}

// sidebarSearchVisible reports whether the results block shows: a query is
// typed and a scan is running, matches were found or reading the transcripts
// failed.
func (a *app) sidebarSearchVisible() bool {
	if a.sidebarFilterQuery() == "" {
		return false
	}
	st := a.sideSearchUI()
	return st.scanning.Get() || len(st.hits.Get()) > 0 || st.errText.Get() != ""
}

// sidebarSearchHasHits reports whether the scan has content matches, so the
// "No chats match" line is not shown over them.
func (a *app) sidebarSearchHasHits() bool {
	if a.sidebarFilterQuery() == "" {
		return false
	}
	return len(a.sideSearchUI().hits.Get()) > 0
}

// sidebarSearchResults is the block under the sidebar search box: a small
// heading, the scan state or error, the matching turns and a footer.
func (a *app) sidebarSearchResults() {
	st := a.sideSearchUI()
	ui.Show(a.sidebarSearchVisible, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr("IN CHATS", "聊天内容")).Style(s.FontSize(10), s.LetterSpacing(0.6), s.TextColor(fgFaint))
				ui.Show(func() bool { return st.scanning.Get() }, func() {
					ui.Text(tr("Searching…", "正在搜索…")).Style(s.FontSize(10), s.TextColor(fgFaint))
				}, nil)
			})
			ui.Show(func() bool { return st.errText.Get() != "" }, func() {
				ui.Text(func() string { return st.errText.Get() }).
					Style(s.FontSize(10.5), s.TextColor(fgDanger), s.MaxLines(3))
			}, nil)
			ui.Show(func() bool { return len(st.hits.Get()) > 0 }, func() {
				ui.ScrollView().Style(s.MaxHeight(220)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.PaddingRight(6)).Children(func() {
						ui.For(func() []searchHit { return st.hits.Get() },
							func(h searchHit) int { return h.key },
							func(h searchHit) { a.sidebarHitRow(h) })
					})
				})
			}, nil)
			ui.Show(func() bool { return len(st.hits.Get()) > 0 && st.footer.Get() != "" }, func() {
				ui.Text(func() string { return st.footer.Get() }).
					Style(s.FontSize(10), s.TextColor(fgFaint), s.MaxLines(2))
			}, nil)
		})
	}, nil)
}

// sidebarHitRow is one content match: the chat's title and turn on the top
// line, the text around the words below it with the terms highlighted.
func (a *app) sidebarHitRow(h searchHit) {
	ui.ButtonBase().Label(tr("Open search result", "打开搜索结果")).
		OnClick(func() { a.openSidebarHit(h) }).
		Style(s.Width(s.Fill), s.Padding(5, 8), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text(h.title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11),
						s.TextColor(fgMuted), s.MaxLines(1))
					if meta := sidebarHitMeta(h); meta != "" {
						ui.Text(meta).Style(s.FontSize(9.5), s.TextColor(fgFaint), s.MaxLines(1))
					}
				})
				ui.Spans(func() []ui.Span { return sidebarSnippetSpans(h) }).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
			})
		})
}

// sidebarHitMeta says where in the chat a match sits: the turn, whether it
// is an artifact name, and whether it comes from the compacted archive.
func sidebarHitMeta(h searchHit) string {
	switch {
	case h.artifact && h.archived:
		return fmt.Sprintf(tr("turn %d · artifact · archived", "第 %d 轮 · 产物 · 已压缩"), h.turn)
	case h.artifact && h.turn > 0:
		return fmt.Sprintf(tr("turn %d · artifact", "第 %d 轮 · 产物"), h.turn)
	case h.archived:
		return fmt.Sprintf(tr("turn %d · archived", "第 %d 轮 · 已压缩"), h.turn)
	case h.turn > 0:
		return fmt.Sprintf(tr("turn %d", "第 %d 轮"), h.turn)
	}
	return ""
}

// sidebarSnippetSpans is a match's snippet with its terms highlighted for
// the sidebar's narrower width.
func sidebarSnippetSpans(h searchHit) []ui.Span {
	normal := s.Of(s.FontSize(11.5), s.TextColor(fgMuted))
	marked := s.Of(s.FontSize(11.5), s.TextColor(fgText), s.Background(bgFieldHover))
	return snippetSpans(h.snippet, h.spans, normal, marked)
}

// openSidebarHit opens the chat of a sidebar match and lands on its turn,
// like picking a /search result does; its notices go to a toast so they do
// not become turns in the chat.
func (a *app) openSidebarHit(h searchHit) {
	a.openHit(h, false)
}

// locateSidebarChat makes chat c stand out in the chat list while a search
// is filtering it: its group and project are unfolded, the box's filter
// keeps its row visible, and the row is scrolled into view.
func (a *app) locateSidebarChat(c *conversation) {
	if c == nil || c.side {
		return
	}
	st := a.sideSearchUI()
	a.chatsOpen.Set(true)
	a.projectsOpen.Set(true)
	if c.proj != 0 {
		if p := a.projectByID(c.proj); p != nil {
			p.open.Set(true)
		}
	}
	st.located.Set(c.id)
}

// clearSidebarLocated drops the chat the last search result located.
func (a *app) clearSidebarLocated() {
	st := a.sideSearchUI()
	if st.located.Peek() != 0 {
		st.located.Set(0)
	}
}
