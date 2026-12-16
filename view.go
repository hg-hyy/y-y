package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/sandbox"
	"yy/internal/transcript"
)

// app is the window's state: the conversation, the composer, and what the
// agent is doing.
type app struct {
	cfg   config
	c     *ui.Context
	model model

	// The chats, the one on show, and the list of them.
	convs    *ui.Signal[[]*conversation]
	active   *ui.Signal[int]
	sidebar  *ui.Signal[bool]
	sidebarW *ui.Signal[float32]
	cur      *conversation
	convSeq  int
	running  int

	// The projects, the one the window is in, and the chats the list shows
	// of it.
	projects     *ui.Signal[[]*project]
	projID       *ui.Signal[int]
	chats        *ui.Signal[[]*conversation]
	projSeq      int
	recentOpen   *ui.Signal[bool]
	projectsOpen *ui.Signal[bool]
	chatsOpen    *ui.Signal[bool]
	// The lists the sidebar is built from, kept so a RECENT click can scroll
	// the chat it points to into view in its own group.
	chatList    *ui.ListElement[*conversation, int]
	projectList *ui.ListElement[*project, int]

	// The dialogs that name a project and a chat.
	renameOpen     *ui.Signal[bool]
	renameText     *ui.Signal[string]
	renameFor      *project
	convRenameOpen *ui.Signal[bool]
	convRenameText *ui.Signal[string]
	convRenameFor  *conversation

	turns *ui.Signal[[]*turn]
	draft *ui.Signal[string]
	// The message being edited in place: its turn id (0 for none) and the
	// text buffer. Keeping them on the window lets the edit survive the list
	// rebuilding its rows.
	editID   *ui.Signal[int]
	editText *ui.Signal[string]
	busy     *ui.Signal[bool]
	now      *ui.Signal[time.Time]
	// history hands each run the chat's transcript, and keeps what the model
	// said and did in it.
	history *transcript.Provider

	// The trust question of a folder, asked the first time a message is sent
	// in it, and the message that waits for the answer.
	trustOpen *ui.Signal[bool]
	trustPath *ui.Signal[string]
	trustProj *project
	trustText string

	// The selectors of the composer, and the approval dialog. approval holds
	// the effective mode; baseMode is the one the config file holds, which
	// comes back when the session-only unsafe mode ends.
	modelName *ui.Signal[string]
	approval  *ui.Signal[int]
	baseMode  approval.Mode
	// toolsOnly is the session-only switch of /tools: only the four basic
	// tools are mounted. remembered holds the tools the person chose not to
	// be asked about again in this session.
	toolsOnly  *ui.Signal[bool]
	remembered map[string]bool
	askOpen    *ui.Signal[bool]
	askName    *ui.Signal[string]
	askDetail  *ui.Signal[string]
	// askMode is the approval mode the dialog names, and askRemember the
	// check box that stops asking about this tool for the session.
	askMode     *ui.Signal[string]
	askRemember *ui.Signal[bool]
	askTool     string
	askReply    chan approval.Answer
	// quitter leaves the app; /exit calls it, and a test replaces it.
	quitter func()

	// The panel of questions at the thread's right edge.
	navOpen *ui.Signal[bool]
	navSeq  int

	// The panel at the window's right: whether it shows, how wide, and the
	// tool of it on show.
	panel    *ui.Signal[bool]
	panelW   *ui.Signal[float32]
	panelTab *ui.Signal[int]

	// The page the panel's browser shows, made the first time an address
	// opens, and what went wrong when it could not.
	browser   *mygo.WebView
	webMaking bool
	webAddr   *ui.Signal[string]
	webOn     *ui.Signal[bool]
	webNote   *ui.Signal[string]

	// The folder the explorer shows, and its entries.
	dirPath *ui.Signal[string]
	entries *ui.Signal[[]fsEntry]
	dirNote *ui.Signal[string]

	// The document the Markdown editor shows.
	docPath  *ui.Signal[string]
	docText  *ui.Signal[string]
	docView  *ui.Signal[int]
	docDirty *ui.Signal[bool]

	// The settings dialog and its fields.
	open        *ui.Signal[bool]
	fBase       *ui.Signal[string]
	fKey        *ui.Signal[string]
	fModel      *ui.Signal[string]
	fTheme      *ui.Signal[int]
	fProvider   *ui.Signal[string]
	fApproval   *ui.Signal[string]
	fSandbox    *ui.Signal[string]
	fMCPMount   *ui.Signal[bool]
	fSkillsProv *ui.Signal[bool]

	win  *mygo.Window
	tray *mygo.Tray
	// quitting is set as yy is asked to quit, from the tray or the system:
	// the window then closes for good rather than hiding to the tray.
	quitting bool
	list     *ui.ListElement[*turn, int]
	field    *ui.TextAreaElement
	logo     *ui.Bitmap
	ids      int
	cancel   context.CancelFunc
	ticking  bool
	// pinned is whether the thread follows its end: set while it shows the
	// end, cleared when the reader scrolls away from it.
	pinned bool
	md     *markdown.Options
}

