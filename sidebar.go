package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// approvalMode is how much yy asks before it runs a tool.
type approvalMode int

const (
	approveAuto approvalMode = iota
	approveNetwork
	approveAlways
)

// approvalModes are what the approval menu offers, in its order.
var approvalModes = []struct {
	mode approvalMode
	name string
	hint string
}{
	{approveAuto, "auto", "Run every tool without asking"},
	{approveNetwork, "network", "Ask before a tool reaches the network"},
	{approveAlways, "always", "Ask before every tool call"},
}

func approvalModeOf(name string) approvalMode {
	switch name {
	case "network":
		return approveNetwork
	case "always":
		return approveAlways
	}
	return approveAuto
}

// approvalName is the config's name of a mode.
func approvalName(m approvalMode) string {
	for _, p := range approvalModes {
		if p.mode == m {
			return p.name
		}
	}
	return "auto"
}

// approvalTitle is what the composer's approval button says.
func approvalTitle(m approvalMode) string {
	switch m {
	case approveNetwork:
		return "Ask network"
	case approveAlways:
		return "Ask all"
	}
	return "Auto"
}

// sidebarView is the list of chats on the left, and what opens and closes it.
func (a *app) sidebarView() {
	open := func() bool { return a.sidebar.Get() }
	ui.Box().Style(
		s.Width(func() float32 {
			if open() {
				return 252
			}
			return 0
		}),
		s.Height(s.Fill), s.Background(bgSidebar), s.Overflow(s.Clip),
	).Children(func() {
		ui.Show(open, func() {
			// The line between the list and the thread rides on this column,
			// which a closed sidebar does not make at all.
			ui.Column().Style(s.Width(252), s.Height(s.Fill),
				s.BorderWidth(0, 1, 0, 0), s.BorderColor(fgLine)).Children(func() {
				ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
					s.PaddingLeft(16)).DragWindow().Children(func() {
					a.iconButton("Hide chats", panelIcon, a.toggleSidebar)
				})
				ui.Box().Style(s.Height(1), s.Background(fgLine))
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(10), s.Gap(10)).Children(func() {
					ui.ButtonBase().Label("New chat").OnClick(a.newChat).
						Style(s.Width(s.Fill), s.Height(32), s.Gap(7), s.Radius(10), s.Padding(0, 9),
							s.Background(bgField), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Icon(plusIcon).Style(s.FontSize(14), s.TextColor(fgMuted))
							ui.Text("New chat").Style(s.FontSize(13), s.TextColor(fgMuted))
							ui.Spacer()
							ui.Text("⌘N").Style(s.FontSize(11), s.TextColor(fgFaint))
						})
					a.projectsView()
					ui.Row().Style(s.Padding(2, 4), s.Align(s.Center)).Children(func() {
						ui.Text("CHATS").Style(s.FontSize(10.5), s.LetterSpacing(0.6), s.TextColor(fgFaint))
						ui.Show(func() bool { return a.projID.Get() != 0 }, func() {
							ui.Spacer()
							ui.ButtonBase().Label("All chats").
								Tooltip("Show every chat, not only this project's").
								OnClick(a.clearProject).
								Style(s.Padding(2, 5), s.Radius(6), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(bgField))).
								Children(func() {
									ui.Text("All chats").Style(s.FontSize(10), s.TextColor(fgFaint))
								})
						}, nil)
					})
					ui.Show(func() bool { return len(a.chats.Get()) == 0 }, func() {
						ui.Text(func() string {
							if p := a.projectByID(a.projID.Get()); p != nil {
								return "No chats in " + p.title() + " yet"
							}
							return "No chats yet"
						}).Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
					}, func() {
						ui.List(a.chats, func(c *conversation) int { return c.id }, func(c *conversation, _ ui.ListRow) {
							a.convRow(c)
						}).Style(s.Grow(1), s.MinHeight(0))
					})
					ui.Box().Style(s.Height(1), s.Background(fgLine))
					ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Padding(0, 2)).Children(func() {
						a.logoButton()
						ui.Spacer()
						a.iconButton("Settings", gearIcon, a.openSettings)
					})
				})
			})
		}, nil)
	})
}

