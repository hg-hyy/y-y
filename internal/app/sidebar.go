package app

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// approvalTimeout is how long an approval dialog waits for an answer before
// it expires and the tool call is refused. It is a variable so tests can
// shorten the wait.
var approvalTimeout = 10 * time.Minute

// approvalModes are what the approval menu offers, in its order.
var approvalModes = approval.Modes

// sidebarView is the list of chats on the left. The split around it owns
// its width and its opening and closing, so this pane only fills what it is
// given: a header, the list that takes the room, and a foot pinned to the
// bottom below its own line.
func (a *app) sidebarView() {
	// The line between the list and the thread rides on this column, which
	// a closed sidebar does not make at all.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0),
		s.Background(bgSidebar), s.BorderWidth(0, 1, 0, 0), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
			s.PaddingLeft(16)).DragWindow().Children(func() {
			a.iconButton(tr("Hide chats", "隐藏聊天"), panelIcon, a.toggleSidebar)
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(10), s.Gap(10)).Children(func() {
			ui.ButtonBase().Label(tr("New chat", "新聊天")).OnClick(a.newChat).
				Style(s.Width(s.Fill), s.Height(32), s.Gap(7), s.Radius(10), s.Padding(0, 9),
					s.Background(bgField), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(bgFieldHover))).
				Children(func() {
					ui.Icon(plusIcon).Style(s.FontSize(14), s.TextColor(fgMuted))
					ui.Text(tr("New chat", "新聊天")).Style(s.FontSize(13), s.TextColor(fgMuted))
				})
			a.projectsView()
			a.chatsView()
		})
		// The mark sits in its own area at the foot, below the list, so a
		// longer list can never push it out of place. A click on it opens
		// the settings.
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Padding(0, 10)).Children(func() {
			a.logoButton()
		})
	})
}

// sectionHeader is a clickable group title. Clicking folds the group; the
// chevron turns to say which way the fold will go next.
func (a *app) sectionHeader(label string, open *ui.Signal[bool], trailing func()) {
	ui.ButtonBase().Label(tr("Toggle ", "切换 ")+label).OnClick(func() { open.Update(func(v bool) bool { return !v }) }).
		Style(s.Width(s.Fill), s.Height(32), s.Radius(10), s.Padding(0, 9), s.Align(s.Center), s.Gap(5),
			s.Background(bgField), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if open.Get() {
					return chevronDownIcon
				}
				return chevronRightIcon
			}).Style(s.FontSize(11), s.TextColor(fgFaint))
			ui.Text(label).Style(s.FontSize(10.5), s.LetterSpacing(0.6), s.TextColor(fgFaint))
			ui.Spacer()
			if trailing != nil {
				trailing()
			}
		})
}

// groupBody is the shared body of every sidebar group: a list that fills the
// room it is given and scrolls on its own. Both groups use it, so PROJECTS
// and CHATS end up the same height and scroll independently.
func groupBody(body func()) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(body)
	})
}

// projectsView is the list of projects above the chats. It scrolls on its
// own, separate from the CHATS group.
func (a *app) projectsView() {
	a.sectionHeader(tr("PROJECTS", "项目"), a.projectsOpen, func() {
		a.messageButton(tr("Add a project", "添加项目"), plusIcon, a.addProject)
	})
	ui.Show(a.projectsOpen, func() {
		groupBody(func() {
			ui.Show(func() bool { return len(a.projects.Get()) == 0 }, func() {
				ui.Text(tr("Add a folder to keep chats together", "添加一个文件夹来归拢聊天")).
					Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
			}, func() {
				ui.List(a.projects, func(p *project) int { return p.id }, func(p *project, _ ui.ListRow) {
					a.projectGroup(p)
				}).Style(s.MinHeight(0), s.Gap(6))
			})
		})
	}, nil)
}