func newApp(cfg config) *app {
	baseMode := approval.ParseMode(cfg.Approval)
	if baseMode == approval.Unsafe {
		// Unsafe is a session switch only: a config naming it starts in Auto.
		baseMode = approval.Auto
	}
	a := &app{
		cfg:            cfg,
		model:          model{cfg: cfg, window: modelWindow(cfg.Model)},
		convs:          ui.NewSignalFunc[[]*conversation](nil, nil),
		active:         ui.NewSignal(0),
		sidebar:        ui.NewSignal(true),
		sidebarW:       ui.NewSignal[float32](252),
		projects:       ui.NewSignalFunc[[]*project](nil, nil),
		projID:         ui.NewSignal(0),
		chats:          ui.NewSignalFunc[[]*conversation](nil, nil),
		recentOpen:     ui.NewSignal(true),
		projectsOpen:   ui.NewSignal(true),
		chatsOpen:      ui.NewSignal(true),
		renameOpen:     ui.NewSignal(false),
		renameText:     ui.NewSignal(""),
		convRenameOpen: ui.NewSignal(false),
		convRenameText: ui.NewSignal(""),
		turns:          ui.NewSignalFunc[[]*turn](nil, nil),
		draft:          ui.NewSignal(""),
		editID:         ui.NewSignal(0),
		editText:       ui.NewSignal(""),
		busy:           ui.NewSignal(false),
		now:            ui.NewSignal(time.Now()),
		history:        transcript.NewProvider(),
		trustOpen:      ui.NewSignal(false),
		trustPath:      ui.NewSignal(""),
		modelName:      ui.NewSignal(cfg.Model),
		approval:       ui.NewSignal(int(baseMode)),
		baseMode:       baseMode,
		toolsOnly:      ui.NewSignal(false),
		remembered:     map[string]bool{},
		askOpen:        ui.NewSignal(false),
		askName:        ui.NewSignal(""),
		askDetail:      ui.NewSignal(""),
		askMode:        ui.NewSignal(baseMode.Title()),
		askRemember:    ui.NewSignal(false),
		quitter:        func() { mygo.App.Quit() },
		navOpen:        ui.NewSignal(false),
		panel:          ui.NewSignal(false),
		panelW:         ui.NewSignal[float32](400),
		panelTab:       ui.NewSignal(tabWeb),
		webAddr:        ui.NewSignal(""),
		webOn:          ui.NewSignal(false),
		webNote:        ui.NewSignal(""),
		dirPath:        ui.NewSignal(""),
		entries:        ui.NewSignalFunc[[]fsEntry](nil, nil),
		dirNote:        ui.NewSignal(""),
		docPath:        ui.NewSignal(""),
		docText:        ui.NewSignal(""),
		docView:        ui.NewSignal(0),
		docDirty:       ui.NewSignal(false),
		open:           ui.NewSignal(false),
		fBase:          ui.NewSignal(cfg.BaseURL),
		fKey:           ui.NewSignal(cfg.APIKey),
		fModel:         ui.NewSignal(cfg.Model),
		fProvider:      ui.NewSignal(cfg.provider()),
		fApproval:      ui.NewSignal(baseMode.String()),
		fSandbox:       ui.NewSignal(cfg.sandboxMode().String()),
		fMCPMount:      ui.NewSignal(cfg.MCP.mountTools()),
		fSkillsProv:    ui.NewSignal(cfg.Skills.provider()),
	}
	if bmp, err := ui.DecodeBitmap(trayIcon); err == nil {
		a.logo = bmp
	}
	// The explorer opens at home: the folder the user knows best.
	a.loadDir(homeDir())
	// The projects the config kept, and the chats already made for them.
	a.loadProjects(cfg)
	// The chats kept on disk come back first; the window opens on the newest
	// of them, or on a fresh one when there are none.
	a.restoreSessions()
	if convs := a.convs.Peek(); len(convs) > 0 {
		a.openConversation(convs[0])
	} else {
		a.cur = a.newConversation()
		a.active.Set(a.cur.id)
	}
	return a
}

