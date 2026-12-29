// Chat search: /search <words> scans the transcripts under the sessions
// folder (read-only, no index) and lists the matches in a panel above the
// composer; Enter jumps to the chosen turn. The scan runs off the UI
// thread, can be cancelled, and covers only what the person saw: chat
// titles, user messages, replies, artifact names and archived turns.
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

// searchHit is one match: the chat it is in, the turn it belongs to, the
// snippet around the words and the rune spans of the snippet to highlight.
type searchHit struct {
	key    int
	convID int
	sid    string
	title  string
	turn   int
	// reply is whether the matched text is in the reply of the turn rather
	// than the reader's prompt; opening the hit scrolls to that message.
	reply bool
	// terms are the query's lowercased terms, which the opened turn
	// highlights in the thread.
	terms    []string
	snippet  string
	spans    []textSpan
	titleHit bool
	archived bool
	// artifact is whether the matched text is the name of a file the reply
	// wrote or edited, rather than prose.
	artifact bool
}

// searchOptions are the flags of /search.
type searchOptions struct {
	all bool
}

// searchResult is what one scan produced: the hits kept (at most
// searchMaxHits), the total number of matches found and how many chats
// could not be read.
type searchResult struct {
	hits    []searchHit
	total   int
	skipped int
}

// chatSearchState is the /search panel's state. Its zero value works; the
// signals are made on first use.
type chatSearchState struct {
	once      sync.Once
	open      *ui.Signal[bool]
	sel       *ui.Signal[int]
	hits      *ui.Signal[[]searchHit]
	rev       *ui.Signal[int]
	footer    *ui.Signal[string]
	scanning  *ui.Signal[bool]
	collapsed *ui.Signal[string]
	mu        sync.Mutex
	gen       int
	cancel    context.CancelFunc
}

// searchUI returns the panel's signals, making them on first use.
func (a *app) searchUI() *chatSearchState {
	a.chatSearch.once.Do(func() {
		a.chatSearch.open = ui.NewSignal(false)
		a.chatSearch.sel = ui.NewSignal(0)
		a.chatSearch.hits = ui.NewSignalFunc[[]searchHit](nil, nil)
		a.chatSearch.rev = ui.NewSignal(0)
		a.chatSearch.footer = ui.NewSignal("")
		a.chatSearch.scanning = ui.NewSignal(false)
		a.chatSearch.collapsed = ui.NewSignal("")
	})
	return &a.chatSearch
}

// parseSearchArgs splits /search's argument into the words to find and its
// flags. Quoted phrases stay one term.
func parseSearchArgs(arg string) (string, searchOptions) {
	var opt searchOptions
	var words []string
	inQuote := false
	for _, f := range strings.Fields(arg) {
		if !inQuote {
			switch strings.ToLower(f) {
			case "--all":
				opt.all = true
				continue
			}
		}
		words = append(words, f)
		if strings.Count(f, `"`)%2 == 1 {
			inQuote = !inQuote
		}
	}
	return strings.Join(words, " "), opt
}

// searchUsage is the usage line of /search.
const searchUsage = "Usage: /search <words or \"quoted phrase\"> [--all] — every word must match (titles, your messages, replies, artifact names and archived turns); --all includes side chats."

