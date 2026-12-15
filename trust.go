package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// askTrust holds the message until the person says whether the folder is
// trusted. It is called on the main thread from send, the first time a
// message is sent in a project folder.
func (a *app) askTrust(p *project, text string) {
	if p == nil {
		return
	}
	a.trustProj = p
	a.trustText = text
	a.trustPath.Set(p.path)
	a.trustOpen.Set(true)
}

// trustAnswer records the choice, saves it in the config and sends the
// message that waited for it.
func (a *app) trustAnswer(trusted bool) {
	p := a.trustProj
	text := a.trustText
	a.trustProj = nil
	a.trustText = ""
	a.trustOpen.Set(false)
	if p != nil {
		p.trusted = trusted
		p.trustAsked = true
		a.saveProjects()
		a.persistMeta(a.cur)
	}
	if text != "" {
		a.beginSend(text)
	}
}

// trustDialog asks whether yy may read the folder's AGENTS.md and skills.
func (a *app) trustDialog() {
	ui.Dialog(a.trustOpen, func(panel ui.Element) {
		panel.Style(s.Width(430), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text("Trust this folder?").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string { return a.trustPath.Get() }).
			Style(s.FontSize(12.5), s.Font("monospace"), s.TextColor(fgAccent))
		ui.Text("yy reads the folder's AGENTS.md and skills only when you trust it. The tools work in the folder either way.").
			Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(4))
		ui.Text("The answer is saved in the settings.").
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button("Don't trust").OnClick(func() { a.trustAnswer(false) })
			ui.PrimaryButton("Trust folder").OnClick(func() { a.trustAnswer(true) })
		})
	})
}