// chatWidth is how wide the conversation and the composer grow, matching
// WorkBuddy's chat column: 848 normally, 1008 on a wide screen (1681+). Both
// use it so the messages and the input field stay the same width; MaxWidth
// only caps them, so a narrow window shrinks. It reads the window size, so it
// follows a resize.
func (a *app) chatWidth() float32 {
	if a.c != nil && a.c.Size().Get().Width >= 1681 {
		return 1008
	}
	return 848
}

// view is the window: a header, the conversation, and the composer.
func (a *app) view() {
	c := ui.Current()
	a.c = c
	if a.md == nil {
		a.md = markdownOptions()
	}
	c.SetThemes(lightTheme(), darkTheme())
	a.applyTheme()
	ui.Effect(func() { a.syncWindowButtons(c.Theme().Dark) })
	ui.Shortcut(ui.Cmd, ui.KeyN, a.newChat)
	ui.Shortcut(ui.Cmd, ui.KeyB, a.toggleSidebar)
	ui.Shortcut(ui.Cmd, ui.KeyJ, a.togglePanel)
	// A dialog closed by Escape or a click outside dismisses the call: the
	// user did not answer, which is not the same as denying it.
	ui.Watch(func() bool { return a.askOpen.Get() }, func(open, was bool) {
		if was && !open && a.askReply != nil {
			r := a.askReply
			a.askReply = nil
			r <- approval.AnswerCancel
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgWindow)).Children(func() {
		// The sidebar and the chat share the window's width: dragging the
		// divider between them resizes the list of chats, just as the one
		// at the right resizes the panel. A closed sidebar gives the chat
		// the whole window.
		ui.Split(a.sidebarW, a.sidebarView, func() {
			// The chat, and the panel at the window's right, which the
			// divider between them resizes.
			ui.Split(a.panelW, a.room, a.panelView).
				Second().
				Collapsed(func() bool { return !a.panel.Get() }).
				// The chat keeps the room its composer needs: below about
				// 480 the buttons of the field (model, voice, send) do not
				// fit, and a pane that cannot shrink pushes them under the
				// panel.
				Limits(ui.SplitLimits{FirstMin: 500, SecondMin: 280, SecondMax: 720}).
				Reset(400).
				Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
		}).
			Collapsed(func() bool { return !a.sidebar.Get() }).
			// The list stays readable, and leaves the chat and the
			// panel enough room even when both are open.
			Limits(ui.SplitLimits{FirstMin: 200, FirstMax: 420, SecondMin: 780}).
			Reset(252).
			// The sidebar draws its own line, so no gap is needed here.
			Gap(0).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
		a.settingsDialog()
		a.approvalDialog()
		a.renameDialog()
		a.convRenameDialog()
		a.trustDialog()
	})
}

// room is the window without its panels: the header, the thread, and the
// composer.
func (a *app) room() {
	ui.Column().Style(s.Height(s.Fill), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		a.header()
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinHeight(0)).Children(func() { a.thread() })
			a.navRail()
		})
		a.composer()
	})
}

