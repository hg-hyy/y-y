package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// slashItem is one line of the / menu: a command of yy's own, a skill, or a
// custom command, with what it does.
type slashItem struct {
	Name        string
	Description string
}

// slashItems is what the / menu offers: yy's commands, the chat's skills and
// its custom commands.
func (a *app) slashItems() []slashItem {
	items := []slashItem{
		{"/new", "Start a new chat"},
		{"/clear", "Clear this chat's messages"},
		{"/resume", "Resume a chat: /resume [name or id]"},
		{"/fork", "Fork this chat"},
		{"/rename", "Rename this chat: /rename <name>"},
		{"/undo", "Undo the last turn's file changes"},
		{"/rewind-files", "Undo the last turn's file changes"},
		{"/skills", "List the skills this folder offers"},
		{"/compact", "Summarize older history to free context"},
		{"/unsafe", "Turn the session-only unsafe mode on or off: /unsafe [on|off]"},
		{"/stop", "Stop the run in flight"},
	}
	for _, sk := range a.skillsFor(a.cur) {
		items = append(items, slashItem{Name: "/" + sk.Name, Description: sk.Description})
	}
	for _, c := range a.commandsFor(a.cur) {
		items = append(items, slashItem{Name: "/" + c.Name, Description: c.Description})
	}
	return items
}

// slashMatches are the items the draft's / word matches, in order. The menu
// shows only while the draft is one word that starts with /, so a message
// being written never hides behind it.
func (a *app) slashMatches() []slashItem {
	d := strings.TrimSpace(a.draft.Get())
	if !strings.HasPrefix(d, "/") || strings.ContainsAny(d, " \t\n") {
		return nil
	}
	lower := strings.ToLower(d)
	var out []slashItem
	for _, it := range a.slashItems() {
		if strings.HasPrefix(strings.ToLower(it.Name), lower) {
			out = append(out, it)
		}
	}
	return out
}

// slashMenu lists the / items the draft matches; clicking one fills the
// composer with it, ready for arguments or Enter.
func (a *app) slashMenu() {
	items := a.slashMatches()
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6), s.Gap(2), s.MaxHeight(220)).Children(func() {
		for _, it := range items {
			item := it
			ui.ButtonBase().Label(item.Name).OnClick(func() {
				a.draft.Set(item.Name + " ")
				if a.field != nil {
					a.field.Focus()
				}
			}).Style(s.Padding(6, 10), s.Radius(9), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgFieldHover))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(item.Name).Style(s.FontSize(13), s.Font("monospace"), s.TextColor(fgText))
					if item.Description != "" {
						ui.Text(item.Description).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1))
					}
				})
			})
		}
	})
}
