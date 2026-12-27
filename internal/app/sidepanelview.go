// The right panel's Chat tab: the docked side chat's header, thread and
// composer. It is a view of its own beside the main chat: the middle of the
// window keeps the main chat, its turns and its composer untouched.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/audit"
	"yy/internal/ui/kit"
)

// sidePanelView is the Chat tab of the right panel: the side chat of the
// chat on show when one is bound, or the empty state that opens one.
func (a *app) sidePanelView() {
	p := a.ensureSidePane()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(bgSidebar)).Children(func() {
		a.sidePanelHeader()
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		bound := func() bool { return p.on.Get() && p.side != nil }
		ui.Show(bound, func() {
			a.sideThread()
			a.sideComposer()
		}, func() {
			a.sideEmptyState()
		})
	})
}

// sidePanelHeader is the Chat tab's title row: the side chat's read-only
// badge, the main chat it sits beside and its close button.
func (a *app) sidePanelHeader() {
	p := a.ensureSidePane()
	bound := func() bool { return p.on.Get() && p.side != nil }
	ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(7), s.PaddingLeft(12), s.PaddingRight(8)).Children(func() {
		ui.Icon(kit.ChatIcon).Style(s.FontSize(14), s.TextColor(fgMuted))
		ui.Text(tr("Side chat", "侧聊")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Show(bound, func() {
			ui.Text(tr("read-only", "只读")).Style(s.FontSize(10.5), s.TextColor(fgMuted), s.Padding(1, 6), s.Radius(8), s.Background(bgField))
			ui.Text(func() string {
				side := p.side
				if side == nil {
					return ""
				}
				parent := a.conversationByID(side.sideParent)
				if parent == nil {
					return ""
				}
				return oneLineText(parent.title.Get(), 18)
			}).Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
		}, nil)
		ui.Spacer()
		ui.Show(bound, func() {
			a.messageButton(tr("Close the side chat", "关闭侧聊"), kit.CloseIcon, func() {
				side := p.side
				if side == nil {
					return
				}
				a.closeSide("", a.conversationByID(side.sideParent))
			})
		}, nil)
	})
}

// sideEmptyState is the Chat tab with no side chat bound to the chat on
// show: what a side chat is, and the button that opens one.
func (a *app) sideEmptyState() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(9), s.Padding(24)).Children(func() {
		ui.Icon(kit.ChatIcon).Style(s.FontSize(26), s.TextColor(fgFaint))
		ui.Text(tr("No side chat for this chat", "当前聊天没有侧聊")).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(fgText))
		ui.Text(tr("A side chat answers quick questions read-only beside the main chat. The main chat stays in the middle and keeps working; answers stay here for you to copy.",
			"侧聊在主聊天旁边做只读的快速问答。主聊天留在中间继续运行，回答只留在侧聊里供你复制。")).
			Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxWidth(270))
		ui.PrimaryButton(tr("Open side chat", "打开侧聊")).OnClick(a.openSideForCurrent)
		ui.Text(tr("Or type /side [question] in the main chat", "或在主聊天输入 /side [问题]")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
	})
}

// sideThread is the side chat's list of turns, following its end while the
// reader stays there. A bound side chat with no turn yet shows a hint.
func (a *app) sideThread() {
	p := a.ensureSidePane()
	ui.Show(func() bool { return len(p.turns.Get()) == 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(24)).Children(func() {
			ui.Text(tr("Ask a quick question", "快速提问")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText))
			ui.Text(tr("Read-only: it can read files, search and fetch pages, and changes nothing.", "只读：可以读文件、搜索与抓取网页，不会改动任何东西。")).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxWidth(260))
		})
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative)).Children(func() {
			p.scroll = ui.NewScrollState()
			p.list = ui.List(p.turns, func(t *turn) int { return t.id }, func(t *turn, _ ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10)).OnScroll(func(ev ui.ScrollEvent) bool {
					if ev.DY < 0 {
						p.pinned = false
					}
					return false
				}).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() { a.sideTurn(t) })
				})
			}).Style(s.Grow(1), s.PaddingBottom(12)).FollowEnd()
			p.list.TrackScroll(p.scroll)
			ui.Effect(func() {
				if p.list != nil && p.list.AtEnd() {
					p.pinned = true
				}
			})
		})
	})
}

// sideTurn is one message of the side chat: the reader's own question as a
// bubble, or the side chat's reply as a small thread of its own. Reply
// actions that would act on the main chat (regenerate, rewind, fork) are
// left out here; copying the reply is kept.
func (a *app) sideTurn(t *turn) {
	if t.mine {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.End)).Children(func() {
			ui.Column().Style(s.Padding(8, 12), s.Radius(16, 16, 0, 16), s.Background(bgBubble), s.MaxWidth(460)).Children(func() {
				a.maskedText(func() string { return t.text.Get() }, 13.5, fgText)
			})
		})
		return
	}
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("yy").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fgAccent))
		})
		a.status(t)
		markdown.Stream(func() string { return audit.MaskSecrets(a.replyMarkdown(t), false) }, t.done, a.sideMD)
		a.streamCursor(t)
		a.sideErrorNote(t)
		ui.Show(func() bool { return t.done.Get() && strings.TrimSpace(a.replyPlain(t)) != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2), s.PaddingLeft(2)).Children(func() {
				a.replyActionIcon(func() string { return tr("Copy reply", "复制回复") },
					func() *ui.SVG {
						if a.copiedTurn(t) {
							return kit.DoneIcon
						}
						return kit.CopyIcon
					}, func() bool { return a.copiedTurn(t) },
					func() { a.copyReply(t) })
				ui.Spacer()
				a.replyUsage(t)
			})
		}, nil)
	})
}