// header is the top of the chat: the toggle of its list, and the one of the
// panel, which sits just before the window's controls.
func (a *app) header() {
	left := float32(16)
	if runtime.GOOS == "darwin" {
		left = 84
	}
	ui.Row().Style(s.Height(48), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.PaddingLeft(left), s.PaddingRight(controlPad())).DragWindow().Children(func() {
		ui.Show(func() bool { return !a.sidebar.Get() }, func() {
			a.iconButton("Show chats", panelIcon, a.toggleSidebar)
		}, nil)
		// Unsafe mode is marked in the header as well as in the window title.
		ui.Show(func() bool { return a.modeShown() == approval.Unsafe }, func() {
			ui.Text("UNSAFE").Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.LetterSpacing(0.6),
				s.TextColor(fgDanger), s.Padding(2, 8), s.Radius(999), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgDanger))
		}, nil)
		ui.Spacer()
		// The panel carries the button while it shows: the same place, just
		// before the window's controls.
		ui.Show(func() bool { return !a.panel.Get() }, func() {
			a.panelToggle()
		}, nil)
	})
	ui.Box().Style(s.Height(1), s.Background(fgLine))
}

// iconButton is a square button holding one icon.
func (a *app) iconButton(label string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgField))).
		Children(func() { ui.Icon(ic).Style(s.FontSize(17), s.TextColor(fgMuted)) })
}

// thread is the conversation: an empty state, or the list of turns.
func (a *app) thread() {
	ui.Show(func() bool { return len(a.turns.Get()) == 0 }, func() {
		a.empty()
	}, func() {
		a.list = ui.List(a.turns, func(t *turn) int { return t.id }, func(t *turn, _ ui.ListRow) {
			// A wheel up is the reader leaving the end, heard before the
			// list scrolls: following stops at once, and the scroll goes on.
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 24)).
				OnScroll(func(ev ui.ScrollEvent) bool {
					if ev.DY < 0 {
						a.pinned = false
					}
					return false
				}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(func() float32 { return a.chatWidth() })).Children(func() { a.turn(t) })
			})
		}).Style(s.Grow(1), s.PaddingBottom(24))
		// The thread opens at its end, then follows it while it shows it
		// and stops as the reader scrolls away: AtEnd tells the view where
		// the reader left it, and pinToEnd scrolls back as the agent
		// writes, while pinned.
		a.pinned = true
		opened := false
		ui.Effect(func() {
			at := a.list.AtEnd()
			if !opened {
				opened = true
				a.pinned = true
				a.list.ScrollToEnd()
				return
			}
			// The wheel stopped the following; coming back to the end
			// starts it again.
			if at {
				a.pinned = true
			}
		})
	})
}

var prompts = []string{
	"Why did signups drop last week?",
	"Explain this stack trace to me",
	"Compare two caching designs",
}

// empty is what a new conversation shows.
func (a *app) empty() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
		ui.Text("yy").Style(s.FontSize(30), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text("Ask anything. I'll read, compare, and summarize.").Style(s.FontSize(14), s.TextColor(fgMuted))
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.MaxWidth(580), s.PaddingTop(12)).Children(func() {
			for _, p := range prompts {
				a.chip(p)
			}
		})
	})
}

// chip fills the composer with a question.
func (a *app) chip(text string) {
	ui.ButtonBase().Label(text).OnClick(func() { a.draft.Set(text) }).
		Style(s.Padding(6, 12), s.Radius(999), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(text).Style(s.FontSize(12.5), s.TextColor(fgMuted))
		})
}

// turn is one message.
func (a *app) turn(t *turn) {
	if t.mine {
		ui.Show(func() bool { return a.editID.Get() == t.id },
			func() { a.editBox(t) },
			func() { a.myMessage(t) },
		)
		return
	}
	ui.Column().Style(s.Gap(10)).Children(func() {
		a.status(t)
		markdown.Stream(t.text, t.done, a.md)
		a.errorNote(t)
	})
}

