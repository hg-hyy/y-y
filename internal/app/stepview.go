// The rows of a reply's trace: each tool call as one line with its mark,
// what it did and how long it took, opening in place onto the call's
// arguments and result; a file call opens the file's change in the panel.
package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/ui/kit"
)

// stepRow is one line of the trace on the shared process-row geometry: a
// mark in the 24 DIP column, what was done, the line counts of a file call,
// a chevron for the details and the step's duration. Pressing the row opens
// the file of a write or edit call in the panel, or opens the call's details
// for any other tool; the chevron opens the details of a file call too. A
// step with a note shows it on a second line, aligned with the text column.
func (a *app) stepRow(st *step) {
	label := strings.TrimSpace(st.lead + st.strong + st.tail)
	reveal := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		streamRow(func() {
			ui.Box().Style(s.Width(15), s.Height(15), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
				s.Background(func() s.Color {
					if st.done.Get() {
						return bgFieldHover
					}
					return s.Transparent
				})).Children(func() {
				ui.Show(func() bool { return st.done.Get() },
					func() { ui.Icon(kit.DoneIcon).Style(s.FontSize(10), s.TextColor(fgMuted)) },
					func() { ui.Spinner().Style(s.FontSize(11), s.TextColor(fgMuted)) })
			})
		}, func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Spans(func() []ui.Span {
					return maskedParts([]textPart{
						{st.lead, s.TextColor(fgMuted)},
						{st.strong, s.Of(s.TextColor(fgText), s.FontWeight(s.Semibold))},
						{st.tail, s.TextColor(fgMuted)},
					}, reveal.Get())
				}).Style(s.FontSize(13), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
				ui.Show(func() bool { return audit.HasSecret(label) }, func() { a.secretEye(reveal) }, nil)
				ui.Show(func() bool { return st.detail != nil && st.detail.Peek().HasFile }, func() {
					d := st.detail.Get()
					ui.Text(fmt.Sprintf("+%d", d.Added)).Style(s.FontSize(11.5), s.TextColor(fgStepAdd), s.MaxLines(1))
					ui.Text(fmt.Sprintf("-%d", d.Removed)).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(1))
				}, nil)
			})
			ui.Show(func() bool { return st.open != nil && st.detail != nil }, func() {
				ui.ButtonBase().Label(tr("Step details", "步骤详情")).
					Tooltip(tr("Show the call's arguments and result", "查看调用参数与结果")).
					OnClick(func() { st.open.Set(!st.open.Peek()) }).
					Style(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
					Children(func() {
						ui.Icon(func() *ui.SVG {
							if st.open.Get() {
								return kit.ChevronDownIcon
							}
							return kit.ChevronRightIcon
						}).Style(s.FontSize(10), s.TextColor(fgFaint))
					})
			}, nil)
			ui.Text(func() string { return st.duration(a.now.Get()) }).
				Style(s.FontSize(11.5), s.TextColor(fgFaint), s.NoShrink(true))
		}, label, func() string {
			if st.detail != nil && st.detail.Peek().HasFile {
				return tr("Open ", "在右侧查看 ") + st.detail.Peek().File
			}
			return tr("Show the call's arguments and result", "展开调用参数与结果")
		}, func() { a.stepClicked(st) })
		ui.Show(func() bool { return st.note != nil && st.note.Get() != "" }, func() {
			ui.Text(func() string { return audit.MaskSecrets(st.note.Get(), false) }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingLeft(streamMarkCol+streamRowGap),
					s.MaxLines(maxAskSteps*2))
		})
		a.stepInlineDiff(st)
		a.stepDetails(st)
	})
}

// stepClicked handles a press on a step's line: a file call opens its change
// in the panel, any other call opens or closes its details.
func (a *app) stepClicked(st *step) {
	if st.detail != nil {
		if d := st.detail.Peek(); d.HasFile && d.File != "" {
			a.openStepFile(d.File)
			return
		}
	}
	if st.open != nil {
		st.open.Set(!st.open.Peek())
	}
}

// stepDetails is a step's opened block: its arguments and its result. It
// opens and closes in place with a fade and a short rise — never a height
// animation, which would lay out the whole reply on every frame. The result
// keeps its head and tail lines with their terminal colors, since errors
// are at the end of a long output.
func (a *app) stepDetails(st *step) {
	if st.open == nil || st.detail == nil {
		return
	}
	ui.Show(func() bool { return st.open.Get() }, func() {
		ui.DynamicOn(func() stepDetail { return st.detail.Get() }, func(d stepDetail) {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10),
				s.Background(bgField), s.Gap(6), s.PaddingLeft(streamMarkCol+streamRowGap),
				ui.Animate(kit.FadeTransition()),
				s.Enter(s.Opacity(0), s.Y(-3)),
				s.Exit(s.Opacity(0), s.Y(-3))).Children(func() {
				if d.Args != "" {
					ui.Text(tr("Arguments", "参数")).Style(s.FontSize(10.5), s.TextColor(fgFaint))
					ui.Text(clipDetail(d.Args, detailMaxRunes)).
						Style(s.Font("monospace"), s.FontSize(11), s.TextColor(fgMuted))
				}
				if d.Result != "" {
					ui.Text(tr("Result", "结果")).Style(s.FontSize(10.5), s.TextColor(fgFaint))
					ui.ScrollView().Style(s.MaxHeight(240)).Children(func() {
						ui.Text(clipOutput(d.Result)).
							Style(s.Font("monospace"), s.FontSize(11), s.TextColor(fgMuted))
					})
				}
				if d.Args == "" && d.Result == "" {
					ui.Text(tr("Waiting for the call's details…", "等待调用详情…")).
						Style(s.FontSize(11.5), s.TextColor(fgFaint))
				}
			})
		})
	}, nil)
}
