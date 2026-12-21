package app

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"yy/internal/platform"
	"yy/internal/remote"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/audiocapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/resilience"
	"yy/internal/transcript"
)

// app is the window's state: the conversation, the composer, and what the
// agent is doing.
type app struct {
	cfg config
	// cfgMu guards cfg between the window (which changes it) and a run's
	// goroutine (which reads a snapshot with cfgCopy).
	cfgMu sync.RWMutex
	c     *ui.Context
	model model
	// Updates posted before the window context exists wait in a bounded
	// backlog (oldest dropped first) and run in order once it is ready, so a
	// run started early never has its updates silently lost.
	postMu      sync.Mutex
	postBacklog []func()
	postDropped int

	// The chats, the one on show, and the list of them.
	convs    *ui.Signal[[]*conversation]
	active   *ui.Signal[int]
	sidebar  *ui.Signal[bool]
	sidebarW *ui.Signal[float32]
	cur      *conversation
	convSeq  int
	running  int
	// The finished turns waiting for their chat to sit idle before they are
	// written to the task work log, keyed by chat id (autoworklog.go).
	autoMu      sync.Mutex
	autoPending map[int]*autoWorklogCand
	autoClosed  bool

	// The projects, the one the window is in, and the chats the list shows
	// of it.
	projects     *ui.Signal[[]*project]
	projID       *ui.Signal[int]
	chats        *ui.Signal[[]*conversation]
	projSeq      int
	projectsOpen *ui.Signal[bool]
	chatsOpen    *ui.Signal[bool]

	// The dialogs that name a project and a chat.
	renameOpen     *ui.Signal[bool]
	renameText     *ui.Signal[string]
	renameFor      *project
	convRenameOpen *ui.Signal[bool]
	convRenameText *ui.Signal[string]
	convRenameFor  *conversation

	turns *ui.Signal[[]*turn]
	draft *ui.Signal[string]
	// slashSel is the item of the / menu the keyboard has selected.
	slashSel *ui.Signal[int]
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
	// shots holds the pictures tools took until the model's next step sees
	// them as images.
	shots *shotStore
	// toolGroups remembers which MCP server group request_tools unlocked in
	// each chat for the current turn.
	toolGroups toolGroupState

	// The trust question of a folder, asked the first time a message is sent
	// in it, and the message that waits for the answer.
	trustOpen *ui.Signal[bool]
	// Voice input: whether a recording is on, the session recording, and an
	// optional audio backend (set in tests).
	voiceOn      *ui.Signal[bool]
	voice        *voiceSession
	voiceBackend audiocapture.Backend
	fSTTBase     *ui.Signal[string]
	fSTTModel    *ui.Signal[string]
	fSTTKey      *ui.Signal[string]
	voiceAsk     *voiceAsk
	// planMode is the session-only read-only plan mode: only read tools are
	// mounted and the prompt asks for a plan, no edits or commands.
	planMode *ui.Signal[bool]
	// grillMode is the session-only interview mode of /grill-me: only read
	// tools are mounted and the model grills the person about a plan one
	// round of questions at a time instead of carrying it out.
	grillMode *ui.Signal[bool]
	// The SSH terminal dialog: whether it is open, the host and an optional
	// identity file.
	sshOpen     *ui.Signal[bool]
	sshHost     *ui.Signal[string]
	sshIdentity *ui.Signal[string]
	trustPath   *ui.Signal[string]
	trustProj   *project
	trustText   string

	// The selectors of the composer, and the approval dialog. approval holds
	// the effective mode; baseMode is the one the config file holds, which
	// comes back when the session-only unsafe mode ends.
	modelName *ui.Signal[string]
	approval  *ui.Signal[int]
	baseMode  approval.Mode
	// toolsOnly is the session-only switch of /tools: only the basic tools
	// are mounted. remembered holds the tools the person chose not to
	// be asked about again in this session; rememberedMu guards it, since the
	// window writes it and a run's approval middleware reads it.
	toolsOnly    *ui.Signal[bool]
	remembered   map[string]bool
	rememberedMu sync.RWMutex
	// resilience tunes tool retries and the circuit breaker; the zero value
	// uses the defaults (1s/5s/30s backoff, breaker after 3 failures for 60s).
	resilience resilience.Policy
	askOpen    *ui.Signal[bool]
	// askName is the call's one-line label for the approval log; askHead,
	// askBody and askWhere are what the dialog shows instead: what the call
	// will do in plain words, the command or address it runs, and where a
	// file lands. askMeta names the tool and the mode.
	askName  *ui.Signal[string]
	askHead  *ui.Signal[string]
	askBody  *ui.Signal[string]
	askWhere *ui.Signal[string]
	askMeta  *ui.Signal[string]
	// askMode is the approval mode the dialog names, askScope the chosen
	// authorization (once, this session, always), and askRememberable whether
	// remembering for the session applies to this call. askRisk is the call's
	// risk tier: medium calls preselect "don't ask again" for the session,
	// high calls start at "only this once".
	askMode         *ui.Signal[string]
	askScope        *ui.Signal[int]
	askRememberable *ui.Signal[bool]
	askRisk         *ui.Signal[approval.Risk]
	// askWhy is the reason an Ask carries (a sandbox rule, say); askKey is
	// the call-level key the session remember stores, and askAlwaysable
	// whether a persistent rule applies.
	askWhy                 *ui.Signal[string]
	askKey                 *ui.Signal[string]
	askAlwaysable          *ui.Signal[bool]
	askRulePath, askRuleOp string
	askTool, askArgs       string
	askReply               chan approval.Answer
	// rules and guard are the form and refresh state of the rules and guard lists.
	rules ruleForm
	guard guardForm
	// The question dialog of ask_user: the question, its options, the answer
	// field, and the channel its answer goes back on.
	userAskOpen      *ui.Signal[bool]
	userAskQuestion  *ui.Signal[string]
	userAskOptions   *ui.Signal[[]string]
	userAskCustom    *ui.Signal[string]
	userAskPicked    *ui.Signal[[]int]
	userAskCollapsed *ui.Signal[bool]
	// The reply being read aloud (its turn id, 0 for none), how to stop it,
	// and the function that starts a reading (platform.SpeakFunc; tests
	// replace it).
	speaking *ui.Signal[int]
	// copied is the id of the reply whose copy button just showed its
	// check mark (0 for none), cleared again after a moment.
	copied       *ui.Signal[int]
	speechStop   func()
	speechDone   <-chan struct{}
	speak        func(string) (func(), <-chan struct{}, error)
	userAskReply chan askReply
	// queued is the current chat's list of messages typed while its run was
	// in flight; the conversation keeps the truth, this mirrors it.
	queued *ui.Signal[[]queuedMsg]
	// dead is the unfinished-actions panel above the composer (deadletter.go);
	// its zero value is ready to use.
	dead deadPanel
	// wt is the worktree dialog's state (worktreedialog.go); its zero value
	// is ready to use.
	wt wtDialog
	// evalNoOSSandbox skips the OS-level shell sandbox in golden runs started
	// from a low-integrity process, where the sandbox probe cannot label
	// files; the in-process file sandbox and the red lines still apply.
	evalNoOSSandbox bool
	// evalShell names the shell golden runs prefer when set (bash at low
	// integrity, where starting the packaged shell breaks later temp folder
	// creation in this process); empty keeps the default order.
	evalShell string
	// The local background commands started with bash_async: taskMu guards
	// the registry, which the agent's goroutine and the window both reach;
	// bgTasks is the copy the strip above the composer shows.
	taskMu   sync.Mutex
	taskSeq  int
	taskList []*bgTask
	bgTasks  *ui.Signal[[]bgTask]
	// Scheduled prompts (schedules.go): the loaded list, the chats reused by
	// same-chat schedules, and the poll goroutine's stop channel.
	schedules  []schedule
	schedChats map[int]int
	schedStop  chan struct{}
	// quitter leaves the app; /exit calls it, and a test replaces it.
	quitter func()

	// The panel of questions at the thread's right edge, and the question
	// the pointer rests on (0 when none), shared by the rail and the panel
	// so the mark and the row light up together.
	navOpen  *ui.Signal[bool]
	navHover *ui.Signal[int]
	navSeq   int

	// The panel at the window's right: whether it shows, how wide, and the
	// tool of it on show.
	panel    *ui.Signal[bool]
	panelW   *ui.Signal[float32]
	panelTab *ui.Signal[int]
	// The layout as the window last saw it, and the timer that writes it
	// to config.json once it stops changing. rememberLayout is set once
	// the window exists, so a test's app never writes the person's config.
	layout         windowConfig
	rememberLayout bool
	layoutMu       sync.Mutex
	layoutTimer    *time.Timer

	// The page the panel's browser shows, made the first time an address
	// opens, and what went wrong when it could not. The agent's browser tools
	// reach it from their own goroutine, so webMu guards the field and
	// webMakeMu serializes making the view.
	browser   *mygo.WebView
	webMaking bool
	webMu     sync.Mutex
	webMakeMu sync.Mutex
	webAddr   *ui.Signal[string]
	webOn     *ui.Signal[bool]
	webNote   *ui.Signal[string]

	// The untrusted preview page artifact cards open in: a web view of its
	// own, so a page the model wrote cannot reach the app's Go methods or the
	// browser's trusted origin.
	preview        *mygo.WebView
	previewMaking  bool
	previewPending string
	previewMu      sync.Mutex
	previewMakeMu  sync.Mutex
	previewAddr    *ui.Signal[string]
	previewOn      *ui.Signal[bool]
	previewNote    *ui.Signal[string]

	// The folder the explorer shows, and its entries.
	dirPath *ui.Signal[string]
	entries *ui.Signal[[]fsEntry]
	dirNote *ui.Signal[string]

	// The terminal panel: the terminals open, the one on show, what went
	// wrong starting one, and the terminal to give the keyboard to when
	// the view is made next.
	terms     *ui.Signal[[]*terminalTab]
	termSel   *ui.Signal[int]
	termNote  *ui.Signal[string]
	termSeq   int
	focusTerm int

	// The document the editor shows: its path, text, view and whether it
	// has changed since it was opened or saved. docEd edits the text with
	// mygo's code editor; docText mirrors it for saving and Markdown preview.
	docPath  *ui.Signal[string]
	docText  *ui.Signal[string]
	docView  *ui.Signal[int]
	docDirty *ui.Signal[bool]
	// The editor's open files as tabs, the one on show, and the dialog that
	// asks before closing a tab with unsaved changes.
	docTabs      *ui.Signal[[]*docTab]
	docSel       *ui.Signal[int]
	docSeq       int
	docCloseOpen *ui.Signal[bool]
	docCloseName *ui.Signal[string]
	docCloseFor  *docTab
	docCloseThen func()
	docEd        *editor.State
	// docImg is the image the editor panel previews, nil for a text document.
	// docZoom is its zoom in percent of its own size, 0 when fitted to the panel.
	docImg  *ui.Signal[*ui.Bitmap]
	docZoom *ui.Signal[int]
	// The composer's pasted images and the @ file menu's state.
	atts  *ui.Signal[[]*attachment]
	atRef *atRefState

	// The Diff tab: the file changes kept for the chat on show, newest
	// first, the one selected (a history entry's id), the layout it shows
	// in (unified or split), and a counter bumped whenever the changes are
	// read again, so the viewer is made anew with the new texts. diffState
	// is the viewer on show, nil when the tab has none.
	diffChanges *ui.Signal[[]diffChange]
	diffSel     *ui.Signal[string]
	diffLayout  *ui.Signal[int]
	diffRev     *ui.Signal[int]
	diffState   *editor.DiffState

	// The settings dialog and its fields.
	open                     *ui.Signal[bool]
	settingsTab, securityTab *ui.Signal[int]
	// settingsQuery is the settings search box: what is typed filters the
	// settings index into the results beside the page.
	settingsQuery *ui.Signal[string]
	// The updates page: the version a check found, its release notes, the
	// line of status under them, and whether a check or an install is
	// under way. updatePending is the update installUpdate installs.
	updateVer     *ui.Signal[string]
	updateNotes   *ui.Signal[string]
	updateNote    *ui.Signal[string]
	updateBusy    *ui.Signal[bool]
	updateMu      sync.Mutex
	updatePending *pendingUpdate
	fBase         *ui.Signal[string]
	fKey          *ui.Signal[string]
	fModel        *ui.Signal[string]
	fTheme        *ui.Signal[int]
	fLanguage     *ui.Signal[string]
	fReplyStyle   *ui.Signal[string]
	fAutoCheck    *ui.Signal[bool]
	// lang is the interface language in force: the view is made again as it
	// changes, so every string follows it.
	lang                           *ui.Signal[string]
	fProvider                      *ui.Signal[string]
	fApproval, fSandbox, fSnapKeep *ui.Signal[string]
	fSandboxNet                    *ui.Signal[string]
	fMCPMount                      *ui.Signal[bool]
	// fMCPEnabled is one switch per configured MCP server; a server missing
	// from the map is switched on.
	fMCPEnabled                   map[string]*ui.Signal[bool]
	fSkillsProv                   *ui.Signal[bool]
	fMemory                       *ui.Signal[bool]
	fToolBrowser, fToolDesktop    *ui.Signal[bool]
	fToolRemote, fToolScript      *ui.Signal[bool]
	fToolInstall, fToolResearch   *ui.Signal[bool]
	fOpenAtLogin, fNotify, fSound *ui.Signal[bool]
	fGlass                        *ui.Signal[bool]
	fCompactOn                    *ui.Signal[bool]
	fCompactPct                   *ui.Signal[float64]
	// fCtxStop is the context size slider of the context panel (an index
	// into contextSizeStops); fEffort is its reasoning effort drop-down
	// (empty leaves the choice to the model).
	fCtxStop                          *ui.Signal[float64]
	fEffort                           *ui.Signal[string]
	fSendKey                          *ui.Signal[string]
	fVoiceKey                         *ui.Signal[string]
	fToggleKey, fNewChatKey, fStopKey *ui.Signal[ui.KeyShortcut]
	// The remote-control settings card and the running remote server.
	remoteMu sync.Mutex
	// remoteCardMu serializes writes to the card's signals (and the locked
	// read remoteCard): server and relay callbacks refresh the card from
	// their own goroutines when there is no window, where they can meet the
	// caller that started them.
	remoteCardMu      sync.Mutex
	remote            *remote.Server
	remoteQueued      map[int]*remoteQueued
	fRemoteOn         *ui.Signal[bool]
	fRemoteListen     *ui.Signal[string]
	fRemoteWorkspace  *ui.Signal[string]
	fRemoteTLSCert    *ui.Signal[string]
	fRemoteTLSKey     *ui.Signal[string]
	fRemoteTimeout    *ui.Signal[string]
	fRemoteKeepAwake  *ui.Signal[bool]
	fRemoteRelayURL   *ui.Signal[string]
	fRemoteRelayToken *ui.Signal[string]
	remoteRelay       *remoteRelayState
	remoteInfo        *ui.Signal[string]
	remoteDevices     *ui.Signal[[]remote.Device]
	remoteUI          remoteForm
	sel               selectionState
	// voiceHotkey is the voice shortcut in force; Save sets it.
	voiceHotkey *ui.Signal[string]
	// approvals is the approval log, newest first.
	approvals *ui.Signal[[]approvalRecord]
	// hooksRev changes when the person confirms hooks.json.
	hooksRev *ui.Signal[int]
	// usageRows is the token use of every chat, loaded when the usage page
	// opens: the chats that used the most first.
	usageRows *ui.Signal[[]usageRow]
	// usageMetrics is the four discipline metrics, loaded with usageRows.
	usageMetrics *ui.Signal[usageMetrics]
	// dialogCallID is the call the approval dialog is asking about, so the
	// log records it once. The agent's goroutine reads it as well.
	dialogMu     sync.Mutex
	dialogCallID string

	// ctxOpen is the context usage panel under the composer, which holds
	// the auto-compact switch and slider. ctxUsage is the measured usage the
	// meter and the panel both read: one memo, so a streaming answer does not
	// measure the chat three times a frame.
	ctxOpen  *ui.Signal[bool]
	ctxUsage *ui.Memo[contextUsage]
	// ctxWin is the window in force; the usage memo reads it so a new
	// context size wakes the meter even when the field's text is unchanged.
	ctxWin *ui.Signal[int]
	// ctxStopIdx is the context size stop the config was last set to, so
	// the slider's watch can tell a failed save from a new choice.
	ctxStopIdx int

	// trajOpen shows the run trajectory of trajTurn, opened from the
	// activity strip or a turn's footer; trajScroll keeps the list where
	// the reader left it while the clock ticks the run.
	trajOpen   *ui.Signal[bool]
	trajTurn   *turn
	trajScroll *ui.ScrollState

	// todos is the todo list of the chat on show, from the todo extension
	// provider; todoOpen remembers whether its full list is unfolded.
	todos    *ui.Signal[[]todoItem]
	todoOpen *ui.Signal[bool]

	win  *mygo.Window
	tray *mygo.Tray
	// notifier raises a desktop notification and runs the callback when the
	// person clicks it. It is nil until the window exists; a test sets its
	// own to see what yy would raise.
	notifier func(notice, func())
	// isForeground reports whether the window is on screen with the focus;
	// nil counts as in front.
	isForeground func() bool
	// setOpenAtLogin and openAtLogin reach the system's login item; nil
	// until the window exists (and in a test that does not start mygo).
	setOpenAtLogin func(bool) error
	openAtLogin    func() bool
	// beep plays the system notification sound: what raises a sound while
	// the notification banner is off.
	beep func()
	// The system-wide shortcuts: how mygo's GlobalShortcut is reached, the
	// accelerators yy holds, and the conflicts last seen. A test replaces
	// the functions to see what would be registered.
	registerShortcut   func(acc string, fn func()) error
	unregisterShortcut func(acc string)
	globalRegistered   []string
	shortcutIssues     *ui.Signal[[]shortcutIssue]
	// quitting is set as yy is asked to quit, from the tray or the system:
	// the window then closes for good rather than hiding to the tray.
	quitting bool
	list     *ui.ListElement[*turn, int]
	field    *ui.TextAreaElement
	logo     *ui.Bitmap
	ids      int
	// cancels holds the cancel of the turn in flight in each chat, keyed by
	// the chat's id, so stopping or deleting one chat never cancels another.
	cancels map[int]context.CancelFunc
	ticking bool
	// pinned is whether the thread follows its end: set while it shows the
	// end, cleared when the reader scrolls away from it.
	pinned bool
	// pinPending is a scroll to the end waiting for the next layout.
	pinPending bool
	md         *markdown.Options
}

