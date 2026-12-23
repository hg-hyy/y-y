// Follow-up suggestions: an opt-in prompt note asks the model to end a
// reply with 2-3 suggested next steps after a marker line; the window
// strips that block from the reply text and shows the steps as buttons
// under the reply. Off by default, so the prompt stays byte-identical
// unless the person turns it on.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// followUpMarker starts the trailing block of suggested next steps.
	followUpMarker = "<!-- yy:follow-ups -->"
	// followUpMax caps how many suggestions the window shows.
	followUpMax = 3
)

// followUpNote is appended to the system prompt when follow-up suggestions
// are on.
const followUpNote = `Follow-up suggestions: when 2-3 natural next steps exist after your reply, end the reply with a line exactly "<!-- yy:follow-ups -->" followed by 2-3 lines each starting with "- ", one short suggestion per line (under 12 words). Omit the block when there is nothing useful to suggest, and never mention the block.`

// withFollowUps adds the follow-up note when the setting is on; off adds
// nothing, so the default prompt stays as it was.
func withFollowUps(text string, on bool) string {
	if !on {
		return text
	}
	return text + "\n\n" + followUpNote
}

// splitFollowUps splits a reply into its clean text and the suggested next
// steps after the marker. A reply without the marker comes back unchanged.
func splitFollowUps(text string) (string, []string) {
	i := strings.LastIndex(text, followUpMarker)
	if i < 0 {
		return text, nil
	}
	clean := strings.TrimRight(text[:i], " \t\r\n")
	var items []string
	for _, line := range strings.Split(text[i+len(followUpMarker):], "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(line, "- "))
		if item == "" {
			continue
		}
		if items = append(items, item); len(items) >= followUpMax {
			break
		}
	}
	return clean, items
}

// followUpsOn reports whether the window shows suggested follow-ups.
func (a *app) followUpsOn() bool { return a.prefsUI().followUps.Get() }

// replyPlain is a reply's text as the reader sees it: the suggested
// follow-ups stripped when the feature is on and the reply finished. With
// the feature off, or while the reply streams, it is the text untouched.
func (a *app) replyPlain(t *turn) string {
	if t == nil || t.text == nil {
		return ""
	}
	text := t.text.Get()
	if !a.followUpsOn() || t.done == nil || !t.done.Get() {
		return text
	}
	clean, _ := splitFollowUps(text)
	return clean
}

// followUpItems are the suggested next steps of a finished reply, empty
// when the feature is off or the reply is still streaming.
func (a *app) followUpItems(t *turn) []string {
	if t == nil || t.text == nil || t.done == nil || !a.followUpsOn() || !t.done.Get() {
		return nil
	}
	_, items := splitFollowUps(t.text.Get())
	return items
}

// followUps is the row of suggested next steps under a finished reply's
// actions: each is a button that puts the suggestion in the composer.
func (a *app) followUps(t *turn) {
	ui.Dynamic(func() {
		items := a.followUpItems(t)
		if len(items) == 0 {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Padding(2, 0, 0, 2)).Children(func() {
			for _, item := range items {
				text := item
				ui.ButtonBase().Label(text).Tooltip(text).OnClick(func() { a.useFollowUp(text) }).
					Style(s.Padding(6, 10), s.Radius(14), s.Background(bgField), s.BorderWidth(1),
						s.BorderColor(fgLine), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
					Children(func() {
						ui.Text(text).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
					})
			}
		})
	})
}

// useFollowUp puts a suggested next step in the composer, ready to edit or
// send.
func (a *app) useFollowUp(text string) { a.setComposerText(text) }