// sideErrorNote shows why a side turn stopped. It has no retry button: the
// draft and the composer are right below it.
func (a *app) sideErrorNote(t *turn) {
	ui.Show(func() bool { return t.err.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Background(bgBubble), s.BorderWidth(1), s.BorderColor(fgDanger)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr("The run stopped", "运行已停止")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgDanger))
				ui.Text(func() string { return audit.MaskSecrets(t.err.Get(), false) }).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			})
		})
	})
}

// sideComposer is the Chat tab's field: the side chat's own draft, its model
// menu and send/stop button. The main composer and its draft are untouched.
func (a *app) sideComposer() {
	p := a.ensureSidePane()
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10, 12, 10)).Children(func() {
		ui.Column().Style(s.Padding(6, 9), s.Radius(16), s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder), s.Gap(4)).Children(func() {
			field := ui.TextArea(p.draft).Lines(1, 6).Placeholder(func() string {
				return tr("Ask the side chat…", "向侧聊提问…")
			})
			field.Label(tr("Ask the side chat", "向侧聊提问"))
			field.Style(s.FontSize(13.5), s.TextColor(fgText), s.Background(s.Transparent),
				s.BorderWidth(0), s.Padding(3, 3), s.CaretColor(fgAccent))
			field.OnTextKey(func(k ui.TextKey) bool {
				if a.isSendKey(k.Key, k.Mods) {
					a.sendSideComposer(p.side)
					return true
				}
				return false
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
				a.sideModelMenu()
				ui.Spacer()
				a.sideSendButton()
			})
		})
	})
}

// sideModelMenu is the side chat's own model selector: every configured
// model is listed, the side chat's model checked, and clicking another
// switches this side chat and the model new side chats use, while the main
// chat keeps its own model.
func (a *app) sideModelMenu() {
	p := a.ensureSidePane()
	ui.ButtonBase().Label(tr("Side chat model", "侧聊模型")).PopoverMenuButton(func(m *ui.Menu) {
		side := p.side
		if side == nil {
			return
		}
		current := a.chatModelID(side)
		cfg := a.cfgCopy()
		for _, e := range cfg.Models {
			entry := e
			m.Item(entry.displayName()).Checked(entry.ID == current).OnClick(func() {
				a.useSideModelID(side, entry.ID)
			})
		}
		m.Separator()
		m.Item(tr("Other model…", "其他模型…")).OnClick(func() { a.openSettingsOn(settingsModelTab) })
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
		Style(s.Padding(4, 6), s.Gap(4), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(kit.AssistantIcon).Style(s.FontSize(12), s.TextColor(fgMuted))
			ui.Text(func() string { return shortModel(p.model.Get()) }).
				Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxWidth(110), s.MaxLines(1))
			ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
		})
}

// sideSendButton is the side composer's one round button: stop while the
// side chat runs with nothing typed, send otherwise.
func (a *app) sideSendButton() {
	p := a.ensureSidePane()
	running := func() bool { return p.side != nil && p.side.running != nil && p.side.running.Get() }
	ui.Show(func() bool { return running() && strings.TrimSpace(p.draft.Get()) == "" }, func() {
		ui.ButtonBase().Label(tr("Stop", "停止")).Tooltip(tr("Stop the side chat", "停止侧聊")).
			OnClick(func() { a.stopSide(p.side) }).
			Style(s.Width(sendButtonSize), s.Height(sendButtonSize), s.Radius(sendButtonSize/2),
				s.Background(fgAccent), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.86))).
			Children(func() { ui.Icon(kit.StopIcon).Style(s.FontSize(18), s.TextColor(bgWindow)) })
	}, func() {
		ui.ButtonBase().Label(tr("Send", "发送")).Tooltip(tr("Send", "发送")).
			OnClick(func() { a.sendSideComposer(p.side) }).
			Disabled(func() bool { return strings.TrimSpace(p.draft.Get()) == "" }).
			Style(s.Width(sendButtonSize), s.Height(sendButtonSize), s.Radius(sendButtonSize/2),
				s.Cursor(s.CursorPointer), s.Background(s.RGBA(38, 108, 246, 1))).
			Children(func() { ui.Icon(kit.SendIcon).Style(s.FontSize(16), s.TextColor(s.RGBA(255, 255, 255, 1))) })
	})
}
