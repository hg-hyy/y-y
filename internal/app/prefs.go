// Window-level preferences kept in the settings form: the shortcuts that
// work while yy has the focus, the persona and the user instructions file,
// and the switches for follow-up suggestions and file-change steps. Their
// signals live on the app so the form, the shortcut bindings and the view
// share them; the zero value works and the signals are made on first use.
package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// uiPrefs holds the form signals of the preferences that live in the
// General page's new cards and in the Shortcuts card.
type uiPrefs struct {
	once        sync.Once
	stopRun     *ui.Signal[ui.KeyShortcut]
	search      *ui.Signal[ui.KeyShortcut]
	settings    *ui.Signal[ui.KeyShortcut]
	sidebar     *ui.Signal[ui.KeyShortcut]
	panel       *ui.Signal[ui.KeyShortcut]
	fullScreen  *ui.Signal[ui.KeyShortcut]
	screenshot  *ui.Signal[ui.KeyShortcut]
	prevChat    *ui.Signal[ui.KeyShortcut]
	nextChat    *ui.Signal[ui.KeyShortcut]
	locateChat  *ui.Signal[ui.KeyShortcut]
	voiceToggle *ui.Signal[ui.KeyShortcut]
	// shortcutFilter narrows the shortcut rows of the General page.
	shortcutFilter   *ui.Signal[string]
	persona          *ui.Signal[string]
	agentsMD         *ui.Signal[string]
	agentsPath       *ui.Signal[string]
	followUps        *ui.Signal[bool]
	showFileEdits    *ui.Signal[bool]
	minimap          *ui.Signal[bool]
	perChatWorkspace *ui.Signal[bool]
	recordTraces     *ui.Signal[bool]
}

// prefsUI returns the form signals, making them on first use from the
// config in force.
func (a *app) prefsUI() *uiPrefs {
	p := &a.prefs
	p.once.Do(func() {
		cfg := a.cfg
		sc := cfg.Shortcuts
		p.stopRun = ui.NewSignal(shortcutOf(sc.stopRunKey()))
		p.search = ui.NewSignal(shortcutOf(sc.searchKey()))
		p.settings = ui.NewSignal(shortcutOf(sc.settingsKey()))
		p.sidebar = ui.NewSignal(shortcutOf(sc.sidebarKey()))
		p.panel = ui.NewSignal(shortcutOf(sc.panelKey()))
		p.fullScreen = ui.NewSignal(shortcutOf(sc.fullScreenKey()))
		p.screenshot = ui.NewSignal(shortcutOf(sc.screenshotKey()))
		p.prevChat = ui.NewSignal(shortcutOf(sc.prevChatKey()))
		p.nextChat = ui.NewSignal(shortcutOf(sc.nextChatKey()))
		p.locateChat = ui.NewSignal(shortcutOf(sc.locateChatKey()))
		p.voiceToggle = ui.NewSignal(shortcutOf(sc.voiceToggleKey()))
		p.shortcutFilter = ui.NewSignal("")
		p.persona = ui.NewSignal(cfg.personaText())
		p.agentsMD = ui.NewSignal("")
		p.agentsPath = ui.NewSignal("")
		p.followUps = ui.NewSignal(cfg.followUpsOn())
		p.showFileEdits = ui.NewSignal(cfg.showFileEdits())
		p.minimap = ui.NewSignal(cfg.minimapOn())
		p.perChatWorkspace = ui.NewSignal(cfg.perChatWorkspaceOn())
		p.recordTraces = ui.NewSignal(cfg.recordModelTraces())
	})
	return p
}

