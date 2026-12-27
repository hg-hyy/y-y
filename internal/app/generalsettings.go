// The general page of the settings: appearance, language, shortcuts and
// updates, in that order.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"yy/internal/ui/kit"
)

// settingsGeneral is the page of the appearance, the language, the
// shortcuts, the startup and notification switches and the updater.
func (a *app) settingsGeneral() {
	settingsPage(func() {
		settingsCard(tr("Appearance", "外观"), func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				a.themeCard(tr("System", "跟随系统"), themeSystem)
				a.themeCard(tr("Light", "浅色"), themeLight)
				a.themeCard(tr("Dark", "深色"), themeDark)
			})
			settingsToggleRow(tr("Glass blur", "玻璃模糊"), a.fGlass)
			settingsToggleRow(tr("Minimap", "小地图"), a.prefsUI().minimap)
			ui.Text(tr("On: the editor and the diff show a minimap and hide their scroll bar. Off: the scroll bar shows. Only one shows at a time.",
				"开启后编辑器与改动视图显示小地图并隐藏滚动条；关闭则显示滚动条。同一时间只显示一种。")).
				Style(prefsHintStyle())
			settingsToggleRow(tr("Separate folder per chat", "每个聊天独立工作目录"), a.prefsUI().perChatWorkspace)
			ui.Text(tr("On: a new chat without a project works in its own folder under .yy/chatspace. Off: chats share the workspace folder. Existing chats keep their folder.",
				"开启后，没有项目的新聊天在 .yy/chatspace 下各自使用独立目录；关闭则共用工作目录。已有聊天保持原目录不变。")).
				Style(prefsHintStyle())
		})
		settingsCard(tr("Language", "语言"), func() {
			settingsRow(tr("Language", "语言"), func() {
				a.settingsSelect(a.fLanguage, languageOptions, tr("Language", "语言"))
			})
		})
		a.settingsReplyStyle()
		a.settingsShortcuts()
		settingsCard(tr("Startup", "启动"), func() {
			settingsToggleRow(tr("Start on login", "开机启动"), a.fOpenAtLogin)
		})
		settingsCard(tr("Notifications", "通知"), func() {
			settingsToggleRow(tr("Desktop notifications", "桌面通知"), a.fNotify)
			settingsToggleRow(tr("Notification sound", "提示音"), a.fSound)
		})
		a.settingsPersona()
		a.settingsInstructions()
		a.settingsFollowUps()
		a.settingsFileEdits()
		settingsCard(tr("Diagnostics", "诊断"), func() {
			settingsToggleRow(tr("Record model requests", "记录模型请求"), a.prefsUI().recordTraces)
			ui.Text(tr("Off by default. On: every model request and response of a chat, tool results included, is written to model-traces.jsonl in its session folder; old records are dropped past the size cap.",
				"默认关闭。开启后，每个聊天的完整模型请求与响应（含工具结果）写入其会话目录的 model-traces.jsonl，超出大小上限时丢弃最旧的记录。")).
				Style(prefsHintStyle())
		})
		settingsSection(tr("Updates", "更新"), a.settingsUpdateSection)
	})
}

// settingsToggleRow is a settings row with an on/off switch: the name at
// the left and the switch at the right.
func settingsToggleRow(label string, on *ui.Signal[bool]) {
	settingsRow(label, func() { settingsSwitch(on, label) })
}

// settingsRow is one labeled line of a settings page: the name at the
// left and its control at the right.
func settingsRow(label string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(fgText))
		ui.Spacer()
		control()
	})
}

// settingsSelect is a drop-down of a settings row choosing one of
// options, named as the options name them.
func (a *app) settingsSelect(value *ui.Signal[string], options []choiceOption, label string) {
	a.settingsSelectWidth(value, options, label, settingsSelectW)
}

// settingsSelectW is the width of the controls at the right of a settings
// row: the drop-downs and the shortcut recorders share it, so the column
// lines up; wide enough for the longest option name without leaving a gap
// beside it.
const settingsSelectW = 160

// settingsSelectWidth is a settingsSelect of a given width, for places
// outside the settings rows whose room is tighter.
func (a *app) settingsSelectWidth(value *ui.Signal[string], options []choiceOption, label string, width float32) {
	keys := make([]string, len(options))
	names := make(map[string]string, len(options))
	for i, o := range options {
		keys[i] = o.key
		names[o.key] = o.label
	}
	ui.SelectNamed(value, keys, func(v string) string {
		if name, ok := names[v]; ok {
			return name
		}
		return v
	}).Label(label).Style(s.Width(width), s.MinWidth(width), s.Height(32), s.Radius(9), s.Padding(4, 9),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13),
		s.Justify(s.Center), s.Gap(6))
}