func newApp(cfg config) *app {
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
		model:            model{cfg: cfg, window: cfg.contextWindow()},
		convs:            ui.NewSignalFunc[[]*conversation](nil, nil),
		active:           ui.NewSignal(0),
		sidebar:          ui.NewSignal(!layout.SidebarClosed),
		sidebarW:         ui.NewSignal(layout.SidebarWidth),
		projects:         ui.NewSignalFunc[[]*project](nil, nil),
		projID:           ui.NewSignal(0),
		chats:            ui.NewSignalFunc[[]*conversation](nil, nil),
		projectsOpen:     ui.NewSignal(true),
		chatsOpen:        ui.NewSignal(true),
		renameOpen:       ui.NewSignal(false),
		renameText:       ui.NewSignal(""),
		convRenameOpen:   ui.NewSignal(false),
		convRenameText:   ui.NewSignal(""),
		turns:            ui.NewSignalFunc[[]*turn](nil, nil),
		draft:            ui.NewSignal(""),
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
		modelName:        ui.NewSignal(cfg.Model),
		approval:         ui.NewSignal(int(baseMode)),
		baseMode:         baseMode,
		toolsOnly:        ui.NewSignal(false),
		remembered:       map[string]bool{},
		askOpen:          ui.NewSignal(false),
		askName:          ui.NewSignal(""),
		askHead:          ui.NewSignal(""),
		askBody:          ui.NewSignal(""),
		askWhere:         ui.NewSignal(""),
		askMeta:          ui.NewSignal(""),
		askMode:          ui.NewSignal(baseMode.Title()),
		askScope:         ui.NewSignal(scopeOnce),
		askRememberable:  ui.NewSignal(true),
		askRisk:          ui.NewSignal(approval.RiskLow),
		askWhy:           ui.NewSignal(""),
		askKey:           ui.NewSignal(""),
		askAlwaysable:    ui.NewSignal(false),
		rules:            newRuleForm(),
		guard:            newGuardForm(),
		userAskOpen:      ui.NewSignal(false),
		userAskQuestion:  ui.NewSignal(""),
		userAskOptions:   ui.NewSignalFunc[[]string](nil, nil),
		userAskCustom:    ui.NewSignal(""),
		userAskPicked:    ui.NewSignalFunc[[]int](nil, nil),
		userAskCollapsed: ui.NewSignal(false),
		speaking:         ui.NewSignal(0),
		copied:           ui.NewSignal(0),
		speak:            platform.SpeakFunc,
		queued:           ui.NewSignalFunc[[]queuedMsg](nil, nil),
		bgTasks:          ui.NewSignalFunc[[]bgTask](nil, nil),
		quitter:          func() { mygo.App.Quit() },
		navOpen:          ui.NewSignal(false),
		navHover:         ui.NewSignal(0),
		panel:            ui.NewSignal(layout.PanelOpen),
		panelW:           ui.NewSignal(layout.PanelWidth),
		panelTab:         ui.NewSignal(layout.PanelTabIndex()),
		layout:           layout,
		webAddr:          ui.NewSignal(""),
		webOn:            ui.NewSignal(false),
		webNote:          ui.NewSignal(""),
		previewAddr:      ui.NewSignal(""),
		previewOn:        ui.NewSignal(false),
		previewNote:      ui.NewSignal(""),
		dirPath:          ui.NewSignal(""),
		entries:          ui.NewSignalFunc[[]fsEntry](nil, nil),
		dirNote:          ui.NewSignal(""),
		terms:            ui.NewSignalFunc[[]*terminalTab](nil, nil),
		termSel:          ui.NewSignal(0),
		termNote:         ui.NewSignal(""),
		docPath:          ui.NewSignal(""),
		docText:          ui.NewSignal(""),
		docView:          ui.NewSignal(0),
		docDirty:         ui.NewSignal(false),
		docTabs:          ui.NewSignalFunc[[]*docTab](nil, nil),
		docSel:           ui.NewSignal(0),
		docCloseOpen:     ui.NewSignal(false),
		docCloseName:     ui.NewSignal(""),
		docEd:            &editor.State{Buffer: editor.NewBuffer(""), SoftWrap: true, Label: "Editor"},
		docImg:           ui.NewSignal[*ui.Bitmap](nil),
		docZoom:          ui.NewSignal(0),
		atts:             ui.NewSignalFunc[[]*attachment](nil, nil),
		atRef:            &atRefState{sel: ui.NewSignal(0)},
		diffChanges:      ui.NewSignalFunc[[]diffChange](nil, nil),
		diffSel:          ui.NewSignal(""),
		diffLayout:       ui.NewSignal(diffUnifiedLayout),
		diffRev:          ui.NewSignal(0),
		open:             ui.NewSignal(false),
		settingsTab:      ui.NewSignal(settingsGeneralTab), securityTab: ui.NewSignal(securityPolicyTab),
		settingsQuery:     ui.NewSignal(""),
		updateVer:         ui.NewSignal(""),
		updateNotes:       ui.NewSignal(""),
		updateNote:        ui.NewSignal(""),
		updateBusy:        ui.NewSignal(false),
		fBase:             ui.NewSignal(cfg.BaseURL),
		fKey:              ui.NewSignal(cfg.APIKey),
		fModel:            ui.NewSignal(cfg.Model),
		fTheme:            ui.NewSignal(themeMode(cfg.Theme)),
		fLanguage:         ui.NewSignal(cfg.language()),
		fReplyStyle:       ui.NewSignal(cfg.replyStyle()),
		fAutoCheck:        ui.NewSignal(cfg.checkUpdates()),
		lang:              ui.NewSignal(cfg.language()),
		fProvider:         ui.NewSignal(cfg.provider()),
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
		fToolScript:       ui.NewSignal(cfg.toolGroupOn("script")),
		fToolInstall:      ui.NewSignal(cfg.toolGroupOn("install")),
		fToolResearch:     ui.NewSignal(cfg.toolGroupOn("research")),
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
		trajOpen:          ui.NewSignal(false),
		trajScroll:        ui.NewScrollState(),
		ctxWin:            ui.NewSignal(cfg.contextWindow()),
		todos:             ui.NewSignalFunc([]todoItem(nil), nil),
		todoOpen:          ui.NewSignal(false),
	}
	setInterfaceLanguage(cfg.language())
	a.ctxUsage = ui.NewMemoFunc(a.contextUsage, equalContextUsage)
	if bmp, err := ui.DecodeBitmap(platform.TrayIcon()); err == nil {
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
	a.loadSchedulesAtStart()
	// A remote server the config kept enabled starts with the window.
	if cfg.Remote.enabled() {
		a.applyRemote(cfg)
	}
	return a
}