// myMessage is one of the reader's own messages: the bubble, and below it the
// time with the copy and edit buttons just after it. The buttons only show
// while the pointer rests on the message.
func (a *app) myMessage(t *turn) {
	hover := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(3)).
		OnHover(func(in bool) { hover.Set(in) }).Children(func() {
		// A bubble with a square bottom right corner, as chat apps draw the
		// reader's own messages.
		ui.Text(t.text).Selectable().Style(s.Padding(9, 14), s.Radius(18, 18, 0, 18),
			s.Background(bgBubble), s.FontSize(14.5), s.TextColor(fgText), s.MaxWidth(520))
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.PaddingRight(2)).Children(func() {
			ui.Text(t.began.Format("15:04")).Style(s.FontSize(10.5), s.TextColor(fgFaint))
			ui.Row().Style(s.Gap(2), s.Invisible(func() bool { return !hover.Get() })).Children(func() {
				a.messageButton("Copy message", copyIcon, func() {
					a.c.WriteClipboard(t.text.Peek())
					a.c.Toast("Copied")
				})
				a.messageButton("Edit message", pencilIcon, func() { a.beginEdit(t) })
			})
		})
	})
}

// editBox edits a message where it sits. Enter or Send resends it from here;
// Escape or Cancel leaves the message as it was.
func (a *app) editBox(t *turn) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(6)).Children(func() {
		field := ui.TextArea(a.editText).Lines(1, 8)
		field.Style(s.Width(520), s.MaxWidth(s.Fill), s.Padding(9, 14), s.Radius(16),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.FontSize(14.5), s.TextColor(fgText), s.CaretColor(fgAccent))
		field.OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEnter:
				if k.Mods == 0 {
					a.resend(t)
					return true
				}
			case ui.KeyEscape:
				a.cancelEdit()
				return true
			}
			return false
		})
		field.Focus()
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(a.cancelEdit)
			ui.PrimaryButton("Send").OnClick(func() { a.resend(t) })
		})
	})
}

// status is what the agent did, and how long it has been at it.
func (a *app) status(t *turn) {
	ui.Show(func() bool { return !t.done.Get() || len(t.steps.Get()) > 0 }, func() {
		ui.Column().Style(s.Gap(7)).Children(func() {
			ui.Show(func() bool { return !t.done.Get() }, func() {
				ui.Text("Looking into it").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(fgText))
				ui.Text(func() string {
					_ = a.now.Get()
					return a.runningLine(t)
				}).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1))
			}, func() {
				ui.Text(func() string { return workedFor(t, a.now.Get()) }).
					Style(s.FontSize(11.5), s.TextColor(fgFaint))
			})
			ui.Show(func() bool { return a.meterText(t) != "" }, func() {
				ui.Text(func() string {
					_ = a.now.Get()
					return a.meterText(t)
				}).Style(s.FontSize(11), s.TextColor(fgFaint))
			})
			ui.For(t.steps, func(st *step) int { return st.id }, func(st *step) { a.stepRow(st) })
		})
	})
}

// runningLine is the status line of a run in flight: how long it has been
// running, the command it is on, and how long that command has taken.
func (a *app) runningLine(t *turn) string {
	line := "Working for " + elapsed(t.began, a.now.Get())
	steps := t.steps.Peek()
	if len(steps) == 0 {
		return line
	}
	st := steps[len(steps)-1]
	for i := len(steps) - 1; i >= 0; i-- {
		if !steps[i].done.Peek() {
			st = steps[i]
			break
		}
	}
	what := oneLineText(st.lead+st.strong+st.tail, 70)
	if what == "" {
		return line
	}
	return line + " · " + what + " (" + st.duration(a.now.Get()) + ")"
}

// meterText is the meter under a turn: how full the context is, the tokens
// spent so far, and the cost when the model's price is known.
func (a *app) meterText(t *turn) string {
	if t == nil || t.store == nil {
		return ""
	}
	m := t.store.MetaCopy()
	if m.LastContextTokens == 0 && m.InputTokens == 0 && m.OutputTokens == 0 {
		return ""
	}
	var parts []string
	window := a.model.getWindow()
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	if m.LastContextTokens > 0 && window > 0 {
		share := float64(m.LastContextTokens) / float64(window) * 100
		parts = append(parts, fmt.Sprintf("context %.0f%%", math.Round(share)))
	}
	parts = append(parts, fmt.Sprintf("%d tokens", m.InputTokens+m.OutputTokens))
	if m.CostKnown {
		if m.CostUSD < 0.01 && m.CostUSD > 0 {
			parts = append(parts, fmt.Sprintf("$%.4f", m.CostUSD))
		} else {
			parts = append(parts, fmt.Sprintf("$%.2f", m.CostUSD))
		}
	}
	return strings.Join(parts, " · ")
}