// projectsView is the list of projects above the chats.
func (a *app) projectsView() {
	ui.Row().Style(s.Padding(2, 4), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text("PROJECTS").Style(s.FontSize(10.5), s.LetterSpacing(0.6), s.TextColor(fgFaint))
		ui.Spacer()
		a.messageButton("Add a project", plusIcon, a.addProject)
	})
	ui.Show(func() bool { return len(a.projects.Get()) == 0 }, func() {
		ui.Text("Add a folder to keep chats together").
			Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
	}, func() {
		ui.List(a.projects, func(p *project) int { return p.id }, func(p *project, _ ui.ListRow) {
			a.projectRow(p)
		}).Style(s.MaxHeight(220), s.MinHeight(0))
	})
}

// projectRow is a project: its folder, its name, and the menu of it.
func (a *app) projectRow(p *project) {
	on := func() bool { return a.projID.Get() == p.id }
	ui.Row().Style(s.Width(s.Fill), s.Radius(9), s.Padding(1, 2), s.Align(s.Center), s.Gap(2),
		s.Background(func() s.Color {
			if on() {
				return bgFieldHover
			}
			return s.Transparent
		})).Children(func() {
		ui.ButtonBase().Label("Open project "+p.title()).Tooltip(p.path).
			OnClick(func() { a.selectProject(p) }).
			Style(s.Grow(1), s.Padding(5, 6), s.Radius(7), s.Gap(8), s.Align(s.Center),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
			Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(func() s.Color {
					if on() {
						return fgAccent
					}
					return fgMuted
				}))
				ui.Column().Style(s.Grow(1), s.Gap(1), s.MinWidth(0)).Children(func() {
					ui.Text(p.name).
						Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
					ui.Text(p.shortPath()).
						Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1))
				})
			})
		a.projectMenu(p)
	})
}

// projectMenu is what a project offers: a chat of its own, its folder, and
// its name.
func (a *app) projectMenu(p *project) {
	ui.ButtonBase().Label("Project options").
		PopoverMenuButton(func(m *ui.Menu) {
			proj := p
			m.Item("New chat").OnClick(func() {
				a.selectProject(proj)
				a.newChat()
			})
			m.Item("Show the folder").OnClick(func() {
				a.selectProject(proj)
				a.showFiles()
			})
			m.Separator()
			m.Item("Rename…").OnClick(func() { a.renameProject(proj) })
			m.Item("Remove").OnClick(func() { a.removeProject(proj) })
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
		Style(s.Width(24), s.Height(24), s.Radius(7), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(dotsIcon).Style(s.FontSize(12), s.TextColor(fgFaint)) })
}

// convRow is a chat in the sidebar.
func (a *app) convRow(c *conversation) {
	active := func() bool { return a.active.Get() == c.id }
	ui.ButtonBase().Label("Open chat").OnClick(func() { a.openConversation(c) }).
		Style(s.Width(s.Fill), s.Padding(6, 8), s.Radius(9), s.Gap(2), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if active() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(c.title).Style(s.FontSize(12.5), s.MaxLines(1),
					s.TextColor(func() s.Color {
						if active() {
							return fgText
						}
						return fgMuted
					}))
				ui.Text(when(c.began)).Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1))
			})
		})
}

// toggleSidebar opens or closes the list of chats.
func (a *app) toggleSidebar() {
	a.sidebar.Update(func(v bool) bool { return !v })
}

