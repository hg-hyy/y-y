// The composer's tool row: the buttons under the field where the message
// is written. Attach, the approval mode and the Local/Worktree picker sit
// on the left; the model, voice and send controls on the right.
package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// composerCompactWidth is the chat width under which the composer's tool
// row drops the labels of its icon buttons: the chat column can shrink to
// chatMinWidth (420), and the icons with their tooltips keep every control
// inside it while the labels would push the send button under the panel or
// the question rail. Below it the labels do not fit with the rail's pad.
const composerCompactWidth float32 = 536

// composerCompact reports whether the chat column is too narrow for the
// composer's labelled buttons.
func (a *app) composerCompact() bool {
	if a.c == nil {
		return false
	}
	return a.roomWidth() < composerCompactWidth
}

// composerTools is the row of buttons under the composer field.
func (a *app) composerTools() {
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		a.ghostButton(tr("Attach", "附件"), kit.AttachIcon, a.attach, nil, true)
		a.approvalMenu()
		a.worktreeMenu()
		ui.Spacer()
		a.modelMenu()
		a.ghostButton(tr("Voice", "语音"), kit.VoiceIcon, a.startVoice, a.voiceOn.Peek, true)
		a.sendArea()
	})
}

// ghostButton is a small button with an icon and a label, quiet until hovered.
// A compactable one shows its icon alone while the composer is compact, and
// keeps its label as its accessible name and tooltip.
func (a *app) ghostButton(label string, ic *ui.SVG, fn func(), on func() bool, compactable bool) {
	el := ui.ButtonBase().Label(label).Tooltip(label).
		Style(s.Padding(4, 7), s.Gap(5), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)))
	if fn == nil {
		el.Disabled(true)
	} else {
		el.OnClick(fn)
	}
	if on != nil {
		el.Style(s.Background(func() s.Color {
			if on() {
				return bgFieldHover
			}
			return s.Transparent
		}))
	}
	el.Children(func() {
		ui.Icon(ic).Style(s.FontSize(14), s.TextColor(func() s.Color {
			if on != nil && on() {
				return fgAccent
			}
			return fgMuted
		}))
		ui.Show(func() bool { return a.showGhostLabel(compactable) }, func() {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(func() s.Color {
				if on != nil && on() {
					return fgText
				}
				return fgMuted
			}))
		}, nil)
	})
}

// showGhostLabel reports whether the ghost button's label is shown: the
// compact ones keep the icon alone while the composer is compact.
func (a *app) showGhostLabel(compactable bool) bool {
	return !compactable || !a.composerCompact()
}

// composerPadLeft is the composer's left padding: 24 normally, 14 while the
// composer is compact so its tool row keeps the room the labels gave up.
func (a *app) composerPadLeft() float32 {
	if a.composerCompact() {
		return 14
	}
	return 24
}

// sendButtonSize is the diameter of the composer's one round button.
const sendButtonSize float32 = 32

// stopClickCooldown is how long a click on the stop button is ignored after a
// message sent during a run turned the button from send to stop: a double
// click on send must not stop the run it just queued.
const stopClickCooldown = 450 * time.Millisecond

// hasSendable reports whether the composer holds something to send: text in
// the field, an image or file attachment, or a folded long paste.
func (a *app) hasSendable() bool {
	return strings.TrimSpace(a.draft.Get()) != "" || len(a.atts.Get()) > 0
}

// muteStop makes the stop button ignore clicks for d from now.
func (a *app) muteStop(d time.Duration) {
	a.stopMuteUntil.Store(time.Now().Add(d).UnixMilli())
}

// stopMuted reports whether the stop button's cooldown is still running.
func (a *app) stopMuted() bool {
	until := a.stopMuteUntil.Load()
	return until > 0 && time.Now().UnixMilli() < until
}

// stopFromButton stops the run on show, unless the button just turned from
// send to stop after a message was queued: a click that fast is the second
// half of a double click on send.
func (a *app) stopFromButton() {
	if a.stopMuted() {
		return
	}
	a.stop()
}

// sendArea is the composer's one round button: it sends when there is
// something to send, and stops while a run is in flight and nothing waits to
// be sent. A message sent during a run waits in the queue card, so the
// button turns into stop as the field clears; Esc and /stop stop the run as
// well.
func (a *app) sendArea() {
	stop := func() bool { return a.busy.Get() && !a.hasSendable() }
	ui.Show(stop, func() {
		ui.ButtonBase().Label(tr("Stop", "停止")).Tooltip(tr("Stop (Esc)", "停止（Esc）")).OnClick(a.stopFromButton).
			Style(s.Width(sendButtonSize), s.Height(sendButtonSize), s.Radius(sendButtonSize/2),
				s.Background(fgAccent), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.86))).
			Children(func() { ui.Icon(kit.StopIcon).Style(s.FontSize(18), s.TextColor(bgWindow)) })
	}, func() {
		ui.ButtonBase().Label(tr("Send", "发送")).Tooltip(tr("Send", "发送")).OnClick(a.send).
			Disabled(func() bool { return !a.hasSendable() }).
			Style(s.Width(sendButtonSize), s.Height(sendButtonSize), s.Radius(sendButtonSize/2),
				s.Cursor(s.CursorPointer),
				s.Background(func() s.Color {
					// With blur off, the button falls back to a solid accent
					// fill; the glass material is nil then and paints this.
					if a.fGlass.Get() {
						return s.Transparent
					}
					return s.RGBA(38, 108, 246, 1)
				})).
			MaterialFunc(func() ui.Material {
				return kit.GlassLayer{Tint: s.RGBA(38, 108, 246, 0.92), Interactive: true}.Material(a.fGlass.Get())
			}).
			Children(func() { ui.Icon(kit.SendIcon).Style(s.FontSize(16), s.TextColor(s.RGBA(255, 255, 255, 1))) })
	})
}