// searchCommand answers /search: it starts a background scan of every
// chat's transcript for the words and lists the matches in a panel above the
// composer, where Up and Down pick one and Enter jumps to its turn. Side
// chats are left out unless --all is given. Only what the person saw is
// searched: titles, user messages, replies and artifact names; tool calls,
// results, thinking and saved outputs are never matched.
func (a *app) searchCommand(text, arg string) {
	query, opt := parseSearchArgs(arg)
	if len(searchTerms(query)) == 0 {
		a.notice(text, tr(searchUsage, "用法：/search <关键词或\"短语\"> [--all] — 多个词需同时命中（标题、用户消息、回复、产物名称与压缩归档）；--all 包含侧栏对话。"))
		return
	}
	st := a.searchUI()
	st.mu.Lock()
	if st.cancel != nil {
		st.cancel()
	}
	st.gen++
	gen := st.gen
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel = cancel
	st.mu.Unlock()
	snap := a.searchSnapshot()
	st.scanning.Set(true)
	st.hits.Set(nil)
	st.sel.Set(0)
	st.collapsed.Set("")
	st.footer.Set(tr("Searching…", "正在搜索…"))
	st.open.Set(true)
	st.rev.Set(st.rev.Peek() + 1)
	go func() {
		res, err := a.runSearch(ctx, query, opt, snap)
		a.post(func() {
			st.mu.Lock()
			stale := st.gen != gen
			st.mu.Unlock()
			if stale {
				return
			}
			a.finishSearch(text, query, res, err)
		})
	}()
}

// finishSearch shows the outcome of a scan on the UI thread.
func (a *app) finishSearch(text, query string, res searchResult, err error) {
	st := a.searchUI()
	st.scanning.Set(false)
	if errors.Is(err, context.Canceled) {
		return
	}
	if err != nil {
		st.open.Set(false)
		a.notice(text, tr("Could not search the chats: ", "无法搜索聊天记录：")+err.Error())
		return
	}
	if res.total == 0 {
		a.closeSearchPanel()
		msg := fmt.Sprintf(tr("No chat matches %q.", "没有聊天匹配 %q。"), query)
		if res.skipped > 0 {
			msg += "\n" + fmt.Sprintf(tr("Skipped %d unreadable chat(s).", "跳过 %d 个无法读取的会话。"), res.skipped)
		}
		a.notice(text, msg)
		return
	}
	st.hits.Set(res.hits)
	st.sel.Set(0)
	st.footer.Set(searchFooter(res))
	st.open.Set(true)
	st.rev.Set(st.rev.Peek() + 1)
}

// searchFooter says how many matches were kept of the total and how many
// chats could not be read.
func searchFooter(res searchResult) string {
	var parts []string
	if res.total > len(res.hits) {
		parts = append(parts, fmt.Sprintf(tr("Showing first %d of %d matches.", "显示前 %d 条，共 %d 条。"), len(res.hits), res.total))
	} else {
		parts = append(parts, fmt.Sprintf(tr("%d matches.", "共 %d 条。"), res.total))
	}
	if res.skipped > 0 {
		parts = append(parts, fmt.Sprintf(tr("Skipped %d unreadable chat(s).", "跳过 %d 个无法读取的会话。"), res.skipped))
	}
	return strings.Join(parts, " ")
}

// closeSearchPanel hides the /search results, cancels a scan in flight and
// drops the hits so a stale list cannot reopen.
func (a *app) closeSearchPanel() {
	st := a.searchUI()
	st.mu.Lock()
	if st.cancel != nil {
		st.cancel()
		st.cancel = nil
	}
	st.gen++
	st.mu.Unlock()
	st.scanning.Set(false)
	st.hits.Set(nil)
	st.sel.Set(0)
	st.footer.Set("")
	st.collapsed.Set("")
	if st.open.Peek() {
		st.open.Set(false)
	}
}

// searchPanelKey tells the composer's panel when to build the results: 0
// while the panel is closed, and a new number for each search or cancel.
func (a *app) searchPanelKey() int {
	st := a.searchUI()
	if !st.open.Get() {
		return 0
	}
	if !st.scanning.Get() && len(st.hits.Get()) == 0 {
		return 0
	}
	return st.rev.Get()
}

// searchPanelFor builds the results panel for key; key 0 builds nothing.
func (a *app) searchPanelFor(key int) {
	if key == 0 {
		return
	}
	a.searchPanel()
}

