// Chat search: /search <words> scans the transcripts under the sessions
// folder (read-only, no index) and lists the matches in a panel above the
// composer; Enter jumps to the chosen turn.
package app

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/session"
	"yy/internal/transcript"
)

// How much of a match a snippet shows before and after the words.
const (
	searchSnippetBefore = 30
	searchSnippetAfter  = 60
)

// searchHit is one match: the chat it is in, the turn it belongs to and the
// text around the words.
type searchHit struct {
	key     int
	convID  int
	sid     string
	title   string
	turn    int
	snippet string
}

// searchOptions are the flags of /search.
type searchOptions struct {
	all   bool
	tools bool
}

// chatSearchState is the /search panel's state. Its zero value works; the
// signals are made on first use.
type chatSearchState struct {
	once   sync.Once
	open   *ui.Signal[bool]
	sel    *ui.Signal[int]
	hits   *ui.Signal[[]searchHit]
	rev    *ui.Signal[int]
	footer *ui.Signal[string]
}

// searchUI returns the panel's signals, making them on first use.
func (a *app) searchUI() *chatSearchState {
	a.chatSearch.once.Do(func() {
		a.chatSearch.open = ui.NewSignal(false)
		a.chatSearch.sel = ui.NewSignal(0)
		a.chatSearch.hits = ui.NewSignalFunc[[]searchHit](nil, nil)
		a.chatSearch.rev = ui.NewSignal(0)
		a.chatSearch.footer = ui.NewSignal("")
	})
	return &a.chatSearch
}

// parseSearchArgs splits /search's argument into the words to find and its
// flags.
func parseSearchArgs(arg string) (string, searchOptions) {
	var opt searchOptions
	var words []string
	for _, f := range strings.Fields(arg) {
		switch strings.ToLower(f) {
		case "--all":
			opt.all = true
		case "--tools":
			opt.tools = true
		default:
			words = append(words, f)
		}
	}
	return strings.Join(words, " "), opt
}

// searchCommand answers /search: it scans every chat's transcript for the
// words and lists the matches in a panel above the composer, where Up and
// Down pick one and Enter jumps to its turn. Side chats are left out unless
// --all is given, and tool calls and results unless --tools.
func (a *app) searchCommand(text, arg string) {
	query, opt := parseSearchArgs(arg)
	if query == "" {
		a.notice(text, tr("Usage: /search <words> [--all] [--tools] — searches the text of your chats; --all includes side chats, --tools includes tool calls and results.",
			"用法：/search <关键词> [--all] [--tools] — 搜索聊天记录正文；--all 包含侧栏对话，--tools 包含工具调用与结果。"))
		return
	}
	hits, skipped, err := a.searchChats(query, opt)
	if err != nil {
		a.notice(text, tr("Could not search the chats: ", "无法搜索聊天记录：")+err.Error())
		return
	}
	footer := ""
	if skipped > 0 {
		footer = fmt.Sprintf(tr("Skipped %d unreadable chat(s).", "跳过 %d 个无法读取的会话。"), skipped)
	}
	if len(hits) == 0 {
		msg := fmt.Sprintf(tr("No chat matches %q.", "没有聊天匹配 %q。"), query)
		if footer != "" {
			msg += "\n" + footer
		}
		a.closeSearchPanel()
		a.notice(text, msg)
		return
	}
	st := a.searchUI()
	st.hits.Set(hits)
	st.sel.Set(0)
	st.footer.Set(footer)
	st.open.Set(true)
	st.rev.Set(st.rev.Peek() + 1)
}

// closeSearchPanel hides the /search results.
func (a *app) closeSearchPanel() {
	st := a.searchUI()
	if st.open.Peek() {
		st.open.Set(false)
	}
}

