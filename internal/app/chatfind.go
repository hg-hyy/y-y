// In-chat find: Ctrl+F opens a bar above the composer that finds every
// occurrence of the words in the chat on show, jumps to it (highlighting its
// turn) and steps through them with Enter/Shift+Enter. Global chat search
// stays on /search (Ctrl+Shift+F puts it in the composer).
package app

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/shown"
)

// findHit is one occurrence of the query in a turn.
type findHit struct {
	turnID  int
	offset  int
	snippet string
}

// chatFindState is the in-chat find bar's state. Its zero value works; the
// signals are made on first use.
type chatFindState struct {
	once  sync.Once
	open  *ui.Signal[bool]
	query *ui.Signal[string]
	hits  *ui.Signal[[]findHit]
	sel   *ui.Signal[int]
	cur   *ui.Signal[int]
	field *ui.TextAreaElement
	ready bool
}

// findUI returns the find bar's signals, making them on first use.
func (a *app) findUI() *chatFindState {
	a.chatFind.once.Do(func() {
		a.chatFind.open = ui.NewSignal(false)
		a.chatFind.query = ui.NewSignal("")
		a.chatFind.hits = ui.NewSignalFunc[[]findHit](nil, nil)
		a.chatFind.sel = ui.NewSignal(0)
		a.chatFind.cur = ui.NewSignal(0)
		a.chatFind.ready = true
	})
	return &a.chatFind
}

// openChatFind opens the find bar for the chat on show with a fresh query
// and gives it the focus.
func (a *app) openChatFind() {
	st := a.findUI()
	st.query.Set("")
	st.hits.Set(nil)
	st.sel.Set(0)
	st.cur.Set(0)
	st.open.Set(true)
	if st.field != nil {
		st.field.Focus()
	}
}

// closeChatFind hides the find bar, drops the highlight and gives the
// composer back its focus.
func (a *app) closeChatFind() {
	st := a.findUI()
	if !st.open.Peek() {
		return
	}
	st.open.Set(false)
	st.hits.Set(nil)
	st.sel.Set(0)
	st.cur.Set(0)
	st.field = nil
	if a.field != nil {
		a.field.Focus()
	}
}

// findMatches lists every occurrence of query in the chat's turns, in turn
// order and left to right, ignoring case.
func findMatches(turns []*turn, query string) []findHit {
	q := strings.ToLower(query)
	if q == "" {
		return nil
	}
	var hits []findHit
	for _, t := range turns {
		if t == nil || t.text == nil {
			continue
		}
		text := shown.StripFollowUps(t.text.Peek())
		low := strings.ToLower(text)
		runes := []rune(text)
		from := 0
		for {
			i := strings.Index(low[from:], q)
			if i < 0 {
				break
			}
			at := from + i
			hits = append(hits, findHit{turnID: t.id, offset: at, snippet: findSnippet(runes, text, at, len(q))})
			from = at + len(q)
			if from >= len(low) {
				break
			}
		}
	}
	return hits
}

// findSnippet is the text around the match at byte offset at, cut to about
// 80 runes with ellipses where it was cut.
func findSnippet(runes []rune, text string, at, size int) string {
	if at > len(text) {
		at = len(text)
	}
	start := utf8.RuneCountInString(text[:at])
	end := start + utf8.RuneCountInString(text[at:min(at+size, len(text))])
	lo := start - 24
	if lo < 0 {
		lo = 0
	}
	hi := end + 40
	if hi > len(runes) {
		hi = len(runes)
	}
	out := string(runes[lo:hi])
	out = strings.ReplaceAll(out, "\n", " ")
	out = strings.ReplaceAll(out, "\r", " ")
	if lo > 0 {
		out = "…" + out
	}
	if hi < len(runes) {
		out = out + "…"
	}
	return out
}

// findGoto moves the highlight to h's turn and scrolls the thread to it.
func (a *app) findGoto(h findHit) {
	st := a.findUI()
	st.cur.Set(h.turnID)
	for _, t := range a.turns.Peek() {
		if t != nil && t.id == h.turnID {
			a.jumpTo(t)
			return
		}
	}
}