// searchKey handles the panel's keys while the composer holds no draft: Up
// and Down move the selection, Enter jumps to it and Escape cancels a scan
// in flight or closes the panel. It reports whether the key was used.
func (a *app) searchKey(k ui.TextKey) bool {
	st := a.searchUI()
	if !st.open.Peek() || (len(st.hits.Peek()) == 0 && !st.scanning.Peek()) {
		return false
	}
	if k.Mods == 0 && k.Key == ui.KeyEscape {
		if st.scanning.Peek() {
			a.cancelSearch()
			return true
		}
		a.closeSearchPanel()
		return true
	}
	if st.scanning.Peek() || strings.TrimSpace(a.draft.Peek()) != "" {
		return false
	}
	if k.Mods == 0 {
		switch k.Key {
		case ui.KeyUp:
			a.moveSearchSel(-1)
			return true
		case ui.KeyDown:
			a.moveSearchSel(1)
			return true
		}
	}
	if a.isSendKey(k.Key, k.Mods) {
		a.openSearchHit(st.sel.Peek())
		return true
	}
	return false
}

// cancelSearch stops a scan in flight and tells the person.
func (a *app) cancelSearch() {
	st := a.searchUI()
	st.mu.Lock()
	if st.cancel != nil {
		st.cancel()
		st.cancel = nil
	}
	st.gen++
	st.mu.Unlock()
	st.scanning.Set(false)
	a.closeSearchPanel()
	a.notice("/search", tr("Search cancelled.", "已取消搜索。"))
}

// moveSearchSel moves the panel's selection by delta, skipping rows of
// collapsed chats, wrapping around the list.
func (a *app) moveSearchSel(delta int) {
	st := a.searchUI()
	hits := st.hits.Peek()
	n := len(hits)
	if n == 0 {
		return
	}
	col := st.collapsed.Peek()
	sel := st.sel.Peek()
	for i := 0; i < n; i++ {
		sel = (sel + delta + n) % n
		if !searchCollapsed(col, hits[sel].sid) {
			st.sel.Set(sel)
			return
		}
	}
}

// searchCollapsed reports whether sid's rows are folded in the panel.
func searchCollapsed(set, sid string) bool {
	for _, x := range strings.Split(set, "\n") {
		if x != "" && x == sid {
			return true
		}
	}
	return false
}

// toggleSearchGroup folds or unfolds one chat's rows in the panel.
func (a *app) toggleSearchGroup(sid string) {
	st := a.searchUI()
	cur := st.collapsed.Peek()
	var kept []string
	for _, x := range strings.Split(cur, "\n") {
		if x != "" && x != sid {
			kept = append(kept, x)
		}
	}
	if !searchCollapsed(cur, sid) {
		kept = append(kept, sid)
	}
	st.collapsed.Set(strings.Join(kept, "\n"))
	// The panel is rebuilt only when its key changes, so a fold has to bump
	// the revision for the rows to disappear.
	st.rev.Set(st.rev.Get() + 1)
}

// openSearchHit jumps to the turn of the i-th match, opening its chat first
// when it is another one. The panel closes. Title hits just open the chat;
// an archived hit says the turn was compacted away.
func (a *app) openSearchHit(i int) {
	st := a.searchUI()
	hits := st.hits.Peek()
	if i < 0 || i >= len(hits) {
		return
	}
	h := hits[i]
	a.closeSearchPanel()
	a.openHit(h, true)
}