// searchChats scans every chat's transcript.json under the sessions folder
// for query, ignoring case; a Chinese query matches as a plain substring.
// Side chats are left out unless opt.all is set, and tool calls and results
// unless opt.tools. A transcript that cannot be read is counted in skipped
// and does not stop the scan; nothing is written to disk.
func (a *app) searchChats(query string, opt searchOptions) (hits []searchHit, skipped int, err error) {
	low := strings.ToLower(strings.TrimSpace(query))
	if low == "" {
		return nil, 0, nil
	}
	infos, err := session.List(a.sessionRoot())
	if err != nil {
		return nil, 0, err
	}
	bySID := make(map[string]*conversation, len(a.convs.Peek()))
	for _, c := range a.convs.Peek() {
		if c != nil && c.sid != "" {
			bySID[c.sid] = c
		}
	}
	for _, info := range infos {
		if info.Meta.Side && !opt.all {
			continue
		}
		items, rerr := transcript.ReadItems(info.Dir)
		if rerr != nil {
			if !errors.Is(rerr, fs.ErrNotExist) {
				skipped++
			}
			continue
		}
		title := info.Meta.Title
		convID := 0
		if c := bySID[info.ID]; c != nil {
			convID = c.id
			if t := strings.TrimSpace(c.title.Peek()); t != "" {
				title = t
			}
		}
		if strings.TrimSpace(title) == "" {
			title = "New chat"
		}
		hits = append(hits, searchTranscript(items, info.Meta.Turn, info.ID, convID, title, low, opt)...)
	}
	for i := range hits {
		hits[i].key = i
	}
	return hits, skipped, nil
}

// searchTranscript finds the query in one transcript's items: the user's
// prompts and the assistant's text, and with opt.tools the tool calls'
// arguments and results. Turns are numbered as the window numbers them: a
// shown user prompt opens a turn, counting back from the store's last turn
// when compaction trimmed older ones.
func searchTranscript(items []*message.Message, metaTurn int, sid string, convID int, title, low string, opt searchOptions) []searchHit {
	shown := 0
	for _, m := range items {
		if m != nil && m.Role == message.RoleUser && shownPrompt(m) != "" {
			shown++
		}
	}
	next := metaTurn - shown
	if next < 0 {
		next = 0
	}
	cur := 0
	var out []searchHit
	add := func(turn int, text string) {
		snip, ok := searchSnippet(text, low)
		if !ok {
			return
		}
		if turn < 1 {
			turn = 1
		}
		out = append(out, searchHit{sid: sid, convID: convID, title: title, turn: turn, snippet: snip})
	}
	for _, m := range items {
		if m == nil {
			continue
		}
		switch m.Role {
		case message.RoleUser:
			text := shownPrompt(m)
			if text == "" {
				continue
			}
			next++
			cur = next
			add(cur, text)
		case message.RoleAssistant:
			for _, ct := range m.Contents {
				switch v := ct.(type) {
				case *message.TextContent:
					if v != nil && v.Text != "" {
						add(cur, v.Text)
					}
				case *message.FunctionCallContent:
					if opt.tools && v != nil && v.Arguments != "" {
						add(cur, v.Arguments)
					}
				}
			}
		case message.RoleTool:
			if !opt.tools {
				continue
			}
			for _, ct := range m.Contents {
				if fr, ok := ct.(*message.FunctionResultContent); ok && fr != nil {
					add(cur, resultText(fr.Result))
				}
			}
		}
	}
	return out
}

// searchSnippet is the text around the first match of low in text, with
// whitespace squeezed to single spaces and ellipses where it was cut. ok is
// false when text does not hold low.
func searchSnippet(text, low string) (string, bool) {
	low = strings.ToLower(low)
	if low == "" || text == "" {
		return "", false
	}
	i := strings.Index(strings.ToLower(text), low)
	if i < 0 {
		return "", false
	}
	if i > len(text) {
		i = len(text)
	}
	r := []rune(text)
	start := utf8.RuneCountInString(text[:i])
	if start > len(r) {
		start = len(r)
	}
	end := start + utf8.RuneCountInString(low)
	if end > len(r) {
		end = len(r)
	}
	lo := start - searchSnippetBefore
	if lo < 0 {
		lo = 0
	}
	hi := end + searchSnippetAfter
	if hi > len(r) {
		hi = len(r)
	}
	snip := strings.Join(strings.Fields(string(r[lo:hi])), " ")
	if lo > 0 {
		snip = "…" + snip
	}
	if hi < len(r) {
		snip += "…"
	}
	return snip, true
}