// view is the window: a header, the conversation, and the composer.
func (a *app) view() {
	c := ui.Current()
	a.c = c
	a.flushPosted()
	// The window is up: timed prompts can run (a headless run never starts
	// the scheduler).
	a.ensureScheduler()
	// Toasts (saved, voice errors, update notes, ...) show at the top center
	// of the window instead of the framework's default bottom edge.
	ui.ToastViewport(func(v ui.Element) {
		v.Style(s.AlignSelf(s.Center), s.Margin(14, 0, 0, 0))
	})
	a.ensureMarkdown()
	c.SetThemes(kit.LightTheme(), kit.DarkTheme())
	// Motion follows the desktop (ui.MotionSystem); the kit's transitions
	// are paint-only, so a press or a fade never lays anything out again.
	c.SetMotion(ui.MotionSystem)
	a.applyTheme()
	// The interface is made again when the language changes, so every
	// string it says follows the setting. State lives in the app's signals
	// and survives the remake.
	ui.DynamicOn(func() string { return a.lang.Get() }, func(string) {
		a.viewBody(c)
	})
}

// viewBody builds the window in the language the settings picked: a header,
// the conversation, the composer and the dialogs.
func (a *app) viewBody(c *ui.Context) {
	ui.Effect(func() { a.syncWindowButtons(c.Theme().Dark) })
	ui.Shortcut(ui.Cmd, ui.KeyN, a.newChat)
	ui.Shortcut(ui.Cmd, ui.KeyB, a.toggleSidebar)
	ui.Shortcut(ui.Cmd, ui.KeyJ, a.togglePanel)
	// The voice shortcut is the one the settings picked.
	ui.DynamicOn(func() string { return a.voiceHotkey.Get() }, func(key string) {
		mods, k := voiceShortcut(key)
		ui.Shortcut(mods, k, a.startVoice)
	})
	// A press on the window outside the approval dialog is not an answer:
	// the dialog would close on it (a click meant for the window, as one
	// bringing it back into focus), so it is set back open as it was. Only
	// the buttons and Escape (askDismiss) answer the call.
	ui.Watch(func() bool { return a.askOpen.Get() }, func(open, was bool) {
		if was && !open && a.askReply != nil {
			a.askOpen.Set(true)
		}
	})
	// The question dialog is kept open the same way: a click outside it
	// must not skip the question for the person.
	ui.Watch(func() bool { return a.userAskOpen.Get() }, func(open, was bool) {
		if was && !open && a.userAskReply != nil {
			a.userAskOpen.Set(true)
		}
	})
	// The auto-compact switch and slider of the context panel apply at
	// once.
	ui.Watch(func() compactionForm {
		return compactionForm{on: a.fCompactOn.Get(), pct: int(math.Round(a.fCompactPct.Get()))}
	}, func(v, was compactionForm) {
		if v == was {
			return
		}
		a.applyCompaction(v.on, v.pct)
	})
	// The context size slider of the context panel applies at once, like
	// the auto-compact controls above. A failed save puts the knob back
	// without applying the stop again.
	ui.Watch(func() float64 { return a.fCtxStop.Get() }, func(v, was float64) {
		if v == was {
			return
		}
		idx := contextStop(v)
		if idx == a.ctxStopIdx {
			return
		}
		prev := a.ctxStopIdx
		a.ctxStopIdx = idx
		if !a.applyContextStop(idx) {
			a.ctxStopIdx = prev
			a.fCtxStop.Set(float64(prev))
		}
	})
	// The reasoning effort of the context panel applies at once, like the
	// auto-compact controls above.
	ui.Watch(func() string { return a.fEffort.Get() }, func(v, was string) {
		if v == was {
			return
		}
		a.applyEffort(v)
	})
	// The widths of the chat list and the panel, which tool the panel
	// shows and whether either is open are kept in config.json, so the
	// next launch opens the window as it was left.
	ui.Watch(func() windowConfig { return a.windowLayout() }, func(v, _ windowConfig) {
		if v == a.layout {
			return
		}
		a.layout = v
		a.saveLayoutSoon()
	})
	// The two splitters' limits follow the sidebar and the panel: folding
	// the sidebar lets the panel grow to its 960 maximum, opening it brings
	// the panel's maximum back to 720, and the sidebar never squeezes the
	// chat below its minimum while the panel is open.
	var chatSplit, outerSplit *ui.SplitElement
	ui.Watch(func() bool { return a.sidebar.Get() }, func(open, was bool) {
		if chatSplit != nil && open != was {
			chatSplit.Limits(chatSplitLimits(open))
		}
	})
	ui.Watch(func() bool { return a.panel.Get() }, func(open, was bool) {
		if outerSplit != nil && open != was {
			outerSplit.Limits(sidebarSplitLimits(open))
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgWindow)).Children(func() {
		// The sidebar and the chat share the window's width: dragging the
		// divider between them resizes the list of chats, just as the one
		// at the right resizes the panel. A closed sidebar gives the chat
		// the whole window.
		outerSplit = ui.Split(a.sidebarW, a.sidebarView, func() {
			// The chat, and the panel at the window's right, which the
			// divider between them resizes.
			chatSplit = ui.Split(a.panelW, a.room, a.panelView)
			chatSplit.Second().
				Collapsed(func() bool { return !a.panel.Get() }).
				// The chat keeps the room its composer needs: below about
				// 480 the buttons of the field (model, voice, send) do not
				// fit, and a pane that cannot shrink pushes them under the
				// panel. The panel keeps room for its four tabs beside the
				// window's controls; its maximum follows the sidebar.
				Limits(chatSplitLimits(a.sidebar.Peek())).
				Reset(400).
				Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
		})
		outerSplit.Collapsed(func() bool { return !a.sidebar.Get() }).
			// The list stays readable, and leaves the chat and the
			// panel enough room even when both are open.
			Limits(sidebarSplitLimits(a.panel.Peek())).
			Reset(252).
			// The sidebar draws its own line, so no gap is needed here.
			Gap(0).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
		a.settingsDialog()
		a.approvalDialog()
		a.renameDialog()
		a.convRenameDialog()
		a.trustDialog()
		a.docCloseDialog()
		a.sshDialog()
		a.voiceEndpointDialog()
		a.userAskDialog()
		a.worktreeDialog()
		a.trajectoryDialog()
		a.chatSelectionBar()
	})
}

// thread is the conversation: an empty state, or the list of turns.
func (a *app) thread() {
	ui.Show(func() bool { return len(a.turns.Get()) == 0 }, func() {
		a.sel.set = false
		a.empty()
	}, func() {
		// The thread shares one text selection: its replies share their
		// markdown selection with this container (sel.md), and the floating
		// bar reads SelectedTexts from it.
		a.sel.doc = ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).
			Selectable().CopyData(markdown.CopyData).Children(func() {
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
		a.sel.set = true
		a.watchSelection()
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
	// The reply's actions menu hangs on its header and action row only: a
	// right click on the text itself is the thread's text menu (copy,
	// select all), as in any selectable document.
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Show(func() bool { return t.note != nil && t.note.Get() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return t.note.Get() }).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.Padding(4, 10), s.Radius(10), s.Background(bgBubble))
			})
		})
		a.replyHeader(t)
		a.thinkingBlock(t)
		a.status(t)
		markdown.Stream(func() string { return audit.MaskSecrets(a.replyMarkdown(t), false) }, t.done, a.sel.md)
		a.streamCursor(t)
		a.artifactCards(t)
		a.turnChangesCard(t)
		a.errorNote(t)
		ui.Show(func() bool { return t.done.Get() }, func() { a.replyActions(t) }, nil)
	})
}

