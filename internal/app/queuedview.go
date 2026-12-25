package app

import (
	"yy/internal/audit"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// queuedView lists the messages typed while the run is in flight: they wait
// for the run to end and then become turns of their own, and the × drops one
// before it is sent.
func (a *app) queuedView() {
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(8, 10), s.Gap(4)).Children(func() {
		ui.Text(tr("Queued · sent after this turn", "排队中 · 本轮结束后发送")).
			Style(s.FontSize(11), s.TextColor(fgFaint))
		ui.For(a.queued, func(q queuedMsg) int { return q.id }, func(q queuedMsg) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(audit.MaskSecrets(q.text, false)).Style(s.FontSize(12.5), s.TextColor(fgText),
					s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
				ui.Spacer()
				a.messageButton(tr("Remove queued message: ", "移除排队消息：")+oneLineText(q.text, 30), kit.CloseIcon, func() {
					a.dropQueued(a.cur, q.id)
				})
			})
		})
	})
}