// searchHitLine is how one match reads in the panel: the chat's title, the
// turn it is in and the text around the words.
func searchHitLine(h searchHit) string {
	return h.title + " · " + fmt.Sprintf(tr("turn %d", "第 %d 轮"), h.turn) + " · " + h.snippet
}

// searchPanelKey tells the composer's panel when to build the results: 0
// while the panel is closed, and a new number for each search.
func (a *app) searchPanelKey() int {
	st := a.searchUI()
	if !st.open.Get() || len(st.hits.Get()) == 0 {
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

// searchPanel lists the matches above the composer, one row per match in the
// order the scan found them: grouped by chat, oldest turn first. Clicking a
// row jumps to its turn, as Enter does for the selected one.
func (a *app) searchPanel() {
	st := a.searchUI()
	hits := st.hits.Peek()
	if !st.open.Peek() || len(hits) == 0 {
		return
	}
	refs := make([]ui.Element, len(hits))
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6)).Children(func() {
		ui.ScrollView().Style(s.MaxHeight(240)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				for i, h := range hits {
					hit, idx := h, i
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
						ui.Text(searchHitLine(hit)).Style(s.FontSize(12), s.TextColor(fgText),
							s.NoWrap(true), s.MaxLines(1))
					})
				}
			})
		})
		ui.Show(func() bool { return st.footer.Get() != "" }, func() {
			ui.Text(func() string { return st.footer.Get() }).
				Style(s.FontSize(11), s.TextColor(fgMuted), s.Padding(4, 10, 2, 10))
		}, nil)
	})
	ui.Watch(func() int { return st.sel.Get() }, func(sel, _ int) {
		if sel >= 0 && sel < len(refs) {
			refs[sel].ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// searchKey handles the panel's keys while the composer holds no draft: Up
// and Down move the selection, Enter jumps to it and Escape closes the
// panel. It reports whether the key was used.
func (a *app) searchKey(k ui.TextKey) bool {
	st := a.searchUI()
	if !st.open.Peek() || len(st.hits.Peek()) == 0 {
		return false
	}
	if k.Mods == 0 && k.Key == ui.KeyEscape {
		a.closeSearchPanel()
		return true
	}
	if strings.TrimSpace(a.draft.Peek()) != "" {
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

// moveSearchSel moves the panel's selection by delta, wrapping around it.
func (a *app) moveSearchSel(delta int) {
	st := a.searchUI()
	n := len(st.hits.Peek())
	if n == 0 {
		return
	}
	st.sel.Set((st.sel.Peek() + delta + n) % n)
}

// openSearchHit jumps to the turn of the i-th match, opening its chat first
// when it is another one. The panel closes.
func (a *app) openSearchHit(i int) {
	st := a.searchUI()
	hits := st.hits.Peek()
	if i < 0 || i >= len(hits) {
		return
	}
	h := hits[i]
	a.closeSearchPanel()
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
		a.notice("/search", fmt.Sprintf(tr("The chat %q is no longer open.", "聊天 %q 已不在列表中。"), h.title))
		return
	}
	if c != a.cur {
		a.openConversationNow(c)
		a.landOnTurn(c, h.turn)
		// The thread lays out the other chat's rows on the next frame: jump
		// again once it has, in case the list was not there yet.
		if a.c != nil {
			a.c.After(60*time.Millisecond, func() { a.landOnTurn(c, h.turn) })
		}
		return
	}
	a.landOnTurn(c, h.turn)
}

// landOnTurn scrolls the thread to turn n of chat c, when c is on show and
// the turn is in its transcript.
func (a *app) landOnTurn(c *conversation, n int) {
	if a.cur != c {
		return
	}
	if t := turnByNumber(a.turns.Peek(), n); t != nil {
		a.jumpTo(t)
	}
}

// turnByNumber finds the user turn numbered n in a chat's turns. A reply
// carries its turn's number; the user turn before it is the question. A
// question with no reply yet takes the number after the last reply's.
func turnByNumber(turns []*turn, n int) *turn {
	var last *turn
	prev := 0
	for _, t := range turns {
		if t.mine {
			last = t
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