// openPrefs fills the form from the config and the user instructions file,
// as the settings dialog opens.
func (a *app) openPrefs() {
	p := a.prefsUI()
	sc := a.cfg.Shortcuts
	p.stopRun.Set(shortcutOf(sc.stopRunKey()))
	p.search.Set(shortcutOf(sc.searchKey()))
	p.settings.Set(shortcutOf(sc.settingsKey()))
	p.sidebar.Set(shortcutOf(sc.sidebarKey()))
	p.panel.Set(shortcutOf(sc.panelKey()))
	p.fullScreen.Set(shortcutOf(sc.fullScreenKey()))
	p.screenshot.Set(shortcutOf(sc.screenshotKey()))
	p.prevChat.Set(shortcutOf(sc.prevChatKey()))
	p.nextChat.Set(shortcutOf(sc.nextChatKey()))
	p.locateChat.Set(shortcutOf(sc.locateChatKey()))
	p.voiceToggle.Set(shortcutOf(sc.voiceToggleKey()))
	p.shortcutFilter.Set("")
	p.persona.Set(a.cfg.personaText())
	p.followUps.Set(a.cfg.followUpsOn())
	p.showFileEdits.Set(a.cfg.showFileEdits())
	p.minimap.Set(a.cfg.minimapOn())
	p.perChatWorkspace.Set(a.cfg.perChatWorkspaceOn())
	p.recordTraces.Set(a.cfg.recordModelTraces())
	path := a.folderFor(a.cur).userFile()
	p.agentsPath.Set(path)
	p.agentsMD.Set(readAgentsMD(path))
}

// savePrefs writes the form's preferences onto cfg as the settings are
// saved.
func (a *app) savePrefs(cfg *config) {
	p := a.prefsUI()
	sc := &cfg.Shortcuts
	sc.StopRun = shortcutValue(sc.StopRun, sc.stopRunKey(), p.stopRun.Peek())
	sc.Search = shortcutValue(sc.Search, sc.searchKey(), p.search.Peek())
	sc.Settings = shortcutValue(sc.Settings, sc.settingsKey(), p.settings.Peek())
	sc.Sidebar = shortcutValue(sc.Sidebar, sc.sidebarKey(), p.sidebar.Peek())
	sc.Panel = shortcutValue(sc.Panel, sc.panelKey(), p.panel.Peek())
	sc.FullScreen = shortcutValue(sc.FullScreen, sc.fullScreenKey(), p.fullScreen.Peek())
	sc.Screenshot = shortcutValue(sc.Screenshot, sc.screenshotKey(), p.screenshot.Peek())
	sc.PrevChat = shortcutValue(sc.PrevChat, sc.prevChatKey(), p.prevChat.Peek())
	sc.NextChat = shortcutValue(sc.NextChat, sc.nextChatKey(), p.nextChat.Peek())
	sc.LocateChat = shortcutValue(sc.LocateChat, sc.locateChatKey(), p.locateChat.Peek())
	sc.VoiceToggle = shortcutValue(sc.VoiceToggle, sc.voiceToggleKey(), p.voiceToggle.Peek())
	cfg.Persona = strings.TrimSpace(p.persona.Peek())
	followUps := p.followUps.Peek()
	cfg.FollowUps = &followUps
	showFileEdits := p.showFileEdits.Peek()
	cfg.ShowFileEdits = &showFileEdits
	minimap := p.minimap.Peek()
	cfg.Minimap = &minimap
	perChatWorkspace := p.perChatWorkspace.Peek()
	cfg.PerChatWorkspace = &perChatWorkspace
	recordTraces := p.recordTraces.Peek()
	cfg.RecordModelTraces = &recordTraces
}

// resetShortcutForm puts every shortcut field of the settings back to its
// default; Save keeps the defaults.
func (a *app) resetShortcutForm() {
	a.fSendKey.Set(shortcutSendEnter)
	a.fVoiceKey.Set(shortcutVoiceDefault)
	a.fToggleKey.Set(shortcutOf(shortcutToggleDefault))
	a.fNewChatKey.Set(shortcutOf(shortcutNewChatDefault))
	a.fStopKey.Set(shortcutOf(shortcutStopDefault))
	p := a.prefsUI()
	p.stopRun.Set(shortcutOf(shortcutStopRunDefault))
	p.search.Set(shortcutOf(shortcutSearchDefault))
	p.settings.Set(shortcutOf(shortcutSettingsDefault))
	p.sidebar.Set(shortcutOf(shortcutSidebarDefault))
	p.panel.Set(shortcutOf(shortcutPanelDefault))
	p.fullScreen.Set(shortcutOf(shortcutFullScreenDefault))
	p.screenshot.Set(shortcutOf(shortcutScreenshotDefault))
	p.prevChat.Set(shortcutOf(shortcutPrevChatDefault))
	p.nextChat.Set(shortcutOf(shortcutNextChatDefault))
	p.locateChat.Set(shortcutOf(shortcutLocateChatDefault))
	p.voiceToggle.Set(shortcutOf(shortcutVoiceToggleDefault))
	p.shortcutFilter.Set("")
}

