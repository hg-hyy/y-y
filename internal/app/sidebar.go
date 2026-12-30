package app

import (
	"strings"
	"time"
	"yy/internal/ui/kit"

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

// sidebarRowsSig says whether the sidebar's chat and project rows mount:
// false for the first frame, true from the next one.
func (a *app) sidebarRowsSig() *ui.Signal[bool] {
	if a.sidebarRows == nil {
		a.sidebarRows = ui.NewSignal(false)
	}
	return a.sidebarRows
}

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
			a.iconButton(tr("Hide chats", "隐藏聊天"), kit.SidebarIcon, a.toggleSidebar)
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(10), s.Gap(10)).Children(func() {
			ui.ButtonBase().Label(tr("New chat", "新聊天")).
				Tooltip(func() string { return a.newChatTip() }).OnClick(a.newChat).
				Style(s.Width(s.Fill), s.Height(32), s.Gap(7), s.Radius(10), s.Padding(0, 9),
					s.Background(bgField), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(bgFieldHover))).
				Children(func() {
					ui.Icon(kit.AddIcon).Style(s.FontSize(14), s.TextColor(fgMuted))
					ui.Text(tr("New chat", "新聊天")).Style(s.FontSize(13), s.TextColor(fgMuted))
				})
			a.chatFilterBox()
			a.sidebarSearchResults()
			ui.Show(func() bool {
				return a.filteringChats() && !a.anyChatMatch() && !a.sidebarSearchHasHits()
			}, func() {
				ui.Text(tr("No chats match", "没有匹配的聊天")).
					Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
			}, nil)
			a.chatsView()
			a.projectsView()
		})
		// The mark sits in its own area at the foot, below the list, so a
		// longer list can never push it out of place. A click on it opens
		// the settings.
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Padding(0, 10)).Children(func() {
			a.logoButton()
			ui.Spacer()
			a.iconButton(tr("Scheduled tasks", "定时任务"), kit.ClockIcon, a.openSchedulesPage)
			a.iconButton(tr("Library", "资料库"), kit.FileIcon, a.openLibraryPage)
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
					return kit.ChevronDownIcon
				}
				return kit.ChevronRightIcon
			}).Style(s.FontSize(11), s.TextColor(fgFaint))
			ui.Text(label).Style(s.FontSize(10.5), s.LetterSpacing(0.6), s.TextColor(fgFaint))
			ui.Spacer()
			if trailing != nil {
				trailing()
			}
		})
}

// groupBody is the shared body of every sidebar group: a list that fills the
// room it is given and scrolls on its own. Both groups use it, so CHATS and
// PROJECTS end up the same height and scroll independently. The right
// padding keeps the rows clear of the scroll bar, which paints over the
// right edge of its view.
func groupBody(body func()) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.PaddingRight(12)).Children(body)
	})
}

// projectsView is the list of projects below the chats. It scrolls on its
// own, separate from the CHATS group.
func (a *app) projectsView() {
	a.sectionHeader(tr("PROJECTS", "项目"), a.projectsOpen, func() {
		a.messageButton(tr("Add a project", "添加项目"), kit.AddIcon, a.addProject)
	})
	ui.Show(a.projectsOpen, func() {
		groupBody(func() {
			ui.Show(a.sidebarRowsSig(), func() {
				ui.Show(func() bool { return len(a.projects.Get()) == 0 }, func() {
					ui.Text(tr("Add a folder to keep chats together", "添加一个文件夹来归拢聊天")).
						Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
				}, func() {
					ui.List(func() []*project { return a.visibleProjects(a.projects.Get()) }, func(p *project) int { return p.id }, func(p *project, _ ui.ListRow) {
						a.projectGroup(p)
					}).RowLabel(func(p *project) string { return p.title() }).Style(s.MinHeight(0), s.Gap(2))
				})
			}, nil)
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
			ui.Show(a.sidebarRowsSig(), func() {
				ui.Show(func() bool { return !a.filteringChats() && len(a.chats.Get()) == 0 }, func() {
					ui.Text(tr("No chats outside a project yet", "项目外还没有聊天")).
						Style(s.FontSize(10.5), s.TextColor(fgFaint), s.Padding(2, 6), s.MaxLines(2))
				}, func() {
					ui.List(func() []*conversation { return a.visibleChats(a.chats.Get()) }, func(c *conversation) int { return c.id }, func(c *conversation, _ ui.ListRow) {
						a.convRow(c)
					}).RowLabel(func(c *conversation) string { return convTitle(c.title.Get()) }).Style(s.MinHeight(0), s.Gap(2))
				})
			}, nil)
		})
	}, nil)
}