// chatsView is the CHATS group: the chats outside any project, pinned first
// and then the most recently active. It folds from its own title and takes
// the same share of the sidebar as the projects group.
func (a *app) chatsView() {
	a.sectionHeader(tr("CHATS", "聊天"), a.chatsOpen, func() {
		ui.Show(func() bool { return a.projID.Get() != 0 }, func() {
			ui.ButtonBase().Label(tr("All chats", "全部聊天")).
				Tooltip(tr("Leave the project — new chats go outside it", "离开项目——新聊天将不在项目内")).
				OnClick(a.clearProject).
				Style(s.Padding(2, 5), s.Radius(6), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(bgField))).
				Children(func() {
					ui.Text(tr("All chats", "全部聊天")).Style(s.FontSize(10), s.TextColor(fgFaint))
				})
		}, nil)
	})
	ui.Show(a.chatsOpen, func() {
		groupBody(func() {
			ui.Show(func() bool { return len(a.chats.Get()) == 0 }, func() {
				ui.Text(tr("No chats outside a project yet", "项目外还没有聊天")).
					Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
			}, func() {
				ui.List(a.chats, func(c *conversation) int { return c.id }, func(c *conversation, _ ui.ListRow) {
					a.convRow(c)
				}).Style(s.MinHeight(0), s.Gap(8))
			})
		})
	}, nil)
}

// projectGroup is a project and the chats kept in it: the row stays first,
// its chats sit indented below it, so a new chat lands under its project.
func (a *app) projectGroup(p *project) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		a.projectRow(p)
		ui.Show(p.open, func() {
			ui.Column().Style(s.PaddingLeft(26), s.Gap(6)).Children(func() {
				ui.Show(func() bool { return len(a.chatsIn(p.id)) == 0 }, func() {
					ui.Text(tr("No chats yet", "还没有聊天")).
						Style(s.FontSize(10), s.TextColor(fgFaint), s.Padding(4, 6), s.MaxLines(1))
				}, func() {
					ui.For(func() []*conversation { return a.chatsIn(p.id) },
						func(c *conversation) int { return c.id },
						func(c *conversation) { a.convRow(c) })
				})
			})
		}, nil)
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
		ui.ButtonBase().Label(tr("Open project ", "打开项目 ")+p.title()).Tooltip(p.path).
			OnClick(func() {
				a.selectProject(p)
				p.open.Update(func(v bool) bool { return !v })
			}).
			Style(s.Grow(1), s.Padding(5, 6), s.Radius(7), s.Gap(8), s.Align(s.Center),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if p.open.Get() {
						return chevronDownIcon
					}
					return chevronRightIcon
				}).Style(s.FontSize(11), s.TextColor(fgFaint))
				ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(func() s.Color {
					if on() {
						return fgAccent
					}
					return fgMuted
				}))
				ui.Text(p.name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5),
					s.TextColor(fgText), s.MaxLines(1))
			})
		a.projectMenu(p)
	})
}

// projectMenu is what a project offers: a chat of its own, its folder, and
// its name.
func (a *app) projectMenu(p *project) {
	ui.ButtonBase().Label(tr("Project options", "项目选项")).
		PopoverMenuButton(func(m *ui.Menu) {
			proj := p
			m.Item(tr("New chat", "新聊天")).OnClick(func() {
				a.selectProject(proj)
				a.newChat()
			})
			m.Item(tr("Show the folder", "显示文件夹")).OnClick(func() {
				a.selectProject(proj)
				a.showFiles()
			})
			m.Separator()
			m.Item(tr("Rename…", "重命名…")).OnClick(func() { a.renameProject(proj) })
			m.Item(tr("Remove", "移除")).OnClick(func() { a.removeProject(proj) })
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
		Style(s.Width(24), s.Height(24), s.Radius(7), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(dotsIcon).Style(s.FontSize(12), s.TextColor(fgFaint)) })
}

// convRow is a chat in the sidebar: one line, the time on its right, and a
// menu of the chat's own that the pointer brings up there.
func (a *app) convRow(c *conversation) {
	open := func() { a.openConversation(c) }
	active := func() bool { return a.active.Get() == c.id }
	hovered := ui.NewSignal(false)
	menuOpen := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill), s.Padding(3, 4), s.Radius(9), s.Gap(2), s.Align(s.Center),
		s.Background(func() s.Color {
			if active() {
				return bgFieldHover
			}
			return s.Transparent
		}),
		s.Hover(s.Background(bgField))).
		OnHover(func(in bool) { hovered.Set(in) }).
		Children(func() {
			ui.ButtonBase().Label(tr("Open chat", "打开聊天")).OnClick(open).
				Style(s.Grow(1), s.MinWidth(0), s.Padding(5, 5), s.Radius(7), s.Gap(6),
					s.Align(s.Center), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Icon(docIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
						if active() {
							return fgAccent
						}
						return fgFaint
					}))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(func() string { return convTitle(c.title.Get()) }).Style(s.FontSize(12.5), s.MaxLines(1), s.Grow(1), s.MinWidth(0),
							s.TextColor(func() s.Color {
								if active() {
									return fgText
								}
								return fgMuted
							}))
						// The meter line stays on hover: hiding it shrank the row
						// and made the list jump under the pointer. Only the time
						// at the right gives way to the menu button.
						ui.Show(func() bool { return a.convMeter(c) != "" }, func() {
							ui.Text(func() string { return a.convMeter(c) }).
								Style(s.FontSize(9.5), s.TextColor(fgFaint), s.MaxLines(1))
						}, nil)
					})
				})
			ui.Show(func() bool { return !hovered.Get() && !menuOpen.Get() }, func() {
				ui.Text(when(c.began)).Style(s.FontSize(10), s.TextColor(fgFaint), s.MaxLines(1), s.Padding(0, 5))
			})
			ui.Show(func() bool { return hovered.Get() || menuOpen.Get() }, func() { a.convMenu(c, menuOpen) })
		})
}