// stepRow is one line of the trace: a mark, what was done, and how long it took.
func (a *app) stepRow(st *step) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(15), s.Height(15), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
			s.Background(func() s.Color {
				if st.done.Get() {
					return bgFieldHover
				}
				return s.Transparent
			})).Children(func() {
			ui.Show(func() bool { return st.done.Get() },
				func() { ui.Icon(checkIcon).Style(s.FontSize(10), s.TextColor(fgMuted)) },
				func() { ui.Spinner().Style(s.FontSize(11), s.TextColor(fgMuted)) })
		})
		ui.Spans([]ui.Span{
			{Text: st.lead, Style: s.TextColor(fgMuted)},
			{Text: st.strong, Style: s.Of(s.TextColor(fgText), s.FontWeight(s.Semibold))},
			{Text: st.tail, Style: s.TextColor(fgMuted)},
		}).Style(s.FontSize(13), s.MaxLines(1))
		ui.Spacer()
		ui.Text(func() string { return st.duration(a.now.Get()) }).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	})
}

// messageButton is one of the small buttons of a message: copy, edit.
func (a *app) messageButton(label string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(22), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() { ui.Icon(ic).Style(s.FontSize(12), s.TextColor(fgMuted)) })
}

// errorNote shows why a run stopped.
func (a *app) errorNote(t *turn) {
	ui.Show(func() bool { return t.err.Get() != "" }, func() {
		ui.Column().Style(s.Gap(3), s.Padding(10, 12), s.Radius(12), s.Background(bgBubble),
			s.BorderWidth(1), s.BorderColor(fgDanger)).Children(func() {
			ui.Text("The run stopped").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgDanger))
			ui.Text(t.err).Selectable().Style(s.FontSize(12), s.TextColor(fgMuted))
			ui.Text("Check the endpoint, key and model in the settings.").Style(s.FontSize(11.5), s.TextColor(fgFaint))
		})
	})
}

// composer is the field the user writes in, with its buttons.
func (a *app) composer() {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 24, 14, 24)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(func() float32 { return a.chatWidth() }), s.Gap(7)).Children(func() {
			// The / menu sits just above the field while the draft is a
			// command being typed.
			ui.Show(func() bool { return len(a.slashMatches()) > 0 }, func() { a.slashMenu() }, nil)
			ui.Column().Style(s.Padding(8, 11), s.Radius(20), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.Gap(2)).Children(func() {
				field := ui.TextArea(a.draft).Lines(1, 8).Placeholder("Ask a follow up")
				a.field = field
				field.Style(s.FontSize(14.5), s.TextColor(fgText), s.Background(s.Transparent),
					s.BorderWidth(0), s.Padding(4, 3), s.CaretColor(fgAccent))
				field.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						a.send()
						return true
					}
					return false
				})
				field.Focus()
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					a.ghostButton("Attach", paperclipIcon, a.attach, nil)
					a.approvalMenu()
					ui.Spacer()
					a.modelMenu()
					a.ghostButton("Voice", micIcon, nil, nil)
					a.sendArea()
				})
			})
			ui.Row().Style(s.Justify(s.Center)).Children(func() {
				ui.Show(func() bool { return a.modeShown() == approval.Unsafe }, func() {
					ui.Text("UNSAFE · tools run without asking · red lines still refused · Enter to send").
						Style(s.FontSize(11), s.TextColor(fgDanger), s.MaxLines(1))
				}, func() {
					ui.Text("Enter to send · Shift+Enter for a new line").Style(s.FontSize(11), s.TextColor(fgFaint))
				})
			})
		})
	})
}