// myMessage is one of the reader's own messages: the bubble, and below it the
// time with the copy and edit buttons just after it. The buttons only show
// while the pointer rests on the message.
func (a *app) myMessage(t *turn) {
	hover := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(3)).
		OnHover(func(in bool) { hover.Set(in) }).ContextMenu(a.messageMenu(t)).Children(func() {
		// A bubble with a square bottom right corner, as chat apps draw the
		// reader's own messages. Pasted images sit inside it above the text.
		if len(t.atts) > 0 {
			ui.Column().Style(s.Padding(9, 14), s.Radius(18, 18, 0, 18), s.Gap(6),
				s.Background(bgBubble), s.MaxWidth(520)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, at := range t.atts {
						ui.ButtonBase().Label(tr("Preview ", "预览 ")+at.name).
							Tooltip(tr("Preview ", "预览 ")+at.name).
							OnClick(func() { a.previewAttachment(at) }).
							Style(s.Radius(10), s.Cursor(s.CursorPointer)).
							Children(func() {
								ui.Image(at.bmp).Fit(ui.Cover).Style(s.Width(120), s.Height(90), s.Radius(10))
							})
					}
				})
				ui.Show(func() bool { return strings.TrimSpace(t.text.Get()) != "" }, func() {
					a.maskedText(func() string { return t.text.Get() }, 14.5, fgText)
				}, nil)
			})
		} else {
			ui.Column().Style(s.Padding(9, 14), s.Radius(18, 18, 0, 18),
				s.Background(bgBubble), s.MaxWidth(520)).Children(func() {
				a.maskedText(func() string { return t.text.Get() }, 14.5, fgText)
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.PaddingRight(2)).Children(func() {
			ui.Text(t.began.Format("15:04")).Style(s.FontSize(10.5), s.TextColor(fgFaint),
				s.Invisible(func() bool { return !hover.Get() }))
			ui.Row().Style(s.Gap(2), s.Invisible(func() bool { return !hover.Get() })).Children(func() {
				a.messageButton(tr("Copy message", "复制消息"), kit.CopyIcon, func() { a.copyMessage(t) })
				a.messageButton(tr("Edit message", "编辑消息"), kit.EditIcon, func() { a.beginEdit(t) })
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
				if a.isSendKey(k.Key, k.Mods) {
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
			ui.Button(tr("Cancel", "取消")).OnClick(a.cancelEdit)
			ui.PrimaryButton(tr("Send", "发送")).OnClick(func() { a.resend(t) })
		})
	})
}

// composer is the field the user writes in, with its buttons.
func (a *app) composer() {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 24, 14, 24)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(func() float32 { return a.chatWidth() }), s.Gap(7)).Children(func() {
			// Work still running behind the chat on show (a turn in another
			// chat, a local background command) sits above the field.
			ui.Show(func() bool { return a.hasBackgroundTasks() }, func() { a.backgroundTasksView() }, nil)
			// Messages typed while the run is in flight wait here until the
			// agent picks them up with its next model call.
			ui.Show(func() bool { return len(a.queued.Get()) > 0 }, func() { a.queuedView() }, nil)
			// The activity strip sits just above the field while this
			// chat's turn runs: what it is doing, for how long, and a line
			// that turns over while it waits.
			a.activityStrip()
			// The todo bar sits above the field while the chat has a todo
			// list: one line with the progress and the item in progress
			// that opens the full list.
			a.todoBar()
			// The / and @ menus sit just above the field while the draft
			// is a command or a file mention being typed.
			ui.DynamicOn(a.slashQuery, a.slashMenu)
			ui.DynamicOn(a.atQuery, a.atMenu)
			ui.Column().Style(s.Padding(8, 11), s.Radius(20), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.Gap(2)).Children(func() {
				a.attachmentBar()
				field := ui.TextArea(a.draft).Lines(1, 8).Placeholder(tr("Ask a follow up", "继续提问"))
				a.field = field
				field.Style(s.FontSize(14.5), s.TextColor(fgText), s.Background(s.Transparent),
					s.BorderWidth(0), s.Padding(4, 3), s.CaretColor(fgAccent))
				field.OnTextKey(a.composerKey)
				field.OnPaste(a.pasteIntoComposer)
				field.Focus()
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					a.ghostButton(tr("Attach", "附件"), kit.AttachIcon, a.attach, nil)
					a.approvalMenu()
					ui.Spacer()
					a.modelMenu()
					a.ghostButton(tr("Voice", "语音"), kit.VoiceIcon, a.startVoice, a.voiceOn.Peek)
					a.sendArea()
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(tr("Content is AI-generated. Please verify.", "内容由AI生成，请仔细核实")).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
				ui.Spacer()
				a.contextMeter()
			})
		})
	})
}