// shortcutRecorderRow is a settings row whose field records a shortcut
// from the keys pressed: the system-wide ones, and the window ones.
func (a *app) shortcutRecorderRow(label string, value *ui.Signal[ui.KeyShortcut]) {
	settingsRow(label, func() {
		ui.ShortcutRecorder(value).Label(label).
			Placeholder(tr("Click to record", "点击录制")).
			OnRecording(func(recording bool) {
				// A global key would run before the field sees it: yy
				// lets go of its keys while a shortcut is recorded.
				if recording {
					a.releaseGlobalShortcuts()
					return
				}
				a.applyGlobalShortcuts()
			}).
			Style(s.Width(settingsSelectW), s.MinWidth(settingsSelectW), s.Height(32))
	})
}

// themeCard is one of the three appearance cards: a sketch of the window
// in that mode, the card picked framed in the accent color.
func (a *app) themeCard(label string, mode int) {
	selected := func() bool { return a.fTheme.Get() == mode }
	ui.ButtonBase().Label(label).OnClick(func() { a.previewTheme(mode) }).
		Style(s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.NoShrink(false),
			s.Grow(1), s.Gap(8), s.Padding(8), s.Radius(12), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if selected() {
					return bgCard
				}
				return s.Transparent
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if selected() {
					return fgAccent
				}
				return fgLine
			}),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(72), s.Radius(8), s.Overflow(s.Clip),
				s.BorderWidth(1), s.BorderColor(fgLine)).
				Draw(func(p *ui.Painter, r ui.Rect) { paintThemePreview(p, r, mode) })
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(func() s.Weight {
				if selected() {
					return s.Semibold
				}
				return s.Regular
			}), s.TextColor(func() s.Color {
				if selected() {
					return fgText
				}
				return fgMuted
			}))
		})
}

// previewTheme shows the theme a card picks at once, before Save keeps
// it; cfg.Theme stays as it was, so Cancel puts it back.
func (a *app) previewTheme(mode int) {
	a.fTheme.Set(mode)
	if a.c == nil {
		return
	}
	switch mode {
	case themeLight:
		a.c.SetTheme(kit.LightTheme())
	case themeDark:
		a.c.SetTheme(kit.DarkTheme())
	default:
		a.c.SetTheme(nil)
	}
}

// cancelSettings closes the dialog without keeping the form: the theme
// previewed goes back to the one saved.
func (a *app) cancelSettings() {
	a.open.Set(false)
	if a.c != nil {
		a.applyTheme()
	}
}

// previewColors are the colors of a sketch of the window in one theme.
type previewColors struct {
	bg, side, line, bar, accent s.Color
}

var (
	lightPreview = previewColors{
		bg:     s.Hex("#FFFFFF"),
		side:   s.Hex("#F1F1F4"),
		line:   s.Hex("#E3E3E8"),
		bar:    s.Hex("#CFCFD8"),
		accent: s.Hex("#4F46E5"),
	}
	darkPreview = previewColors{
		bg:     s.Hex("#141416"),
		side:   s.Hex("#0C0C0F"),
		line:   s.Hex("#2A2A2F"),
		bar:    s.Hex("#3A3A44"),
		accent: s.Hex("#8B8BF8"),
	}
)

// paintThemePreview draws the sketch of a window in a theme mode: the
// light or dark one, or the light one with its right half dark for the
// system mode.
func paintThemePreview(p *ui.Painter, r ui.Rect, mode int) {
	p.Clip(r, 6, func() {
		switch mode {
		case themeLight:
			paintPreviewWindow(p, r, lightPreview)
		case themeDark:
			paintPreviewWindow(p, r, darkPreview)
		default:
			paintPreviewWindow(p, r, lightPreview)
			half := ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W / 2, H: r.H}
			p.Clip(half, 0, func() { paintPreviewWindow(p, r, darkPreview) })
		}
	})
}

// paintPreviewWindow draws a window with a sidebar, a few lines of text
// and an accent button in c, inside r.
func paintPreviewWindow(p *ui.Painter, r ui.Rect, c previewColors) {
	p.Fill(r, c.bg, 0)
	sw := r.W * 0.32
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, c.side, 0)
	p.Fill(ui.Rect{X: r.X + sw, Y: r.Y, W: 1, H: r.H}, c.line, 0)
	for i := 0; i < 3; i++ {
		y := r.Y + 12 + float32(i)*11
		w := sw - 22
		if i == 2 {
			w *= 0.6
		}
		p.Fill(ui.Rect{X: r.X + 8, Y: y, W: w, H: 4}, c.bar, 2)
	}
	mx := r.X + sw + 10
	mw := r.W - sw - 20
	for i := 0; i < 3; i++ {
		y := r.Y + 13 + float32(i)*11
		w := mw
		if i == 2 {
			w *= 0.55
		}
		p.Fill(ui.Rect{X: mx, Y: y, W: w, H: 4}, c.bar, 2)
	}
	p.Fill(ui.Rect{X: mx, Y: r.Y + r.H - 17, W: 26, H: 7}, c.accent, 3.5)
}
