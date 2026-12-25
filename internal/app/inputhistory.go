// Input history: the messages sent from the composer, newest last, recalled
// with Up and Down while the draft is empty or while stepping through it.
// The history lives for the session only and is shared by every chat.
package app

import "strings"

// inputHistoryMax is how many sent messages Up recalls.
const inputHistoryMax = 20

// inputHistory holds the sent messages and where the person is in them. Its
// zero value is ready to use.
type inputHistory struct {
	items []string
	// pos is the entry shown in the composer, counted from 1, and 0 when
	// not browsing (so the zero value of inputHistory is ready to use).
	pos int
	// saved is the draft as it was before browsing started, put back when
	// Down steps past the newest entry.
	saved string
}

// browsing reports whether Up or Down is stepping through sent messages.
func (h *inputHistory) browsing() bool { return h.pos > 0 }

// reset stops browsing: the next edit or send starts from the draft as it is.
func (h *inputHistory) reset() {
	h.pos = 0
	h.saved = ""
}

// record adds a sent message to the history. An empty message is ignored and
// the same text twice in a row counts once; only the newest inputHistoryMax
// entries are kept.
func (h *inputHistory) record(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if n := len(h.items); n > 0 && h.items[n-1] == text {
		h.reset()
		return
	}
	h.items = append(h.items, text)
	if len(h.items) > inputHistoryMax {
		h.items = h.items[len(h.items)-inputHistoryMax:]
	}
	h.reset()
}

// step moves through the history by delta (-1 older, +1 newer) and returns
// the text to show. current is the draft before browsing starts, restored
// when stepping past the newest entry. ok is false when there is nothing to
// move to: no history at all, or Down while not browsing.
func (h *inputHistory) step(delta int, current string) (text string, ok bool) {
	if len(h.items) == 0 {
		return "", false
	}
	if h.pos == 0 {
		if delta > 0 {
			return "", false
		}
		h.pos = len(h.items)
		h.saved = current
		return h.items[h.pos-1], true
	}
	next := h.pos + delta
	if next <= 0 {
		// Already at the oldest message: stay there.
		h.pos = 1
		return h.items[0], true
	}
	if next > len(h.items) {
		saved := h.saved
		h.reset()
		return saved, true
	}
	h.pos = next
	return h.items[next-1], true
}

// recallInput steps through the sent-message history from a composer key and
// puts the entry in the field, with the caret at its end. It reports whether
// the key was used.
func (a *app) recallInput(delta int) bool {
	cur := a.draft.Get()
	text, ok := a.inputHist.step(delta, cur)
	if !ok {
		return false
	}
	if a.field != nil {
		a.field.Focus()
		a.field.ReplaceText(0, len([]rune(cur)), text)
		n := len([]rune(text))
		a.field.SetTextSelection(n, n)
		return true
	}
	a.draft.Set(text)
	return true
}