// convMenu is the menu of one chat: its name, its place in the list, and
// taking it away.
func (a *app) convMenu(c *conversation, open *ui.Signal[bool]) {
	ui.ButtonBase().Label(tr("Chat options", "聊天选项")).Tooltip(tr("Chat options", "聊天选项")).
		PopoverMenuButton(func(m *ui.Menu) {
			m.Item(tr("Rename…", "重命名…")).OnClick(func() { a.renameConversation(c) })
			m.Item(tr("Pin to top", "置顶")).Checked(c.pinned).OnClick(func() { a.pinConversation(c) })
			m.Separator()
			m.Item(tr("Delete", "删除")).Danger().OnClick(func() { a.deleteConversation(c) })
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}, Open: open}).
		Style(s.Width(22), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() { ui.Icon(dotsIcon).Style(s.FontSize(12), s.TextColor(fgMuted)) })
}

// toggleSidebar opens or closes the list of chats.
func (a *app) toggleSidebar() {
	a.sidebar.Update(func(v bool) bool { return !v })
}

// The marks of the question rail: a slim dash for each question, longer and
// in the accent while its row is hovered in the panel.
const (
	navMarkW    float32 = 14
	navMarkHotW float32 = 24
	navMarkH    float32 = 2
	navMarkGap  float32 = 6
)

// navRail is the strip at the thread's right edge: a mark per question, and
// the panel of them as the pointer rests on it. It floats out of the flow so
// the thread keeps the full room and stays lined up with the composer.
func (a *app) navRail() {
	rail := ui.Box().Style(
		s.Position(s.Absolute), s.Right(0),
		s.Width(func() float32 {
			if a.questionCount() > 0 {
				return 26
			}
			return 0
		}),
		s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
	).Tooltip(tr("Questions in this chat", "本聊天的问题")).OnHover(func(in bool) {
		if in {
			a.navEnter()
		} else {
			a.navLeave()
		}
	})
	rail.Children(func() {
		ui.Column().Style(s.Gap(navMarkGap), s.Align(s.Center)).Children(func() {
			ui.For(a.turns, func(t *turn) int { return t.id }, func(t *turn) {
				if !t.mine {
					return
				}
				hot := func() bool { return a.navHover.Get() == t.id }
				ui.Box().Style(
					s.Width(func() float32 {
						if hot() {
							return navMarkHotW
						}
						return navMarkW
					}),
					s.Height(navMarkH), s.Radius(1),
					s.Background(func() s.Color {
						if hot() {
							return fgAccent
						}
						return fgFaint
					}),
				).OnHover(func(in bool) {
					if in {
						a.navHover.Set(t.id)
					} else if a.navHover.Peek() == t.id {
						a.navHover.Set(0)
					}
				})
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
			ui.Text(tr("QUESTIONS", "问题")).Style(s.FontSize(10.5), s.LetterSpacing(0.6), s.TextColor(fgFaint))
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

// navRow is one question of the panel; a click brings it into view. Its
// highlight follows navHover, so the matching mark on the rail lights up
// with it and the other way around.
func (a *app) navRow(t *turn) {
	ui.ButtonBase().Label(tr("Go to the question", "跳到该问题")).OnClick(func() { a.jumpTo(t) }).
		Style(s.Width(s.Fill), s.Padding(6, 8), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if a.navHover.Get() == t.id {
					return bgField
				}
				return s.Transparent
			})).
		OnHover(func(in bool) {
			if in {
				a.navHover.Set(t.id)
			} else if a.navHover.Peek() == t.id {
				a.navHover.Set(0)
			}
		}).
		Children(func() {
			ui.Text(t.text).Style(s.FontSize(12), s.MaxLines(2), s.TextColor(fgMuted))
		})
}

// jumpTo scrolls the thread to a question.
func (a *app) jumpTo(t *turn) {
	a.navOpen.Set(false)
	a.navHover.Set(0)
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
				a.navHover.Set(0)
			}
		})
	})
}