// openHit jumps to the turn of a match, opening its chat first when it is
// another one. The /search panel reports a match it cannot open or an
// archived turn as a notice in the chat (asCommand); the sidebar's search
// reports them as a toast.
func (a *app) openHit(h searchHit, asCommand bool) {
	tell := func(msg string) {
		if asCommand {
			a.notice("/search", msg)
			return
		}
		a.toast(msg)
	}
	c := a.conversationByID(h.convID)
	if c == nil {
		for _, x := range a.convs.Peek() {
			if x.sid == h.sid {
				c = x
				break
			}
		}
	}
	if c == nil {
		tell(fmt.Sprintf(tr("The chat %q is no longer open.", "聊天 %q 已不在列表中。"), h.title))
		return
	}
	switched := c != a.cur
	if switched {
		a.openConversationNow(c)
	}
	// Locate the chat in the sidebar whatever the hit kind: the list shows
	// the chat even when the search box still filters titles on the query.
	a.locateSidebarChat(c)
	if !h.titleHit && h.turn > 0 && c == a.cur {
		a.markSearchHit(c, h)
		a.landOnHit(c, h)
		if switched && a.c != nil {
			// The thread lays out the other chat's rows on the next frame:
			// jump again once it has, in case the list was not there yet.
			a.c.After(60*time.Millisecond, func() { a.landOnHit(c, h) })
		}
	}
	if h.archived && h.turn > 0 {
		tell(fmt.Sprintf(tr("Turn %d was compacted out of the window; this match comes from the chat's archive.",
			"第 %d 轮已被压缩出当前窗口；该结果来自会话归档。"), h.turn))
	} else if !switched && !h.titleHit && turnByNumber(a.turns.Peek(), h.turn) == nil {
		tell(fmt.Sprintf(tr("Turn %d is no longer in the current window.", "第 %d 轮已不在当前窗口。"), h.turn))
	}
}

// landOnHit scrolls the thread to the message of hit h in chat c: its
// reply when the match is in the reply, its question otherwise. A reply is
// then scrolled further, to the block holding the matched words: jumping to
// the reply's top leaves a match deep in a long reply below the fold. When c
// is not on show or the turn is not in the window it does nothing.
func (a *app) landOnHit(c *conversation, h searchHit) {
	if a.cur != c || h.turn <= 0 {
		return
	}
	user, reply := searchTurnsForHit(a.turns.Peek(), h)
	t := user
	if h.reply && reply != nil {
		t = reply
	}
	if t == nil {
		return
	}
	a.jumpTo(t)
	if h.reply {
		a.scrollReplyToHit(t)
	}
}

// turnByNumber finds the user turn numbered n in a chat's turns. A reply
// carries its turn's number; the user turn before it is the question, and
// the question itself carries the number too. A question with no reply yet
// takes the number after the last reply's.
func turnByNumber(turns []*turn, n int) *turn {
	var last *turn
	prev := 0
	for _, t := range turns {
		if t == nil {
			continue
		}
		if t.mine {
			last = t
			if t.num > 0 && t.num == n {
				return t
			}
			continue
		}
		if t.num > 0 {
			if t.num == n && last != nil {
				return last
			}
			prev = t.num
		}
	}
	if last != nil && prev+1 == n {
		return last
	}
	return nil
}

// searchHighlight returns the spans of a hit line: the prefix in the normal
// look and the snippet with the matched terms highlighted.
func searchHighlight(h searchHit) []ui.Span {
	prefix := searchHitLine(h)
	prefix = strings.TrimSuffix(prefix, h.snippet)
	normal := s.Of(s.FontSize(12), s.TextColor(fgText))
	marked := s.Of(s.FontSize(12), s.TextColor(fgText), s.Background(bgFieldHover))
	out := []ui.Span{{Text: prefix, Style: normal}}
	return append(out, snippetSpans(h.snippet, h.spans, normal, marked)...)
}

// snippetSpans turns a snippet into runs: normal outside the highlighted
// ranges and marked inside them.
func snippetSpans(text string, spans []textSpan, normal, marked s.Attr) []ui.Span {
	var out []ui.Span
	runes := []rune(text)
	at := 0
	for _, sp := range spans {
		if sp.start < at || sp.start > len(runes) {
			continue
		}
		end := sp.end
		if end > len(runes) {
			end = len(runes)
		}
		if sp.start > at {
			out = append(out, ui.Span{Text: string(runes[at:sp.start]), Style: normal})
		}
		if end > sp.start {
			out = append(out, ui.Span{Text: string(runes[sp.start:end]), Style: marked})
		}
		at = end
	}
	if at < len(runes) {
		out = append(out, ui.Span{Text: string(runes[at:]), Style: normal})
	}
	return out
}
