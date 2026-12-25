package app

import (
	"strconv"
	"strings"
	"time"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/prompt"
	"yy/internal/sandbox"
	"yy/internal/yyhome"
)

// configPath is where the config lives: config.json in the person's yy
// folder, %USERPROFILE%\.yy\config.json.
func configPath() (string, error) {
	return yyhome.Path("config.json")
}

// openSettings fills the form with what the app uses, and shows it.
func (a *app) openSettings() {
	a.settingsQuery.Set("")
	a.resetSettingsBox()
	st := a.settingsState()
	st.editOpen.Set(false)
	st.modelListRev.Set(st.modelListRev.Peek() + 1)
	a.fSTTBase.Set(a.cfg.STT.BaseURL)
	a.fSTTModel.Set(a.cfg.STT.Model)
	a.fSTTKey.Set(a.cfg.STT.APIKey)
	a.fApproval.Set(a.baseMode.String())
	a.fSandbox.Set(a.cfg.sandboxMode().String())
	a.fSandboxNet.Set(sandboxNetworkName(a.cfg.SandboxNetwork))
	a.fSnapKeep.Set(itoa(a.cfg.snapshotKeep()))
	a.fMCPMount.Set(a.cfg.MCP.mountTools())
	a.syncMCPEnabledSignals()
	a.fSkillsProv.Set(a.cfg.Skills.provider())
	a.fMemory.Set(a.cfg.memoryOn())
	a.fToolBrowser.Set(a.cfg.toolGroupOn("browser"))
	a.fToolDesktop.Set(a.cfg.toolGroupOn("desktop"))
	a.fToolRemote.Set(a.cfg.toolGroupOn("remote"))
	a.fToolScript.Set(a.cfg.toolGroupOn("script"))
	a.fToolInstall.Set(a.cfg.toolGroupOn("install"))
	a.fToolResearch.Set(a.cfg.toolGroupOn("research"))
	a.fToolLibrary.Set(a.cfg.toolGroupOn("library"))
	a.fToolCalls.Set(toolCallsKey(a.cfg.Tools.maxCalls()))
	a.fOpenAtLogin.Set(a.openAtLoginState())
	a.fNotify.Set(a.cfg.notify())
	a.fSound.Set(a.cfg.sound())
	a.fGlass.Set(a.cfg.glassOn())
	a.fTheme.Set(themeMode(a.cfg.Theme))
	a.fLanguage.Set(a.cfg.language())
	a.fReplyStyle.Set(a.cfg.replyStyle())
	a.fRemoteOn.Set(a.cfg.Remote.enabled())
	a.fRemoteListen.Set(a.cfg.Remote.listen())
	a.fRemoteWorkspace.Set(a.cfg.Remote.workspace())
	a.fRemoteTLSCert.Set(strings.TrimSpace(a.cfg.Remote.TLSCert))
	a.fRemoteTLSKey.Set(strings.TrimSpace(a.cfg.Remote.TLSKey))
	a.fRemoteTimeout.Set(itoa(int(a.cfg.Remote.approvalTimeout() / time.Second)))
	a.fRemoteKeepAwake.Set(a.cfg.Remote.keepAwake())
	a.fRemoteRelayURL.Set(a.cfg.Remote.relayURL())
	a.fRemoteRelayToken.Set(a.cfg.Remote.relayToken())
	a.refreshRemoteInfo()
	a.fAutoCheck.Set(a.cfg.checkUpdates())
	a.fSendKey.Set(a.cfg.Shortcuts.sendKey())
	a.fVoiceKey.Set(a.cfg.Shortcuts.voiceKey())
	a.fToggleKey.Set(shortcutOf(a.cfg.Shortcuts.toggleWindowKey()))
	a.fNewChatKey.Set(shortcutOf(a.cfg.Shortcuts.newChatKey()))
	a.fStopKey.Set(shortcutOf(a.cfg.Shortcuts.stopKey()))
	a.openPrefs()
	a.refreshUsage()
	// The general page shows the updater's state: ask the feed quietly so
	// it is current whenever the dialog opens.
	a.checkForUpdates(false)
	a.open.Set(true)
}

// openSettingsOn shows the settings at a page.
func (a *app) openSettingsOn(tab int) {
	a.settingsTab.Set(tab)
	if tab == settingsSecurityTab {
		a.securityTab.Set(securityPolicyTab)
	}
	a.openSettings()
}