// queuedView lists the messages typed while the run is in flight: they wait
// for the agent's next model call, and the × drops one before it is sent.
func (a *app) queuedView() {
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(8, 10), s.Gap(4)).Children(func() {
		ui.Text(tr("Queued · sent with the next model call", "排队中 · 将在下次模型调用时发送")).
			Style(s.FontSize(11), s.TextColor(fgFaint))
		ui.For(a.queued, func(q queuedMsg) int { return q.id }, func(q queuedMsg) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(audit.MaskSecrets(q.text, false)).Style(s.FontSize(12.5), s.TextColor(fgText),
					s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
				ui.Spacer()
				a.messageButton(tr("Remove queued message: ", "移除排队消息：")+oneLineText(q.text, 30), kit.CloseIcon, func() {
					a.dropQueued(a.cur, q.id)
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

// sendButtonSize is the diameter of the composer's send and stop buttons.
const sendButtonSize float32 = 32

// sendArea is the send button, or the stop button while a run is in flight.
// Both are the same round button: the stop one is filled with the highlight
// color so it stands out while the agent runs, and its square is large
// enough to read at a glance.
func (a *app) sendArea() {
	ui.Show(func() bool { return a.busy.Get() }, func() {
		ui.ButtonBase().Label(tr("Stop", "停止")).Tooltip(tr("Stop", "停止")).OnClick(a.stop).
			Style(s.Width(sendButtonSize), s.Height(sendButtonSize), s.Radius(sendButtonSize/2),
				s.Background(fgAccent), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.86))).
			Children(func() { ui.Icon(kit.StopIcon).Style(s.FontSize(18), s.TextColor(bgWindow)) })
	}, func() {
		ui.ButtonBase().Label(tr("Send", "发送")).Tooltip(tr("Send", "发送")).OnClick(a.send).
			Disabled(func() bool { return strings.TrimSpace(a.draft.Get()) == "" }).
			Style(s.Width(sendButtonSize), s.Height(sendButtonSize), s.Radius(sendButtonSize/2),
				s.Cursor(s.CursorPointer),
				s.Background(func() s.Color {
					// With blur off, the button falls back to a solid accent
					// fill; the glass material is nil then and paints this.
					if a.fGlass.Get() {
						return s.Transparent
					}
					return s.RGBA(38, 108, 246, 1)
				})).
			MaterialFunc(func() ui.Material {
				return kit.GlassLayer{Tint: s.RGBA(38, 108, 246, 0.92), Interactive: true}.Material(a.fGlass.Get())
			}).
			Children(func() { ui.Icon(kit.SendIcon).Style(s.FontSize(16), s.TextColor(s.RGBA(255, 255, 255, 1))) })
	})
}

// compactionForm is the auto-compact switch and threshold the context panel
// and the settings dialog both edit.
type compactionForm struct {
	on  bool
	pct int
}

// contextMeter is the strip at the bottom of the composer: how much of the
// context window the chat uses, opening the context panel when clicked.
func (a *app) contextMeter() {
	anchor := ui.ButtonBase().Label(tr("Context usage", "上下文用量")).Tooltip(tr("Context usage", "上下文用量")).
		OnClick(a.toggleContextPanel).
		Style(s.Padding(3, 7), s.Gap(6), s.Radius(8), s.Cursor(s.CursorPointer), s.Align(s.Center),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Row().Style(s.Width(44), s.Height(4), s.Radius(2), s.Background(fgLine), s.Overflow(s.Clip)).Children(func() {
				ui.Box().Style(s.Height(4), s.Radius(2),
					s.Background(func() s.Color {
						return contextToneColor(a.ctxUsage.Get().Percent())
					}),
					s.Width(func() float32 {
						p := a.ctxUsage.Get().Percent()
						if p > 100 {
							p = 100
						}
						if p < 0 {
							p = 0
						}
						return float32(p) / 100 * 44
					}))
			})
			ui.Text(func() string {
				u := a.ctxUsage.Get()
				return fmt.Sprintf(tr("Context %s / %s · %.0f%%", "上下文 %s / %s · %.0f%%"), fmtTokens(u.Used), fmtWindow(u.Window), math.Round(u.Percent()))
			}).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
		})
	a.contextPanel(anchor)
}

// toggleContextPanel opens or closes the context panel, seeding its
// auto-compact controls from the config.
func (a *app) toggleContextPanel() {
	if a.ctxOpen.Peek() {
		a.ctxOpen.Set(false)
		return
	}
	a.syncCompactForm()
	a.ctxOpen.Set(true)
}

// syncCompactForm seeds the auto-compact, context size and reasoning effort
// controls from the config.
func (a *app) syncCompactForm() {
	a.fCompactOn.Set(a.cfg.Compaction.enabled())
	a.fCompactPct.Set(float64(a.cfg.Compaction.threshold()))
	a.syncContextStop()
	a.fEffort.Set(a.cfg.ReasoningEffort)
}

// applyCompaction turns automatic compaction on or off at pct% of the
// window, as the context panel does: the next run uses the new threshold,
// the chats keep their sessions, and the config is saved.
func (a *app) applyCompaction(on bool, pct int) {
	pct = clampCompactPercent(pct)
	if a.cfg.Compaction.enabled() == on && a.cfg.Compaction.threshold() == pct {
		return
	}
	a.cfg.Compaction.Enabled = &on
	a.cfg.Compaction.Percent = pct
	a.model.setCompaction(a.cfg.Compaction)
	if err := a.cfg.save(); err != nil {
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return
	}
	if a.c == nil {
		return
	}
	if on {
		a.c.Toast(fmt.Sprintf(tr("Auto-compact on · summarizes at %d%% of the window", "自动压缩已开启 · 上下文达到 %d%% 时总结"), pct))
	} else {
		a.c.Toast(tr("Auto-compact off", "自动压缩已关闭"))
	}
}