// ghostButton is a small button with an icon and a label, quiet until hovered.
func (a *app) ghostButton(label string, ic *ui.SVG, fn func(), on func() bool) {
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
		ui.Text(label).Style(s.FontSize(12), s.TextColor(func() s.Color {
			if on != nil && on() {
				return fgText
			}
			return fgMuted
		}))
	})
}

// sendArea is the send button, or the stop button while a run is in flight.
func (a *app) sendArea() {
	ui.Show(func() bool { return a.busy.Get() }, func() {
		ui.ButtonBase().Label("Stop").Tooltip("Stop").OnClick(a.stop).
			Style(s.Width(30), s.Height(30), s.Radius(15), s.Background(bgFieldHover), s.Cursor(s.CursorPointer)).
			Children(func() { ui.Icon(stopIcon).Style(s.FontSize(14), s.TextColor(fgText)) })
	}, func() {
		ui.ButtonBase().Label("Send").Tooltip("Send").OnClick(a.send).
			Disabled(func() bool { return strings.TrimSpace(a.draft.Get()) == "" }).
			Style(s.Width(30), s.Height(30), s.Radius(15), s.Background(fgText),
				s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.86))).
			Children(func() { ui.Icon(arrowUpIcon).Style(s.FontSize(15), s.TextColor(bgWindow)) })
	})
}

// settingsDialog is the sheet the endpoints, the approval mode, the sandbox,
// the MCP servers, the skills provider and the trusted folders are set in.
func (a *app) settingsDialog() {
	ui.Dialog(a.open, func(panel ui.Element) {
		panel.Style(s.Width(500), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(18),
			s.BorderWidth(1), s.BorderColor(fgLine))
		ui.Text("Settings").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.ScrollView().Style(s.MaxHeight(520), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Gap(12), s.PaddingRight(6)).Children(func() {
				a.selectField("Provider", a.fProvider, []string{"openai"}, func(v string) string { return v })
				a.textField("Base URL", a.fBase, "https://api.openai.com/v1", false)
				a.textField("API key", a.fKey, "sk-…", true)
				a.textField("Model", a.fModel, "gpt-4.1-mini", false)
				a.selectField("Approval mode", a.fApproval, []string{"auto", "network", "always"}, approvalName)
				a.selectField("Sandbox", a.fSandbox, []string{"workspace_write", "off", "danger_full_access"}, sandboxName)
				a.settingsMCP()
				a.settingsSkills()
				a.settingsTrust()
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.open.Set(false) })
			ui.PrimaryButton("Save").OnClick(a.saveSettings)
		})
	})
}

// selectField is a labeled drop-down of the settings dialog.
func (a *app) selectField(label string, value *ui.Signal[string], options []string, name func(string) string) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.SelectNamed(value, options, name).Style(s.Height(32), s.Radius(9), s.Padding(4, 9),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13))
	})
}

// settingsMCP lists the configured MCP servers and the mount switch.
func (a *app) settingsMCP() {
	ui.Text("MCP servers").Style(s.FontSize(12), s.TextColor(fgMuted))
	names := mcpServerNames(a.cfg.MCPServers)
	if len(names) == 0 {
		ui.Text("No MCP servers configured — add one with yy mcp add.").
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	} else {
		for _, name := range names {
			ui.Text("· "+mcpServerSummary(name, a.cfg.MCPServers[name])).
				Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
		}
	}
	ui.Checkbox(a.fMCPMount, "Mount MCP tools")
}

// settingsSkills is the skills provider switch.
func (a *app) settingsSkills() {
	ui.Text("Skills").Style(s.FontSize(12), s.TextColor(fgMuted))
	ui.Checkbox(a.fSkillsProv, "Use the skills provider")
}

// settingsTrust lists the trusted folders with their state.
func (a *app) settingsTrust() {
	ui.Text("Trusted folders").Style(s.FontSize(12), s.TextColor(fgMuted))
	if a.projects == nil || len(a.projects.Peek()) == 0 {
		ui.Text("No folders added yet.").Style(s.FontSize(11.5), s.TextColor(fgFaint))
		return
	}
	for _, p := range a.projects.Peek() {
		ui.Text("· "+p.title()+": "+p.path+" ("+trustStatus(p)+")").
			Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
	}
}