// findStep moves the selection by delta matches, wrapping around.
func (a *app) findStep(delta int) {
	st := a.findUI()
	hits := st.hits.Peek()
	n := len(hits)
	if n == 0 {
		return
	}
	sel := (st.sel.Peek() + delta + n) % n
	st.sel.Set(sel)
	a.findGoto(hits[sel])
}

// findCount is the bar's match counter: "3/12", "No matches" or empty while
// the query is blank.
func (a *app) findCount() string {
	st := a.findUI()
	if strings.TrimSpace(st.query.Get()) == "" {
		return ""
	}
	hits := st.hits.Get()
	if len(hits) == 0 {
		return tr("No matches", "无匹配")
	}
	sel := st.sel.Get()
	if sel < 0 || sel >= len(hits) {
		sel = 0
	}
	return fmt.Sprintf("%d/%d", sel+1, len(hits))
}

// findMark reports whether the turn id is the one the find bar highlights.
func (a *app) findMark(id int) bool {
	if !a.chatFind.ready {
		return false
	}
	st := a.findUI()
	if !st.open.Peek() {
		return false
	}
	cur := st.cur.Peek()
	return cur != 0 && cur == id
}

// findBar is the in-chat find bar above the composer: the field, the match
// counter and the previous, next and close buttons.
func (a *app) findBar() {
	st := a.findUI()
	if !st.open.Get() {
		return
	}
	ui.Effect(func() {
		hits := findMatches(a.turns.Get(), st.query.Get())
		st.hits.Set(hits)
		st.sel.Set(0)
		if len(hits) > 0 {
			a.findGoto(hits[0])
		} else {
			st.cur.Set(0)
		}
	})
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6, 10), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			field := ui.TextArea(st.query).Lines(1, 1).Placeholder(tr("Find in chat", "在会话中查找"))
			st.field = field
			field.Style(s.Grow(1), s.FontSize(13), s.TextColor(fgText), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.Radius(9), s.Padding(4, 8), s.CaretColor(fgAccent))
			field.Focus()
			field.OnTextKey(func(k ui.TextKey) bool {
				switch k.Key {
				case ui.KeyEnter:
					if k.Mods == ui.Shift {
						a.findStep(-1)
					} else if k.Mods == 0 {
						a.findStep(1)
					}
					return true
				case ui.KeyUp:
					a.findStep(-1)
					return true
				case ui.KeyDown:
					a.findStep(1)
					return true
				case ui.KeyEscape:
					if k.Mods == 0 {
						a.closeChatFind()
						return true
					}
				}
				return false
			})
			ui.Text(func() string { return a.findCount() }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.MinWidth(48), s.NoWrap(true), s.MaxLines(1))
			ui.Button(tr("Previous match", "上一个匹配")).OnClick(func() { a.findStep(-1) }).
				Style(s.FontSize(12), s.Padding(4, 8), s.Radius(8), s.Cursor(s.CursorPointer))
			ui.Button(tr("Next match", "下一个匹配")).OnClick(func() { a.findStep(1) }).
				Style(s.FontSize(12), s.Padding(4, 8), s.Radius(8), s.Cursor(s.CursorPointer))
			ui.Button(tr("Close find", "关闭查找")).OnClick(func() { a.closeChatFind() }).
				Style(s.FontSize(12), s.Padding(4, 8), s.Radius(8), s.Cursor(s.CursorPointer))
		})
		ui.Show(func() bool {
			hits := st.hits.Get()
			sel := st.sel.Get()
			return sel >= 0 && sel < len(hits)
		}, func() {
			ui.Text(func() string {
				hits := st.hits.Get()
				sel := st.sel.Get()
				if sel < 0 || sel >= len(hits) {
					return ""
				}
				return hits[sel].snippet
			}).Style(s.FontSize(11), s.TextColor(fgMuted), s.NoWrap(true), s.MaxLines(1), s.Padding(0, 4))
		}, nil)
	})
}