// modelMenu is the model selector beside the composer's Voice button.
func (a *app) modelMenu() {
	ui.ButtonBase().Label(tr("Model", "模型")).PopoverMenuButton(func(m *ui.Menu) {
		current := a.modelName.Peek()
		names := modelPresets(current)
		for _, name := range names {
			n := name
			m.Item(n).Checked(current == n).OnClick(func() { a.useModel(n) })
		}
		m.Separator()
		m.Item(tr("Other model…", "其他模型…")).OnClick(func() { a.openSettingsOn(settingsModelTab) })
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

// useModel asks another model from now on. It reports whether the model
// changed.
func (a *app) useModel(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || name == a.cfg.Model {
		return false
	}
	a.cfg.Model = name
	a.modelName.Set(name)
	a.model.reset(a.cfg)
	if err := a.cfg.save(); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		}
		return true
	}
	if a.c != nil {
		a.c.Toast(tr("Model: ", "模型：") + name + tr(" — the context of this chat starts again", " — 本聊天的上下文将重新开始"))
	}
	return true
}

// approvalMenu is the selector that says when tools are asked about.
func (a *app) approvalMenu() {
	ui.ButtonBase().Label(tr("Approval", "审批")).PopoverMenuButton(func(m *ui.Menu) {
		current := a.mode()
		for _, p := range approvalModes {
			item := p
			m.Item(modeTitle(item)).Subtitle(modeHint(item)).
				Radio(current == item).
				OnClick(func() { a.useApproval(item) })
		}
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.Start}}).Style(s.Padding(4, 7), s.Gap(5), s.Radius(8), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(shieldIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if a.modeShown() == approval.Auto {
					return fgMuted
				}
				return fgAccent
			}))
			ui.Text(func() string { return modeTitle(a.modeShown()) }).
				Style(s.FontSize(12), s.TextColor(fgMuted))
			ui.Icon(chevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
		})
}

// useApproval sets when yy asks before it runs a tool. Unsafe is a session
// switch: it never reaches the config file.
func (a *app) useApproval(m approval.Mode) {
	if m == approval.Unsafe {
		a.setUnsafe(true)
		return
	}
	a.baseMode = m
	a.approval.Set(int(m))
	a.cfg.Approval = m.String()
	a.model.rebuild()
	if err := a.cfg.save(); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the approval rule: ", "无法保存审批规则：") + err.Error())
		}
	}
}

// setUnsafe turns the session-only unsafe mode on or off. It changes the
// running agent and rebuilds it, but never writes the config file.
func (a *app) setUnsafe(on bool) {
	if on {
		a.approval.Set(int(approval.Unsafe))
	} else {
		a.approval.Set(int(a.baseMode))
	}
	a.model.rebuild()
	if a.win != nil {
		a.win.SetTitle(a.windowTitle())
	}
}

// windowTitle is the window's title: marked while unsafe mode is on.
func (a *app) windowTitle() string {
	if a.unsafeOn() {
		return tr("yy — UNSAFE", "yy — 无限制")
	}
	return "yy"
}

// toolRemembered reports whether the person chose to stop asking about a
// tool for this session.
func (a *app) toolRemembered(name string) bool {
	if !approval.Rememberable(name) {
		return false
	}
	return a.remembered != nil && a.remembered[name]
}

// mode is when yy asks before it runs a tool right now.
func (a *app) mode() approval.Mode {
	return approval.Mode(a.approval.Peek())
}

// modeShown is mode inside the view: it subscribes the view to changes of
// the approval mode, so the marks that depend on it follow a switch.
func (a *app) modeShown() approval.Mode {
	if a.approval == nil {
		return approval.Auto
	}
	return approval.Mode(a.approval.Get())
}