// trustStatus says whether a project folder is trusted.
func trustStatus(p *project) string {
	if !p.trustAsked {
		return "not asked yet"
	}
	if p.trusted {
		return "trusted"
	}
	return "not trusted"
}

// textField is a labeled input of the settings dialog.
func (a *app) textField(label string, value *ui.Signal[string], placeholder string, password bool) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		input := ui.TextInput(value).Placeholder(placeholder)
		if password {
			input.Password(true)
		}
		input.Style(s.Height(32), s.Padding(4, 9), s.Radius(9), s.Background(bgField),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
	})
}

// openSettings fills the form with what the app uses, and shows it.
func (a *app) openSettings() {
	a.fBase.Set(a.cfg.BaseURL)
	a.fKey.Set(a.cfg.APIKey)
	a.fModel.Set(a.cfg.Model)
	a.fProvider.Set(a.cfg.provider())
	a.fApproval.Set(a.baseMode.String())
	a.fSandbox.Set(a.cfg.sandboxMode().String())
	a.fMCPMount.Set(a.cfg.MCP.mountTools())
	a.fSkillsProv.Set(a.cfg.Skills.provider())
	a.open.Set(true)
}

// saveSettings keeps what the dialog holds, and restarts the conversation
// under it.
func (a *app) saveSettings() {
	a.cfg.Provider = strings.TrimSpace(a.fProvider.Peek())
	if a.cfg.Provider == "" {
		a.cfg.Provider = "openai"
	}
	a.cfg.BaseURL = strings.TrimSpace(a.fBase.Peek())
	a.cfg.APIKey = strings.TrimSpace(a.fKey.Peek())
	a.cfg.Model = strings.TrimSpace(a.fModel.Peek())
	if a.cfg.BaseURL == "" {
		a.cfg.BaseURL = "https://api.openai.com/v1"
	}
	if a.cfg.Model == "" {
		a.cfg.Model = "gpt-4.1-mini"
	}
	mode := approval.ParseMode(a.fApproval.Peek())
	if mode == approval.Unsafe {
		mode = approval.Auto
	}
	a.cfg.Approval = mode.String()
	a.baseMode = mode
	if a.mode() != approval.Unsafe {
		a.approval.Set(int(mode))
	}
	a.cfg.Sandbox = sandbox.ParseMode(a.fSandbox.Peek()).String()
	mount := a.fMCPMount.Peek()
	a.cfg.MCP.MountTools = &mount
	prov := a.fSkillsProv.Peek()
	a.cfg.Skills.Provider = &prov
	a.model.reset(a.cfg)
	a.modelName.Set(a.cfg.Model)
	a.open.Set(false)
	if err := a.cfg.save(); err != nil {
		if a.c != nil {
			a.c.Toast("Could not save the settings: " + err.Error())
		}
		return
	}
	if a.c == nil {
		return
	}
	if a.cfg.APIKey == "" {
		a.c.Toast("Saved. Add an API key in the settings to talk to a model.")
		return
	}
	a.c.Toast("Saved. yy now asks " + a.cfg.Model)
}

// attach reads a text file the user picks into the composer.
func (a *app) attach() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "Attach a text file",
			Filters: []mygo.FileFilter{{
				Name:       "Text",
				Extensions: []string{"txt", "md", "json", "go", "py", "js", "ts", "csv", "log", "yaml", "yml", "toml", "html"},
			}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		if err != nil {
			a.post(func() { a.c.Toast("Could not read the file: " + err.Error()) })
			return
		}
		const limit = 48 << 10
		if len(data) > limit {
			data = data[:limit]
		}
		ext := strings.TrimPrefix(filepath.Ext(paths[0]), ".")
		snippet := fmt.Sprintf("\n\n```%s\n%s\n```", ext, strings.TrimRight(string(data), "\n"))
		name := filepath.Base(paths[0])
		a.post(func() {
			a.draft.Set(a.draft.Peek() + snippet)
			a.c.Toast("Attached " + name)
		})
	}()
}