// saveSettings keeps what the dialog holds, and restarts the conversation
// under it.
func (a *app) saveSettings() {
	keep, ok := snapshotKeepForm(a.fSnapKeep.Peek())
	if !ok {
		if a.c != nil {
			a.c.Toast(tr("Snapshots kept must be a whole number from 1 to 100.", "保留快照数必须是 1 到 100 的整数。"))
		}
		return
	}
	a.cfgMu.Lock()
	a.cfg.STT.BaseURL = strings.TrimSpace(a.fSTTBase.Peek())
	a.cfg.STT.Model = strings.TrimSpace(a.fSTTModel.Peek())
	a.cfg.STT.APIKey = strings.TrimSpace(a.fSTTKey.Peek())
	a.cfg.Theme = themeName(a.fTheme.Peek())
	a.cfg.Language = (config{Language: a.fLanguage.Peek()}).language()
	a.cfg.ReplyStyle = prompt.NormalizeStyle(a.fReplyStyle.Peek())
	autoCheck := a.fAutoCheck.Peek()
	a.cfg.CheckUpdates = &autoCheck
	a.cfg.Shortcuts.Send = (shortcutConfig{Send: a.fSendKey.Peek()}).sendKey()
	a.cfg.Shortcuts.Voice = (shortcutConfig{Voice: a.fVoiceKey.Peek()}).voiceKey()
	a.cfg.Shortcuts.ToggleWindow = shortcutValue(a.cfg.Shortcuts.ToggleWindow,
		a.cfg.Shortcuts.toggleWindowKey(), a.fToggleKey.Peek())
	a.cfg.Shortcuts.NewChat = shortcutValue(a.cfg.Shortcuts.NewChat,
		a.cfg.Shortcuts.newChatKey(), a.fNewChatKey.Peek())
	a.cfg.Shortcuts.Stop = shortcutValue(a.cfg.Shortcuts.Stop,
		a.cfg.Shortcuts.stopKey(), a.fStopKey.Peek())
	mode := approval.ParseMode(a.fApproval.Peek())
	if mode == approval.Unsafe {
		mode = approval.Default
	}
	// A change to the approval or sandbox mode picked here applies at once,
	// even while the session-only unsafe mode is on: keeping unsafe would
	// save the choice but go on running in unsafe until the next start.
	modeChanged := mode != a.baseMode
	sandboxMode := sandbox.ParseMode(a.fSandbox.Peek())
	sandboxChanged := sandboxMode != a.cfg.sandboxMode()
	a.cfg.Approval = mode.String()
	a.baseMode = mode
	a.cfg.Sandbox = sandboxMode.String()
	a.cfg.SandboxNetwork = sandboxNetworkName(a.fSandboxNet.Peek())
	if a.mode() != approval.Unsafe || modeChanged || sandboxChanged {
		a.approval.Set(int(mode))
		if a.win != nil {
			a.win.SetTitle(a.windowTitle())
		}
	}
	a.cfg.Snapshot.KeepTurns = keep
	mount := a.fMCPMount.Peek()
	a.cfg.MCP.MountTools = &mount
	a.saveMCPSwitches()
	prov := a.fSkillsProv.Peek()
	a.cfg.Skills.Provider = &prov
	memOn := a.fMemory.Peek()
	a.cfg.Tools.Memory = &memOn
	a.cfg.Memory.Enabled = &memOn
	browserOn := a.fToolBrowser.Peek()
	a.cfg.Tools.Browser = &browserOn
	desktopOn := a.fToolDesktop.Peek()
	a.cfg.Tools.Desktop = &desktopOn
	remoteOn := a.fToolRemote.Peek()
	a.cfg.Tools.Remote = &remoteOn
	scriptOn := a.fToolScript.Peek()
	a.cfg.Tools.Script = &scriptOn
	installOn := a.fToolInstall.Peek()
	a.cfg.Tools.Install = &installOn
	researchOn := a.fToolResearch.Peek()
	a.cfg.Tools.Research = &researchOn
	libraryOn := a.fToolLibrary.Peek()
	a.cfg.Tools.Library = &libraryOn
	// The budget drop-down: a tier other than the default is written out,
	// the default clears the field, and Unlimited writes -1.
	switch a.fToolCalls.Peek() {
	case toolCallsKey(toolCallsUnlimited):
		a.cfg.Tools.MaxCallsPerTurn = toolCallsUnlimited
	case toolCallsKey(DefaultToolCallsPerTurn), "":
		a.cfg.Tools.MaxCallsPerTurn = 0
	default:
		if n, err := strconv.Atoi(a.fToolCalls.Peek()); err == nil && n > 0 {
			a.cfg.Tools.MaxCallsPerTurn = n
		}
	}
	onLogin := a.fOpenAtLogin.Peek()
	a.cfg.OpenAtLogin = &onLogin
	notifyOn := a.fNotify.Peek()
	a.cfg.Notify = &notifyOn
	soundOn := a.fSound.Peek()
	a.cfg.Sound = &soundOn
	glassOn := a.fGlass.Peek()
	a.cfg.Glass = &glassOn
	remoteAccessOn := a.fRemoteOn.Peek()
	a.cfg.Remote.Enabled = &remoteAccessOn
	a.cfg.Remote.Listen = strings.TrimSpace(a.fRemoteListen.Peek())
	a.cfg.Remote.Workspace = strings.TrimSpace(a.fRemoteWorkspace.Peek())
	a.cfg.Remote.TLSCert = strings.TrimSpace(a.fRemoteTLSCert.Peek())
	a.cfg.Remote.TLSKey = strings.TrimSpace(a.fRemoteTLSKey.Peek())
	remoteKeepAwake := a.fRemoteKeepAwake.Peek()
	a.cfg.Remote.KeepAwake = &remoteKeepAwake
	a.cfg.Remote.RelayURL = strings.TrimSpace(a.fRemoteRelayURL.Peek())
	a.cfg.Remote.RelayToken = strings.TrimSpace(a.fRemoteRelayToken.Peek())
	if secs, err := strconv.Atoi(strings.TrimSpace(a.fRemoteTimeout.Peek())); err == nil {
		if secs < 0 {
			secs = 0
		}
		if secs > 0 && secs < 60 {
			secs = 60
		}
		if secs > 900 {
			secs = 900
		}
		a.cfg.Remote.ApprovalTimeoutSeconds = &secs
	}
	a.savePrefs(&a.cfg)
	cfg := a.cfg.synced()
	a.cfg = cfg
	a.cfgMu.Unlock()
	a.applyModelState(cfg)
	a.open.Set(false)
	if err := saveAuthForConfig(cfg); err != nil {
		applog.Printf("auth.json not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the API key: ", "无法保存 API 密钥：") + err.Error())
		}
		return
	}
	if err := a.cfg.save(); err != nil {
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return
	}
	if err := a.applyOpenAtLogin(); err != nil {
		applog.Printf("open at login not changed: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not change the startup setting: ", "无法修改开机启动设置：") + err.Error())
		}
		return
	}
	a.voiceHotkey.Set(a.cfg.Shortcuts.voiceKey())
	// The system-wide keys follow the settings: a new voice key takes over
	// at once, and a key that could not be registered is named below.
	a.applyGlobalShortcuts()
	// A language change makes the view again in the new language.
	if lang := a.cfg.language(); a.lang.Peek() != lang {
		setInterfaceLanguage(lang)
		a.lang.Set(lang)
		a.refreshTray()
	}
	if a.c != nil {
		a.applyTheme()
	}
	a.applyRemote(a.cfgCopy())
	if a.c == nil {
		return
	}
	if len(a.shortcutIssues.Peek()) > 0 {
		a.c.Toast(tr("Saved. Some system-wide shortcuts could not be registered; see the General page.", "已保存。部分全局快捷键无法注册，请查看通用页。"))
		return
	}
	if a.cfg.APIKey == "" {
		a.c.Toast(tr("Saved. Add an API key in the settings to talk to a model.", "已保存。请在设置中填写 API 密钥后开始对话。"))
		return
	}
	a.c.Toast(tr("Saved. yy now asks ", "已保存。yy 现在使用 ") + a.cfg.modelLabel())
}

// saveMCPSwitches copies the per-server switches onto the config: enabling
// clears the field (a missing value means on), disabling writes false.
func (a *app) saveMCPSwitches() {
	for name, sig := range a.fMCPEnabled {
		srv, ok := a.cfg.MCPServers[name]
		if !ok {
			continue
		}
		on := sig.Peek()
		if on == srv.EnabledOn() {
			continue
		}
		if on {
			srv.Enabled = nil
		} else {
			off := false
			srv.Enabled = &off
		}
		a.cfg.MCPServers[name] = srv
	}
}