// registerWindowShortcuts binds the keys that work while yy has the focus,
// each to the key the settings form holds; a cleared field binds nothing.
// It runs once per view build and the bindings follow the form's signals.
func (a *app) registerWindowShortcuts() {
	p := a.prefsUI()
	ui.Shortcut(ui.Cmd, ui.KeyN, a.newChat)
	bindShortcut(p.stopRun, a.stop)
	bindShortcut(p.search, a.openChatFind)
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyF, a.openSearch)
	bindShortcut(p.settings, a.openSettings)
	bindShortcut(p.sidebar, a.toggleSidebar)
	bindShortcut(p.panel, a.togglePanel)
	bindShortcut(p.fullScreen, a.toggleFullScreen)
	bindShortcut(p.screenshot, a.takeScreenshot)
	bindShortcut(p.prevChat, a.prevChat)
	bindShortcut(p.nextChat, a.nextChat)
	bindShortcut(p.locateChat, a.locateCurrentChat)
	bindShortcut(p.voiceToggle, a.startVoice)
}

// bindShortcut binds one recorded shortcut signal to fn; a cleared signal
// binds nothing.
func bindShortcut(sig *ui.Signal[ui.KeyShortcut], fn func()) {
	ui.DynamicOn(func() ui.KeyShortcut { return sig.Get() }, func(k ui.KeyShortcut) {
		if !k.IsZero() {
			ui.Shortcut(k.Mods, k.Key, fn)
		}
	})
}

// openSearch puts /search in the composer with the caret after it, ready
// for the words to find.
func (a *app) openSearch() {
	a.setComposerText("/search ")
}

// setComposerText puts text in the composer, focused with the caret at its
// end, as a picked / command is filled in.
func (a *app) setComposerText(text string) {
	a.slashSel.Set(0)
	if a.field != nil {
		a.field.Focus()
		a.field.ReplaceText(0, len([]rune(a.draft.Peek())), text)
		n := len([]rune(text))
		a.field.SetTextSelection(n, n)
		return
	}
	a.draft.Set(text)
}

// toggleFullScreen switches the window between full screen and windowed; a
// test without a window does nothing.
func (a *app) toggleFullScreen() {
	if a.win != nil {
		a.win.ToggleFullScreen()
	}
}

// readAgentsMD reads the user instructions file; a missing or unreadable
// file reads as empty.
func readAgentsMD(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// saveAgentsMD writes the instructions text to the user instructions file
// %USERPROFILE%\.yy\AGENTS.md, which applies to every chat.
func (a *app) saveAgentsMD() {
	p := a.prefsUI()
	path := a.folderFor(a.cur).userFile()
	if path == "" {
		a.toastSettings(tr("Could not find the yy folder for AGENTS.md.", "找不到用于保存 AGENTS.md 的 yy 文件夹。"))
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		a.toastSettings(tr("Could not save the instructions: ", "无法保存指令：") + err.Error())
		return
	}
	if err := os.WriteFile(path, []byte(p.agentsMD.Peek()), 0o644); err != nil {
		a.toastSettings(tr("Could not save the instructions: ", "无法保存指令：") + err.Error())
		return
	}
	p.agentsPath.Set(path)
	a.toastSettings(tr("Saved instructions: ", "已保存指令：") + path)
}

// toastSettings shows a short message in the window when there is one.
func (a *app) toastSettings(msg string) {
	if a.c != nil && strings.TrimSpace(msg) != "" {
		a.c.Toast(msg)
	}
}