// navRail is the strip at the thread”s right edge: a mark per question, and
// the panel of them as the pointer rests on it.
func (a *app) navRail() {
	rail := ui.Box().Style(
		s.Width(func() float32 {
			if a.questionCount() > 0 {
				return 26
			}
			return 0
		}),
		s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
	).Tooltip("Questions in this chat").OnHover(func(in bool) {
		if in {
			a.navEnter()
		} else {
			a.navLeave()
		}
	})
	rail.Children(func() {
		ui.Column().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.For(a.turns, func(t *turn) int { return t.id }, func(t *turn) {
				if !t.mine {
					return
				}
				ui.Box().Style(s.Width(14), s.Height(3), s.Radius(2), s.Background(fgFaint))
			})
		})
	})
	a.navPanel(rail)
}

// navPanel is the list of questions, beside the rail.
func (a *app) navPanel(rail ui.Element) {
	ui.Popover(rail, a.navOpen, func(panel ui.Element) {
		panel.Style(s.Width(300), s.MaxHeight(420), s.Background(bgCard), s.Padding(8), s.Gap(2),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.Radius(14))
		panel.OnHover(func(in bool) {
			if in {
				a.navEnter()
			} else {
				a.navLeave()
			}
		})
		ui.Row().Style(s.Padding(4, 4), s.Align(s.Center)).Children(func() {
			ui.Text("QUESTIONS").Style(s.FontSize(10.5), s.LetterSpacing(0.6), s.TextColor(fgFaint))
			ui.Spacer()
			ui.Text(func() string { return itoa(a.questionCount()) }).Style(s.FontSize(10.5), s.TextColor(fgFaint))
		})
		ui.ScrollView().Style(s.MaxHeight(360)).Children(func() {
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.For(a.turns, func(t *turn) int { return t.id }, func(t *turn) {
					if !t.mine {
						return
					}
					a.navRow(t)
				})
			})
		})
	}, ui.Placement{Side: ui.SideLeft, Align: s.Center, Offset: 8})
}

// navRow is one question of the panel; a click brings it into view.
func (a *app) navRow(t *turn) {
	ui.ButtonBase().Label("Go to the question").OnClick(func() { a.jumpTo(t) }).
		Style(s.Width(s.Fill), s.Padding(6, 8), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Text(t.text).Style(s.FontSize(12), s.MaxLines(2), s.TextColor(fgMuted))
		})
}

// jumpTo scrolls the thread to a question.
func (a *app) jumpTo(t *turn) {
	a.navOpen.Set(false)
	turns := a.turns.Peek()
	for i, x := range turns {
		if x == t {
			if a.list != nil && a.list.Valid() {
				a.pinned = false
				a.list.ScrollTo(i, s.Start)
			}
			return
		}
	}
}

// questionCount is how many questions the chat holds.
func (a *app) questionCount() int {
	n := 0
	for _, t := range a.turns.Get() {
		if t.mine {
			n++
		}
	}
	return n
}

// navEnter keeps the panel open while the pointer is on the rail or the panel.
func (a *app) navEnter() {
	a.navSeq++
	a.navOpen.Set(true)
}

// navLeave closes the panel a moment later, unless the pointer came back.
func (a *app) navLeave() {
	seq := a.navSeq
	time.AfterFunc(220*time.Millisecond, func() {
		a.post(func() {
			if seq == a.navSeq {
				a.navOpen.Set(false)
			}
		})
	})
}

