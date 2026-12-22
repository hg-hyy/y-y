// The composer's tool row: the buttons under the field where the message
// is written. Attach, the approval mode and the Local/Worktree picker sit
// on the left; the model, voice and send controls on the right.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// composerTools is the row of buttons under the composer field.
func (a *app) composerTools() {
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		a.ghostButton(tr("Attach", "附件"), kit.AttachIcon, a.attach, nil)
		a.approvalMenu()
		a.worktreeMenu()
		ui.Spacer()
		a.modelMenu()
		a.ghostButton(tr("Voice", "语音"), kit.VoiceIcon, a.startVoice, a.voiceOn.Peek)
		a.sendArea()
	})
}
