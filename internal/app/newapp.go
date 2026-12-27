package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/platform"
	"yy/internal/remote"
	"yy/internal/transcript"
)

func newApp(cfg config) *app {
	cfg.normalizeModels()
	approval.SetPIIGuard(cfg.piiGuard())
	baseMode := approval.ParseMode(cfg.Approval)
	if baseMode == approval.Unsafe {
		// Unsafe is a session switch only: a config naming it starts in the
		// default mode.
		baseMode = approval.Default
	}
	// The window opens where it was left: the widths of the chat list and
	// the panel, which tool the panel showed, and whether each was open.
	layout := cfg.Window.Normalized()
	a := &app{
		cfg:              cfg,
		model:            &model{cfg: cfg},
		convs:            ui.NewSignalFunc[[]*conversation](nil, nil),
		active:           ui.NewSignal(0),
		sidebar:          ui.NewSignal(!layout.SidebarClosed),
		sidebarW:         ui.NewSignal(layout.SidebarWidth),
		projects:         ui.NewSignalFunc[[]*project](nil, nil),
		projID:           ui.NewSignal(0),
		chats:            ui.NewSignalFunc[[]*conversation](nil, nil),
		projectsOpen:     ui.NewSignal(true),
		chatsOpen:        ui.NewSignal(true),
		chatFilter:       ui.NewSignal(""),
		chatFilterFocus:  ui.NewSignal(false),
		renameOpen:       ui.NewSignal(false),
		renameText:       ui.NewSignal(""),
		convRenameOpen:   ui.NewSignal(false),
		convRenameText:   ui.NewSignal(""),
		turns:            ui.NewSignalFunc[[]*turn](nil, nil),
		draft:            ui.NewSignal(""),
		composerH:        ui.NewSignal(float32(0)),
		slashSel:         ui.NewSignal(0),
		editID:           ui.NewSignal(0),
		editText:         ui.NewSignal(""),
		busy:             ui.NewSignal(false),
		now:              ui.NewSignal(time.Now()),
		history:          transcript.NewProvider(),
		shots:            newShotStore(),
		trustOpen:        ui.NewSignal(false),
		trustPath:        ui.NewSignal(""),
		voiceOn:          ui.NewSignal(false),
		planMode:         ui.NewSignal(false),
		grillMode:        ui.NewSignal(false),
		fSTTBase:         ui.NewSignal(cfg.STT.BaseURL),
		fSTTModel:        ui.NewSignal(cfg.STT.Model),
		fSTTKey:          ui.NewSignal(cfg.STT.APIKey),
		voiceAsk:         &voiceAsk{open: ui.NewSignal(false), url: ui.NewSignal("")},
		sshOpen:          ui.NewSignal(false),
		sshHost:          ui.NewSignal(""),
		sshIdentity:      ui.NewSignal(""),
		modelName:        ui.NewSignal(cfg.modelLabel()),
		approval:         ui.NewSignal(int(baseMode)),
		baseMode:         baseMode,
		toolsOnly:        ui.NewSignal(false),
		remembered:       map[string]bool{},
		askState:         newAskState(baseMode),
		rules:            newRuleForm(),
		guard:            newGuardForm(),
		userAskOpen:      ui.NewSignal(false),
		userAskQuestion:  ui.NewSignal(""),
		userAskOptions:   ui.NewSignalFunc[[]askOption](nil, nil),
		userAskMulti:     ui.NewSignal(false),
		userAskCustom:    ui.NewSignal(""),
		userAskPicked:    ui.NewSignalFunc[[]int](nil, nil),
		userAskCollapsed: ui.NewSignal(false),
		userAskIndex:     ui.NewSignal(0), userAskTotal: ui.NewSignal(1),
		speaking:     ui.NewSignal(0),
		copied:       ui.NewSignal(0),
		speak:        platform.SpeakFunc,
		queued:       ui.NewSignalFunc[[]queuedMsg](nil, nil),
		queueFolded:  ui.NewSignal(false),
		bgTasks:      ui.NewSignalFunc[[]bgTask](nil, nil),
		quitter:      func() { mygo.App.Quit() },
		navOpen:      ui.NewSignal(false),
		navHover:     ui.NewSignal(0),
		panel:        ui.NewSignal(layout.PanelOpen),
		panelW:       ui.NewSignal(layout.PanelWidth),
		panelTab:     ui.NewSignal(layout.PanelTabIndex()),
		sidePane:     newSidePane(),
		layout:       layout,
		webAddr:      ui.NewSignal(""),
		webOn:        ui.NewSignal(false),
		webNote:      ui.NewSignal(""),
		previewAddr:  ui.NewSignal(""),
		previewOn:    ui.NewSignal(false),
		previewNote:  ui.NewSignal(""),
		dirPath:      ui.NewSignal(""),
		entries:      ui.NewSignalFunc[[]fsEntry](nil, nil),
		dirNote:      ui.NewSignal(""),
		terms:        ui.NewSignalFunc[[]*terminalTab](nil, nil),
		termSel:      ui.NewSignal(0),
		termNote:     ui.NewSignal(""),
		docPath:      ui.NewSignal(""),
		docText:      ui.NewSignal(""),
		docView:      ui.NewSignal(0),
		docDirty:     ui.NewSignal(false),
		docTabs:      ui.NewSignalFunc[[]*docTab](nil, nil),
		docSel:       ui.NewSignal(0),
		docCloseOpen: ui.NewSignal(false),
		docCloseName: ui.NewSignal(""),
		docEd:        &editor.State{Buffer: editor.NewBuffer(""), SoftWrap: true, Label: "Editor"},
		docImg:       ui.NewSignal[*ui.Bitmap](nil),
		docZoom:      ui.NewSignal(0),
		atts:         ui.NewSignalFunc[[]*attachment](nil, nil),
		atRef:        &atRefState{sel: ui.NewSignal(0)},
		diffChanges:  ui.NewSignalFunc[[]diffChange](nil, nil),
		diffSel:      ui.NewSignal(""),
		diffLayout:   ui.NewSignal(diffUnifiedLayout),
		diffRev:      ui.NewSignal(0),
		diffGit:      ui.NewSignal(gitDiffSelection{}),
		diffNote:     ui.NewSignal(""),
		open:         ui.NewSignal(false),
		settingsUI:   newSettingsState(),
		settingsTab:  ui.NewSignal(settingsGeneralTab), securityTab: ui.NewSignal(securityPolicyTab),
		settingsQuery:     ui.NewSignal(""),
		updateVer:         ui.NewSignal(""),
		updateNotes:       ui.NewSignal(""),
		updateNote:        ui.NewSignal(""),
		updateBusy:        ui.NewSignal(false),
		fTheme:            ui.NewSignal(themeMode(cfg.Theme)),
		fLanguage:         ui.NewSignal(cfg.language()),
		fReplyStyle:       ui.NewSignal(cfg.replyStyle()),
		fAutoCheck:        ui.NewSignal(cfg.checkUpdates()),
		lang:              ui.NewSignal(cfg.language()),
		fApproval:         ui.NewSignal(baseMode.String()),
		fSandbox:          ui.NewSignal(cfg.sandboxMode().String()),
		fSandboxNet:       ui.NewSignal(sandboxNetworkName(cfg.SandboxNetwork)),
		fSnapKeep:         ui.NewSignal(itoa(cfg.snapshotKeep())),
		fMCPMount:         ui.NewSignal(cfg.MCP.mountTools()),
		fMCPEnabled:       mcpEnabledSignals(cfg.MCPServers),
		fSkillsProv:       ui.NewSignal(cfg.Skills.provider()),
		fMemory:           ui.NewSignal(cfg.memoryOn()),
		fToolBrowser:      ui.NewSignal(cfg.toolGroupOn("browser")),
		fToolDesktop:      ui.NewSignal(cfg.toolGroupOn("desktop")),
		fToolRemote:       ui.NewSignal(cfg.toolGroupOn("remote")),
		fToolInstall:      ui.NewSignal(cfg.toolGroupOn("install")),
		fToolResearch:     ui.NewSignal(cfg.toolGroupOn("research")),
		fToolLibrary:      ui.NewSignal(cfg.toolGroupOn("library")),
		fToolCalls:        ui.NewSignal(toolCallsKey(cfg.Tools.maxCalls())),
		fOpenAtLogin:      ui.NewSignal(cfg.openAtLogin()),
		fNotify:           ui.NewSignal(cfg.notify()),
		fSound:            ui.NewSignal(cfg.sound()),
		fGlass:            ui.NewSignal(cfg.glassOn()),
		fCompactOn:        ui.NewSignal(cfg.Compaction.enabled()),
		fCompactPct:       ui.NewSignal(float64(cfg.Compaction.threshold())),
		fCtxStop:          ui.NewSignal(float64(contextStopForConfig(cfg))),
		fEffort:           ui.NewSignal(cfg.ReasoningEffort),
		fSendKey:          ui.NewSignal(cfg.Shortcuts.sendKey()),
		fVoiceKey:         ui.NewSignal(cfg.Shortcuts.voiceKey()),
		fToggleKey:        ui.NewSignal(shortcutOf(cfg.Shortcuts.toggleWindowKey())),
		fNewChatKey:       ui.NewSignal(shortcutOf(cfg.Shortcuts.newChatKey())),
		fStopKey:          ui.NewSignal(shortcutOf(cfg.Shortcuts.stopKey())),
		fRemoteOn:         ui.NewSignal(cfg.Remote.enabled()),
		fRemoteListen:     ui.NewSignal(cfg.Remote.listen()),
		fRemoteWorkspace:  ui.NewSignal(cfg.Remote.workspace()),
		fRemoteTLSCert:    ui.NewSignal(strings.TrimSpace(cfg.Remote.TLSCert)),
		fRemoteTLSKey:     ui.NewSignal(strings.TrimSpace(cfg.Remote.TLSKey)),
		fRemoteTimeout:    ui.NewSignal(itoa(int(cfg.Remote.approvalTimeout() / time.Second))),
		fRemoteKeepAwake:  ui.NewSignal(cfg.Remote.keepAwake()),
		fRemoteRelayURL:   ui.NewSignal(cfg.Remote.relayURL()),
		fRemoteRelayToken: ui.NewSignal(cfg.Remote.relayToken()),
		remoteInfo:        ui.NewSignal(""),
		remoteDevices:     ui.NewSignalFunc([]remote.Device(nil), nil),
		remoteUI:          newRemoteForm(),
		voiceHotkey:       ui.NewSignal(cfg.Shortcuts.voiceKey()),
		shortcutIssues:    ui.NewSignalFunc([]shortcutIssue(nil), nil),
		approvals:         ui.NewSignalFunc(loadApprovalRecords(), nil),
		hooksRev:          ui.NewSignal(0),
		usageRows:         ui.NewSignalFunc([]usageRow(nil), nil),
		usageMetrics:      ui.NewSignalFunc(usageMetrics{}, nil),
		ctxOpen:           ui.NewSignal(false),
		ctxDetail:         ui.NewSignal(""),
		trajOpen:          ui.NewSignal(false),
		trajScroll:        ui.NewScrollState(),
		ctxWin:            ui.NewSignal(cfg.contextWindow()),
		ctxRev:            ui.NewSignal(0),
		todos:             ui.NewSignalFunc([]todoItem(nil), nil),
		todoOpen:          ui.NewSignal(false),
	}
	a.tables = newTableHub(a)
	a.model.window.Store(int64(cfg.contextWindow()))
	setInterfaceLanguage(cfg.language())
	a.ctxUsage = ui.NewMemoFunc(a.contextUsage, equalContextUsage)
	if bmp, err := ui.DecodeBitmapScaled(logoPNG, 128); err == nil {
		a.logo = bmp
	}
	// The explorer opens at home: the folder the user knows best.
	a.loadDir(homeDir())
	// The projects the config kept, and the chats already made for them.
	a.loadProjects(cfg)
	if events := hookedEvents(cfg.Hooks); len(events) > 0 {
		a.auditWithSession("", audit.TypeHook, "", "enabled", auditHookLine(events))
	}
	// The chats kept on disk come back first; the window opens on the newest
	// of them, or on a fresh one when there are none.
	a.restoreSessions()
	if convs := a.convs.Peek(); len(convs) > 0 {
		a.openConversationNow(convs[0])
	} else {
		a.cur = a.newConversation()
		a.active.Set(a.cur.id)
	}
	a.refreshHandoverCard()
	a.loadSchedulesAtStart()
	// A remote server the config kept enabled starts with the window.
	if cfg.Remote.enabled() {
		a.applyRemote(cfg)
	}
	return a.withMidTurnCompaction()
}