// approvalDialog asks the user about a tool call.
func (a *app) approvalDialog() {
	ui.Dialog(a.askOpen, func(panel ui.Element) {
		panel.Style(s.Width(430), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Allow this tool call?", "允许这次工具调用？")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string { return a.askName.Get() }).
			Style(s.FontSize(12.5), s.Font("monospace"), s.TextColor(fgAccent))
		ui.Text(func() string { return a.askDetail.Get() }).
			Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(4))
		ui.Text(func() string { return tr("Mode: ", "模式：") + modeTitleName(a.askMode.Get()) }).
			Style(s.FontSize(11.5), s.TextColor(fgMuted))
		// Tools that are never remembered for the session (MCP, skill
		// scripts, browser_eval, the installers and ssh_file) do not offer
		// the box at all, so the dialog never promises what it cannot do.
		ui.Show(func() bool { return a.askRememberable.Get() }, func() {
			ui.Checkbox(a.askRemember, tr("Remember this tool for this session", "本会话记住此工具"))
		})
		ui.Text(tr("yy waits for your answer before it runs the tool.", "yy 会等你回答后再运行该工具。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Deny", "拒绝")).OnClick(func() { a.askAnswer(approval.AnswerDeny) })
			ui.PrimaryButton(tr("Allow", "允许")).OnClick(func() { a.askAnswer(approval.AnswerAllow) })
		})
	})
}

// askApproval shows the approval dialog for a call and waits for the answer.
// It is called from the agent's goroutine.
func (a *app) askApproval(ctx context.Context, call approval.Call) approval.Answer {
	if a.c == nil {
		return approval.AnswerDeny
	}
	reply := make(chan approval.Answer, 1)
	a.post(func() {
		if a.askReply != nil {
			// One at a time: a second call is denied rather than queued.
			reply <- approval.AnswerDeny
			return
		}
		a.askName.Set(call.Label())
		a.askDetail.Set(call.Detail())
		a.askMode.Set(a.mode().Title())
		a.askRemember.Set(false)
		a.askRememberable.Set(approval.Rememberable(call.Name))
		a.askTool = call.Name
		a.markDialogCall(call.CallID)
		a.askReply = reply
		a.askOpen.Set(true)
		// The dialog is in the window; a notification tells the person when
		// the window is out of sight.
		a.notifyApproval(call)
	})
	closeDialog := func() {
		a.post(func() {
			if a.askReply == reply {
				a.askReply = nil
				a.askOpen.Set(false)
			}
		})
	}
	select {
	case answer := <-reply:
		return answer
	case <-ctx.Done():
		// The run was stopped: close the dialog and refuse the call.
		closeDialog()
		a.recordUnanswered(call, approvalDecisionCancelled)
		return approval.AnswerCancel
	case <-time.After(approvalTimeout):
		closeDialog()
		a.recordUnanswered(call, approvalDecisionExpired)
		return approval.AnswerExpire
	}
}

// recordUnanswered writes the record of a call the dialog never answered,
// in the window, once the dialog has closed.
func (a *app) recordUnanswered(call approval.Call, decision string) {
	a.post(func() {
		a.clearDialogCall()
		a.recordApproval(approvalRecord{
			Time:     time.Now(),
			Tool:     call.Name,
			Label:    call.Label(),
			Mode:     a.mode().Title(),
			Decision: decision,
		})
	})
}

// askAnswer closes the dialog with the user's answer. Allowing with the
// remember box checked stops yy from asking about that tool for the rest of
// the session.
func (a *app) askAnswer(answer approval.Answer) {
	r := a.askReply
	name := a.askTool
	// Dynamic execution tools (MCP, skill scripts, browser_eval, installers)
	// always ask: remembering one would turn a single approval into standing
	// permission for arbitrary later code.
	remember := answer == approval.AnswerAllow && a.askRemember.Peek() && approval.Rememberable(name)
	label := a.askName.Peek()
	mode := a.askMode.Peek()
	a.askReply = nil
	a.askTool = ""
	a.askRemember.Set(false)
	a.askOpen.Set(false)
	if answer != approval.AnswerAllow {
		a.clearDialogCall()
	}
	if remember && name != "" {
		if a.remembered == nil {
			a.remembered = map[string]bool{}
		}
		a.remembered[name] = true
	}
	decision := approvalDecisionDenied
	if answer == approval.AnswerAllow {
		decision = approvalDecisionAllowed
	}
	a.recordApproval(approvalRecord{
		Time:       time.Now(),
		Tool:       name,
		Label:      label,
		Mode:       mode,
		Decision:   decision,
		Remembered: remember,
	})
	if r != nil {
		r <- answer
	}
}
