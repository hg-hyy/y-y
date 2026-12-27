// The unfinished-actions panel: the chat's dead letters, read from the
// chat's deadletter.jsonl, shown above the composer. A dead letter is a
// side-effecting call that started but whose outcome is unknown, or one that
// failed transiently and was not retried; the panel names them so the person
// can see what was left undone and check the workspace before retrying.
package app

import (
	"fmt"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/resilience"
	"yy/internal/ui/kit"
)

// deadPanel is the panel's state: the expand toggle, the chat whose panel was
// dismissed, and the dead letters of the chat on show. Its zero value works;
// the signals are made on first use.
type deadPanel struct {
	once    sync.Once
	open    *ui.Signal[bool]
	dismiss *ui.Signal[int]
	entries *ui.Signal[[]resilience.Entry]
}

// deadLetters returns the panel's signals, making them (and loading the chat
// on show's dead letters) on first use.
func (a *app) deadLetters() *deadPanel {
	a.dead.once.Do(func() {
		a.dead.open = ui.NewSignal(false)
		a.dead.dismiss = ui.NewSignal(0)
		a.dead.entries = ui.NewSignalFunc[[]resilience.Entry](nil, nil)
		a.dead.entries.Set(a.readDeadLetters())
	})
	return &a.dead
}

// readDeadLetters reads the dead letters of the chat on show.
func (a *app) readDeadLetters() []resilience.Entry {
	if a.cur == nil || a.cur.store == nil {
		return nil
	}
	entries, _ := resilience.ReadDeadLetters(a.cur.store.Dir())
	return unfinishedDeadLetters(entries)
}

// unfinishedDeadLetters drops dead letters recorded for a call that never
// ran: an argument schema rejection is refused before the tool starts, so it
// is not an unfinished action. Older builds recorded one as a transient
// failure (the message names the rejected property, often "timeout"); those
// stay in the chat's file but leave the panel.
func unfinishedDeadLetters(entries []resilience.Entry) []resilience.Entry {
	out := make([]resilience.Entry, 0, len(entries))
	for _, e := range entries {
		if strings.Contains(e.Reason, "validation error") || strings.Contains(e.Reason, "unexpected additional properties") {
			continue
		}
		out = append(out, e)
	}
	return out
}

// refreshDeadLetters re-reads the chat on show's dead letters into the
// panel's signal: a chat switch, a new dead letter and a finished turn call
// it.
func (a *app) refreshDeadLetters() {
	a.deadLetters().entries.Set(a.readDeadLetters())
}

// deadLetterPanel shows the chat's unfinished actions above the composer. The
// header toggles the list of entries; × hides the panel for the chat on show.
func (a *app) deadLetterPanel() {
	d := a.deadLetters()
	convID := 0
	if a.cur != nil {
		convID = a.cur.id
	}
	ui.Show(func() bool {
		return len(d.entries.Get()) > 0 && d.dismiss.Get() != convID
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(0, 24, 8, 24),
			s.PaddingRight(func() float32 { return a.chatRightPad() })).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(func() float32 { return a.chatWidth() }), s.Gap(4),
				s.Padding(8, 12), s.Radius(12), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf(tr("Unfinished actions (%d)", "未完成动作（%d）"), len(d.entries.Get()))
					}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText))
					ui.Spacer()
					ui.ButtonBase().Label(tr("Show details", "查看详情")).
						OnClick(func() { d.open.Set(!d.open.Peek()) }).
						Style(s.Padding(2, 6), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Text(func() string {
								if d.open.Get() {
									return tr("Hide details", "收起")
								}
								return tr("Show details", "查看详情")
							}).Style(s.FontSize(11.5), s.TextColor(fgMuted))
						})
					a.messageButton(tr("Hide unfinished actions", "隐藏未完成动作"), kit.CloseIcon, func() {
						d.dismiss.Set(convID)
					})
				})
				ui.Show(func() bool { return d.open.Get() }, func() {
					ui.For(d.entries, func(e resilience.Entry) string {
						return e.CallID + "\x00" + e.Tool + "\x00" + e.At.Format("15:04:05.000")
					}, func(e resilience.Entry) {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(e.Tool).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText), s.Shrink(0))
							ui.Text(e.Reason).Style(s.FontSize(12), s.TextColor(fgMuted), s.MinWidth(0), s.Shrink(1), s.MaxLines(2))
							ui.Spacer()
							ui.Text(e.At.Local().Format("15:04:05")).Style(s.FontSize(11), s.TextColor(fgFaint))
						})
					})
				}, nil)
			})
		})
	})
}