// projectGroup is a project and the chats kept in it: the row stays first,
// its chats sit indented below it, so a new chat lands under its project.
func (a *app) projectGroup(p *project) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		a.projectRow(p)
		ui.Show(func() bool { return p.open.Get() || a.filteringChats() }, func() {
			ui.Column().Style(s.PaddingLeft(26), s.Gap(2)).Children(func() {
				ui.Show(func() bool { return !a.projectHasVisibleChats(p.id) }, func() {
					ui.Text(tr("No chats yet", "还没有聊天")).
						Style(s.FontSize(10), s.TextColor(fgFaint), s.Padding(4, 6), s.MaxLines(1))
				}, func() {
					ui.For(func() []*conversation { return a.visibleProjectChats(p.id) },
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
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if p.open.Get() {
						return kit.ChevronDownIcon
					}
					return kit.ChevronRightIcon
				}).Style(s.FontSize(11), s.TextColor(fgFaint))
				ui.Icon(kit.FolderIcon).Style(s.FontSize(14), s.TextColor(func() s.Color {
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
		Children(func() { ui.Icon(kit.MoreIcon).Style(s.FontSize(12), s.TextColor(fgFaint)) })
}

// convRow is a chat in the sidebar: one line, the time on its right, and a
// menu of the chat's own that the pointer brings up there.
func (a *app) convRow(c *conversation) {
	open := func() { a.openConversation(c) }
	active := func() bool { return a.active.Get() == c.id }
	hovered := ui.NewSignal(false)
	menuOpen := ui.NewSignal(false)
	row := ui.Row()
	row.Style(s.Width(s.Fill), s.Padding(2, 3), s.Radius(9), s.Gap(2), s.Align(s.Center),
		s.Background(func() s.Color {
			if active() {
				return bgFieldHover
			}
			return s.Transparent
		}),
		s.Hover(s.Background(bgFieldHover))).
		OnHover(func(in bool) { hovered.Set(in) }).
		Children(func() {
			ui.ButtonBase().Label(tr("Open chat", "打开聊天")).OnClick(open).
				Style(s.Grow(1), s.MinWidth(0), s.Padding(4, 5), s.Radius(7), s.Gap(6),
					s.Align(s.Center), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Show(func() bool { return c.isRunning() }, func() {
						ui.Spinner().Label(tr("Running", "正在运行")).
							Style(s.FontSize(13), s.TextColor(fgAccent))
					}, func() {
						ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
							if active() {
								return fgAccent
							}
							return fgFaint
						}))
					})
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
					// A finished task carries a check mark; while a turn runs
					// the spinner on the left stands for it instead.
					ui.Show(func() bool {
						return c.finished != nil && c.finished.Get() && !c.isRunning()
					}, func() {
						ui.Icon(kit.DoneIcon).Label(tr("Done", "已完成")).
							Style(s.FontSize(11), s.TextColor(fgStepAdd))
					}, nil)
					// The time sits inside the pressable area, so a press on
					// it opens the chat too instead of landing on dead space.
					ui.Show(func() bool { return !hovered.Get() && !menuOpen.Get() }, func() {
						ui.Text(when(c.began)).Style(s.FontSize(10), s.TextColor(fgFaint), s.MaxLines(1))
					})
				})
			ui.Show(func() bool { return hovered.Get() || menuOpen.Get() }, func() { a.convMenu(c, menuOpen) })
		})
	// A chat located by an opened search result is scrolled into view, so
	// the list shows which chat the result belongs to even when the box
	// still filters titles on the query.
	ui.Effect(func() {
		if a.sideSearchUI().located.Get() == c.id && row.Valid() {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		}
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
			m.Item(tr("Open working folder", "打开工作目录")).OnClick(func() { a.openFolderExternally(a.workDir(c)) })
			m.Item(tr("Copy folder path", "复制路径")).OnClick(func() { a.copyChatWorkspace(c) })
			m.Separator()
			m.Item(tr("Delete", "删除")).Danger().OnClick(func() { a.deleteConversation(c) })
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}, Open: open}).
		Style(s.Width(22), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() { ui.Icon(kit.MoreIcon).Style(s.FontSize(12), s.TextColor(fgMuted)) })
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
	// navRailW is the width of the rail the marks sit in.
	navRailW float32 = 26
	// navRailInset keeps the rail clear of the thread's scroll bar track
	// (thumb width 6 + 6 at the window's right edge).
	navRailInset float32 = 14
)

// navRail is the strip beside the thread's right edge: a mark per question,
// and the panel of them as the pointer rests on it. It floats out of the flow
// so the thread keeps the full room and stays lined up with the composer;
// it sits left of the scroll bar's track (12 DIP at the edge), so the bar
// never covers the marks. Only the middle band around the marks takes the
// pointer.
func (a *app) navRail() {
	half := float32(48)
	if h := float32(a.questionCount()*8+22) / 2; h > half {
		half = h
	}
	rail := ui.Box().Style(
		s.Position(s.Absolute), s.Right(navRailInset),
		s.Width(func() float32 {
			if a.questionCount() > 0 {
				return navRailW
			}
			return 0
		}),
		s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
	).HitTest(func(_ float32, y float32, r ui.Rect) bool { return y >= r.Y+r.H/2-half && y <= r.Y+r.H/2+half }).Tooltip(tr("Questions in this chat", "本聊天的问题")).OnHover(func(in bool) {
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

// modelMenu is the model selector beside the composer's Voice button:
// every configured model is listed, the active one checked, and clicking
// another switches to it.
func (a *app) modelMenu() {
	ui.ButtonBase().Label(tr("Model", "模型")).PopoverMenuButton(func(m *ui.Menu) {
		current := a.chatModelID(a.cur)
		for _, e := range a.cfg.Models {
			entry := e
			m.Item(entry.displayName()).Checked(entry.ID == current).OnClick(func() { a.useModelID(entry.ID) })
		}
		m.Separator()
		m.Item(tr("Other model…", "其他模型…")).OnClick(func() { a.openSettingsOn(settingsModelTab) })
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Style(s.Padding(4, 7), s.Gap(5), s.Radius(8), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(kit.AssistantIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
			ui.Text(func() string { return shortModel(a.modelName.Get()) }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxWidth(func() float32 {
					if a.composerCompact() {
						return 84
					}
					return 130
				}), s.MaxLines(1))
			ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
		})
}

func shortModel(name string) string {
	if len(name) > 22 {
		return name[:21] + "…"
	}
	return name
}

// useModel asks another model from now on for the chat on show: a
// configured entry by its ID or display name, or else a new model name on
// the chat's endpoint. While a run is in flight the switch waits for the
// next turn, so the streaming turn and the approvals it already bound stay
// on the old model. Other chats keep the models they picked. It reports
// whether the model changed or the switch was queued.
func (a *app) useModel(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || a.cur == nil {
		return false
	}
	if a.busy.Peek() {
		if !a.canSwitchModel(name) {
			return false
		}
		a.queueModelSwitch(a.cur, name)
		return true
	}
	return a.switchToModel(name)
}

// canSwitchModel reports whether name names a model yy can switch the chat
// on show to: a configured entry other than the chat's own, or a new model
// name on the chat's endpoint that is not the one in use already.
func (a *app) canSwitchModel(name string) bool {
	cfg := a.cfgCopy()
	cur := a.chatConfig(a.cur)
	for _, e := range cfg.Models {
		if e.ID == name || strings.EqualFold(e.displayName(), name) {
			return a.chatModelID(a.cur) != e.ID
		}
	}
	return name != cur.Model && name != cur.modelLabel() && cfg.activeIndex() >= 0
}

// switchToModel switches the chat on show to a configured entry or a new
// model name at once.
func (a *app) switchToModel(name string) bool {
	return a.switchChatToModel(a.cur, name)
}

// useModelID switches the chat on show to the configured model entry with
// the given ID, waiting for the next turn while a run is in flight. It
// reports whether the model changed or the switch was queued.
func (a *app) useModelID(id string) bool {
	if a.cur == nil {
		return false
	}
	if a.busy.Peek() {
		if a.chatModelID(a.cur) == id || a.cfgCopy().modelIndex(id) < 0 {
			return false
		}
		a.queueModelSwitch(a.cur, id)
		return true
	}
	return a.switchToModelID(id)
}

// switchToModelID switches the chat on show to the configured model entry
// with the given ID at once. It reports whether the chat's model changed.
func (a *app) switchToModelID(id string) bool {
	return a.switchChatToModelID(a.cur, id)
}

// switchModel makes next the config in use for the chat on show: the next
// run talks to the new endpoint with its key, the context meter follows
// its window, and the config is saved. It reports whether the model changed.
func (a *app) switchModel(next config, label string) bool {
	return a.switchChatModel(a.cur, next, label)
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
			ui.Icon(kit.SecurityIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if a.modeShown() == approval.Auto {
					return fgMuted
				}
				return fgAccent
			}))
			ui.Text(func() string { return modeTitle(a.modeShown()) }).
				Style(s.FontSize(12), s.TextColor(fgMuted))
			ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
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
	a.syncAskMode()
	a.cfgMu.Lock()
	a.cfg.Approval = m.String()
	a.cfgMu.Unlock()
	a.rebuildChatModels()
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
	a.syncAskMode()
	a.rebuildChatModels()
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

// toolRemembered reports whether the person chose to stop asking about calls
// like this one for the session. The key is call-level (see RememberKey): a
// bash command prefix, one file path or one host.
func (a *app) toolRemembered(name, argsJSON string) bool {
	key := approval.RememberKey(name, argsJSON)
	if key == "" {
		return false
	}
	a.rememberedMu.RLock()
	defer a.rememberedMu.RUnlock()
	return a.remembered != nil && a.remembered[key]
}

// rememberCall stores one call-level key for the rest of the session.
func (a *app) rememberCall(key string) {
	if key == "" {
		return
	}
	a.rememberedMu.Lock()
	if a.remembered == nil {
		a.remembered = map[string]bool{}
	}
	a.remembered[key] = true
	a.rememberedMu.Unlock()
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