// modelMenu is the model selector beside the composer's Voice button.
func (a *app) modelMenu() {
	ui.ButtonBase().Label("Model").PopoverMenuButton(func(m *ui.Menu) {
		current := a.modelName.Peek()
		names := modelPresets(current)
		for _, name := range names {
			n := name
			m.Item(n).Checked(current == n).OnClick(func() { a.useModel(n) })
		}
		m.Separator()
		m.Item("Other model…").OnClick(a.openSettings)
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Style(s.Padding(4, 7), s.Gap(5), s.Radius(8), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(sparkIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
			ui.Text(func() string { return shortModel(a.modelName.Get()) }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxWidth(130), s.MaxLines(1))
			ui.Icon(chevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
		})
}

// modelPresets are the models the menu offers, the one in use first.
func modelPresets(current string) []string {
	presets := []string{current, "gpt-4.1-mini", "gpt-4.1", "gpt-4o-mini", "deepseek-chat", "qwen-plus"}
	var out []string
	seen := map[string]bool{}
	for _, p := range presets {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func shortModel(name string) string {
	if len(name) > 22 {
		return name[:21] + "…"
	}
	return name
}

// useModel asks another model from now on.
func (a *app) useModel(name string) {
	name = strings.TrimSpace(name)
	if name == "" || name == a.cfg.Model {
		return
	}
	a.cfg.Model = name
	a.modelName.Set(name)
	a.model.reset(a.cfg)
	if err := a.cfg.save(); err != nil {
		a.c.Toast("Could not save the model: " + err.Error())
		return
	}
	a.c.Toast("Model: " + name + " — the context of this chat starts again")
}

// approvalMenu is the selector that says when tools are asked about.
func (a *app) approvalMenu() {
	ui.ButtonBase().Label("Approval").PopoverMenuButton(func(m *ui.Menu) {
		current := approvalMode(a.approval.Peek())
		for _, p := range approvalModes {
			item := p
			m.Item(approvalTitle(item.mode)).Subtitle(item.hint).
				Radio(current == item.mode).
				OnClick(func() { a.useApproval(item.mode) })
		}
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Style(s.Padding(4, 7), s.Gap(5), s.Radius(8), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(shieldIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if approvalMode(a.approval.Get()) == approveAuto {
					return fgMuted
				}
				return fgAccent
			}))
			ui.Text(func() string { return approvalTitle(approvalMode(a.approval.Get())) }).
				Style(s.FontSize(12), s.TextColor(fgMuted))
			ui.Icon(chevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
		})
}

// useApproval sets when yy asks before it runs a tool.
func (a *app) useApproval(m approvalMode) {
	a.approval.Set(int(m))
	a.cfg.Approval = approvalName(m)
	if err := a.cfg.save(); err != nil {
		a.c.Toast("Could not save the approval rule: " + err.Error())
	}
}

// approvalDialog asks the user about a tool call.
func (a *app) approvalDialog() {
	ui.Dialog(a.askOpen, func(panel ui.Element) {
		panel.Style(s.Width(430), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text("Allow this tool call?").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string { return a.askName.Get() }).
			Style(s.FontSize(12.5), s.Font("monospace"), s.TextColor(fgAccent))
		ui.Text(func() string { return a.askDetail.Get() }).
			Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(4))
		ui.Text("yy waits for your answer before it runs the tool.").
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button("Deny").OnClick(func() { a.askAnswer(false) })
			ui.PrimaryButton("Allow").OnClick(func() { a.askAnswer(true) })
		})
	})
}

// askApproval asks the user about a tool call, and waits for the answer. It is
// called from the tool's goroutine.
func (a *app) askApproval(name, detail string) bool {
	if a.c == nil {
		return false
	}
	reply := make(chan bool, 1)
	a.post(func() {
		if a.askReply != nil {
			// One at a time: a second call waits for the next asking.
			reply <- false
			return
		}
		a.askName.Set(name)
		a.askDetail.Set(detail)
		a.askReply = reply
		a.askOpen.Set(true)
	})
	select {
	case ok := <-reply:
		return ok
	case <-time.After(10 * time.Minute):
		return false
	}
}

// askAnswer closes the dialog with the user's answer.
func (a *app) askAnswer(ok bool) {
	r := a.askReply
	a.askReply = nil
	a.askOpen.Set(false)
	if r != nil {
		r <- ok
	}
}

// approvalFor says whether a tool may run: approving itself, or asking the
// user as the mode says.
func (a *app) approvalFor(name, detail string, reachesNetwork bool) bool {
	switch approvalMode(a.approval.Peek()) {
	case approveAlways:
		return a.askApproval(name, detail)
	case approveNetwork:
		if reachesNetwork {
			return a.askApproval(name, detail)
		}
	}
	return true
}
