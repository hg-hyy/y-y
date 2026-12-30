package app

import (
	"context"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"yy/internal/remote"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/audiocapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/approval"
	"yy/internal/resilience"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// app is the window's state: the conversation, the composer, and what the
// agent is doing.
type app struct {
	cfg config
	// cfgMu guards cfg between the window (which changes it) and a run's
	// goroutine (which reads a snapshot with cfgCopy).
	cfgMu      sync.RWMutex
	c          *ui.Context
	model      *model // the active entry's instance; modelMu guards it and chatModels
	modelMu    sync.Mutex
	chatModels map[string]*model
	// Updates posted before the window context exists wait in a bounded
	// backlog (oldest dropped first) and run in order once it is ready, so a
	// run started early never has its updates silently lost.
	postMu      sync.Mutex
	postBacklog []func()
	postDropped int

	// The chats, the one on show, and the list of them.
	convs *ui.Signal[[]*conversation]
	// convsMu guards conversations lookups from background work (a running
	// turn, tools, notifications) against the window rewriting the list
	// through updateConvs/setConvs.
	convsMu sync.RWMutex
	// convList mirrors convs under convsMu for lookups from background work;
	// the reactive signal itself is only written on the window's thread, so
	// updateConvs/setConvs change convList under the lock and set the signal
	// after unlocking (signal watchers may look chats up).
	convList []*conversation
	active   *ui.Signal[int]
	sidebar  *ui.Signal[bool]
	sidebarW *ui.Signal[float32]
	cur      *conversation
	convSeq  int
	running  int
	// wsDefault remembers defaultWorkspace for this window: resolving a
	// reply's inline code asks for the folder once per code span and layout
	// pass, and finding the user's profile on Windows costs a syscall.
	wsMu      sync.Mutex
	wsDefault string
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
	// chatFilter is the sidebar's search box and chatFilterFocus whether it
	// holds the keyboard focus (cleared by Escape).
	chatFilter      *ui.Signal[string]
	chatFilterFocus *ui.Signal[bool]

	// The dialogs that name a project and a chat.
	renameOpen     *ui.Signal[bool]
	renameText     *ui.Signal[string]
	renameFor      *project
	convRenameOpen *ui.Signal[bool]
	convRenameText *ui.Signal[string]
	convRenameFor  *conversation

	turns *ui.Signal[[]*turn]
	draft *ui.Signal[string]
	// inputHist is the session's sent messages, recalled with Up and Down
	// in the composer (inputhistory.go); its zero value is ready to use.
	inputHist inputHistory
	// slashSel is the item of the / menu the keyboard has selected.
	slashSel *ui.Signal[int]
	// chatSearch is the /search results panel above the composer (chatsearch.go).
	chatSearch chatSearchState
	chatFind   chatFindState
	// searchMark is the turn and words the last opened search result
	// highlights in the thread (searchmark.go).
	searchMark searchMarkState
	// sideSearch is the sidebar search's chat-text matches (sidebarsearch.go).
	sideSearch sidebarSearchState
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
	// wtPend mirrors the pending worktree of the chat on show (nil: none)
	// and wtGen counts worktree changes, so the composer's worktree button
	// redraws its label.
	wtPend   *ui.Signal[*pendingWorktree]
	wtGen    *ui.Signal[int]
	baseMode approval.Mode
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
	// The approval dialog's state: whether it is open, what it says about
	// the call, the authorization chosen and its answer channel.
	askState
	// rules and guard are the form and refresh state of the rules and guard lists.
	rules ruleForm
	guard guardForm
	// The question dialog of ask_user: the question, its options, the answer
	// field, the step number, and the channel its answer goes back on.
	userAskOpen                *ui.Signal[bool]
	userAskQuestion            *ui.Signal[string]
	userAskOptions             *ui.Signal[[]askOption]
	userAskMulti               *ui.Signal[bool]
	userAskCustom              *ui.Signal[string]
	userAskPicked              *ui.Signal[[]int]
	userAskCollapsed           *ui.Signal[bool]
	userAskIndex, userAskTotal *ui.Signal[int]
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
	userAskState askDraftState
	// queued is the current chat's list of messages typed while its run was
	// in flight; the conversation keeps the truth, this mirrors it.
	queued *ui.Signal[[]queuedMsg]
	// queueFolded is whether the task queue card shows only its title, its
	// chevron folded shut; a view state only, never saved.
	queueFolded *ui.Signal[bool]
	// stopMuteUntil is the Unix-millisecond time before which a click on
	// the stop button is ignored: the button turns from send to stop as
	// a message sent during a run clears the field, and a double click on
	// send must not stop the run it just queued.
	stopMuteUntil atomic.Int64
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
	// shellOnce caches the shell lookup: finding the shell walks PATH and
	// probes install folders, far too slow to redo for every render that
	// needs the shell label or note (the context meter does on every switch).
	shellOnce sync.Once
	shellSh   tools.Shell
	shellErr  error
	// compTool overrides how a declared compensation tool is looked up; nil
	// resolves it from the app's own tools. Tests set it to script undo calls.
	compTool func(string) compCaller
	// The local background commands started with bash_async: taskMu guards
	// the registry, which the agent's goroutine and the window both reach;
	// bgTasks is the copy the strip above the composer shows.
	taskMu   sync.Mutex
	taskSeq  int
	taskList []*bgTask
	bgTasks  *ui.Signal[[]bgTask]
	bgUI     bgTasksUI // the strip's folded state and opened command lines
	// Scheduled prompts (schedules.go): the loaded list, the chats reused by
	// same-chat schedules, and the poll goroutine's stop channel.
	schedules  []schedule
	schedChats map[int]int
	schedStop  chan struct{}
	// schedRuns is the recent run history of the schedules, kept beside
	// them in schedules.json, and schedUI the schedules page's signals
	// (schedulesui.go).
	schedRuns []scheduleRun
	schedUI   schedulesUI
	// libUI is the library page's signals (libraryui.go).
	libUI libraryUI
	// quitter leaves the app; /exit calls it, and a test replaces it.
	quitter func()
	// forceExit ends the process when a confirmed quit does not finish on
	// its own; Main sets it, tests leave it nil.
	forceExit func()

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
	// sidePane is the docked side chat shown by the Chat tab of the panel:
	// its own turns, draft, model and scroll, so the main chat stays in the
	// middle untouched while the side chat runs beside it.
	sidePane sidePanelState
	tables   *tableHub
	// splitFoldedSidebar records that the sidebar was folded away for the
	// diff's split view, so it comes back once the split view is gone.
	splitFoldedSidebar bool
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
	// previewID is the artifact the preview is showing, and previewPg the
	// page that may send a message back to its chat; both under previewMu.
	previewID string
	previewPg *mygo.Page

	// The folder the explorer shows, and its entries. dirSeq tells which
	// read a folder has: a scan that lands after a newer request is dropped.
	dirPath *ui.Signal[string]
	entries *ui.Signal[[]fsEntry]
	dirNote *ui.Signal[string]
	dirSeq  int
	// diffSeq tells which Diff refresh is current; openSeq the same for a
	// file opened from the explorer, so a late read never replaces a newer one,
	// and openDocsSeq for a batch of files chosen in the open dialog.
	diffSeq     int
	openSeq     int
	openDocsSeq int
	// diffPending counts background Diff reads still in flight and
	// diffCmdPending counts /diff listing jobs; tests wait for both to reach
	// zero. Window's thread only.
	diffPending    int
	diffCmdPending int
	// diffAfter holds callbacks waiting for the next applied Diff landing;
	// a callback survives a newer request replacing the one it was waiting
	// on and runs once the newest result lands. Window's thread only.
	diffAfter []func()
	// openDocsPending counts batches chosen in the open dialog still being
	// read; tests wait for it to reach zero. Window's thread only.
	openDocsPending int
	// wtPending counts background worktree operations (create, remove, list,
	// a pending worktree on first send) in flight; a test waits for it to
	// reach zero. Only the window's thread touches it.
	wtPending int
	// handoverSeq tells which handover.md read is current; a read that lands
	// after a newer one is dropped.
	handoverSeq int
	// diffGitFacts caches the Diff source menu's git facts per chat folder,
	// gathered off the window's thread so opening the menu never runs git.
	diffGitFacts diffGitFactsCache
	// sidebarRows is set after the first frame so the window's shell draws
	// first and the chat and project lists fill in on the next frame: a cold
	// window with many restored chats stays within the first-frame budget.
	sidebarRows      *ui.Signal[bool]
	sidebarRowsArmed bool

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
	// The Diff tab's source: the chat's own changes (the zero value) or a
	// read-only git diff, and why a git source has nothing to show. Both
	// live in memory only; switching chats goes back to the chat's changes.
	diffGit  *ui.Signal[gitDiffSelection]
	diffNote *ui.Signal[string]
	// diffStale marks that the changes were left for the next time the
	// Diff tab shows: switching chats while another tab (or no panel) is
	// on show does not read the chat's kept changes in the background.
	diffStale bool

	// The settings dialog and its fields.
	open                     *ui.Signal[bool]
	settingsUI               *settingsState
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
	fTheme        *ui.Signal[int]
	fLanguage     *ui.Signal[string]
	fReplyStyle   *ui.Signal[string]
	fAutoCheck    *ui.Signal[bool]
	// lang is the interface language in force: the view is made again as it
	// changes, so every string follows it.
	lang                           *ui.Signal[string]
	fApproval, fSandbox, fSnapKeep *ui.Signal[string]
	fSandboxNet                    *ui.Signal[string]
	fMCPMount                      *ui.Signal[bool]
	// fMCPEnabled is one switch per configured MCP server; a server missing
	// from the map is switched on.
	fMCPEnabled                 map[string]*ui.Signal[bool]
	fSkillsProv                 *ui.Signal[bool]
	fMemory                     *ui.Signal[bool]
	fToolBrowser, fToolDesktop  *ui.Signal[bool]
	fToolRemote                 *ui.Signal[bool]
	fToolInstall, fToolResearch *ui.Signal[bool]
	fToolLibrary                *ui.Signal[bool]
	// fToolCalls is the per-turn tool call budget drop-down: a number as
	// text, or "-1" for no limit.
	fToolCalls                    *ui.Signal[string]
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
	remoteTurns       map[int]string // chat id -> remote turn running in it
	localTurns        localTurns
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
	prefs             uiPrefs
	memEdit           memoryEditState
	summaryEdit       summaryEditState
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
	// ctxDetail is the part of the meter whose read-only drill-down is open
	// under the legend, "" when none is.
	ctxDetail *ui.Signal[string]
	// ctxWin is the window in force; the usage memo reads it so a new
	// context size wakes the meter even when the field's text is unchanged.
	ctxWin *ui.Signal[int]
	// ctxRev wakes the usage memo when the transcript's token count changes
	// mid-run (compaction swaps the history while the turn is in flight).
	ctxRev *ui.Signal[int]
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

	// handover is the handover card of the empty chat: the handover.md found
	// in the chat's working folder, folded or shown, and the versions ignored.
	handover handoverState
	// memoryTidyScopes names the memory scopes whose /memory tidy waits for
	// its model call, so a second tidy of the same scope or a forget from it
	// waits while other scopes and chats keep working.
	memoryTidyScopes tidyScopes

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
	// revealItem shows a file in the system's file manager with the file
	// selected; Main wires it to mygo, a test replaces it.
	revealItem func(path string) error
	// openFolder opens a folder in the system's file manager; Main wires it
	// to openFolderInOS, a test replaces it.
	openFolder func(dir string) error
	// The system-wide shortcuts: how mygo's GlobalShortcut is reached, the
	// accelerators yy holds, and the conflicts last seen. A test replaces
	// the functions to see what would be registered.
	registerShortcut   func(acc string, fn func()) error
	unregisterShortcut func(acc string)
	globalRegistered   []string
	shortcutIssues     *ui.Signal[[]shortcutIssue]
	// quitting is set once a quit is under way or the person agreed to it:
	// the window then closes for good rather than hiding to the tray, and
	// the unsaved-edits question is not asked a second time.
	quitting bool
	list     *ui.ListElement[*turn, int]
	scroll   *ui.ScrollState // where the thread is scrolled
	field    *ui.TextAreaElement
	// composerH is the height the reader dragged the input field to, 0
	// while it follows its text; composerDrag is the drag in flight.
	composerH    *ui.Signal[float32]
	composerDrag composerDrag
	logo         *ui.Bitmap
	// idMu guards ids, shared by the window and background transcript reads
	// that rebuild a chat's turns.
	idMu sync.Mutex
	ids  int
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
	// sideMD is the markdown options of the side chat's replies in the panel;
	// nil until the window builds its first frame.
	sideMD *markdown.Options
	// handoverMD is the markdown options of the handover card's preview,
	// made on first use (handoverMarkdown).
	handoverMD *markdown.Options
}

// view is the window: a header, the conversation, and the composer.
func (a *app) view() {
	c := ui.Current()
	a.postMu.Lock()
	a.c = c
	a.postMu.Unlock()
	a.flushPosted()
	// The lists of chats and projects mount on the frame after this one:
	// each row is a set of shaped texts, and a few dozen restored chats in
	// the first frame pushed its layout past the startup budget.
	if !a.sidebarRowsSig().Peek() && !a.sidebarRowsArmed {
		a.sidebarRowsArmed = true
		c.After(17*time.Millisecond, func() { a.sidebarRowsSig().Set(true) })
	}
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
	// The window shortcuts (new chat, sidebar, panel, search, stop, ...)
	// follow the settings form.
	a.registerWindowShortcuts()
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
		if open != was && open {
			a.clampPanelWidth()
		}
	})
	// The sidebar the split view folded away comes back once the split
	// view is no longer on show: the layout went back to unified, another
	// tab took the Diff tab's place, or the panel closed.
	ui.Watch(func() bool { return a.splitFoldedSidebar && !a.diffSplitShown() }, func(restore, _ bool) {
		if restore {
			a.restoreSplitSidebar()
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
		a.modelEditorDialog()
		a.modelDeleteDialog()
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
		a.schedulesDialog()
		a.libraryDialog()
		a.summaryEditDialog()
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
		a.sel.doc = ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative)).
			Selectable().CopyData(markdown.CopyData).Children(func() {
			a.scroll = ui.NewScrollState()
			a.list = ui.List(a.turns, func(t *turn) int { return t.id }, func(t *turn, lr ui.ListRow) {
				t.row = lr.Element()
				// A wheel up is the reader leaving the end, heard before the
				// list scrolls: following stops at once, and the scroll goes on.
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 24),
					s.PaddingRight(func() float32 { return a.chatRightPad() }),
					s.Background(func() s.Color {
						if a.findMark(t.id) {
							return bgFieldHover
						}
						return s.Transparent
					})).
					OnScroll(func(ev ui.ScrollEvent) bool {
						if ev.DY < 0 {
							a.pinned = false
						}
						return false
					}).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.MaxWidth(func() float32 { return a.chatWidth() })).Children(func() { a.turn(t) })
				})
			}).
				// One overscan row instead of the default two: every row is a
				// whole Markdown turn, and two rows beyond each edge almost
				// doubled the texts shaped on a chat switch (91 -> 47 in the
				// 24-turn switch fixture) for rows off screen; one row still
				// lets Tab reach just past the edge.
				Overscan(1).Style(s.Grow(1), s.PaddingBottom(24)).
				// FollowEnd also follows the list's own resizes (a taller composer).
				FollowEnd()
			a.list.TrackScroll(a.scroll)
			// The way back to the end while the reader is scrolled away, and
			// the way back to the start of the message cut off at the top.
			a.scrollEndButton()
			a.scrollStartButton()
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
		t.mdView = markdown.Stream(func() string { return a.replyDisplay(t) }, t.done, a.sel.md)
		a.streamCursor(t)
		a.turnShots(t)
		a.artifactCards(t)
		a.turnChangesCard(t)
		a.errorNote(t)
		ui.Show(func() bool { return t.done.Get() }, func() { a.replyActions(t) }, nil)
	})
}

// myMessage is one of the reader's own messages: the bubble, and below it the
// time with the copy, edit and rewind buttons just after it. The buttons only
// show while the pointer rests on the message.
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
						if at.isFile() {
							ui.ButtonBase().Label(at.name).Tooltip(dirLabel(at.path)).
								OnClick(func() { a.openAttachment(at) }).
								Style(s.Align(s.Center), s.Gap(5), s.Padding(3, 9), s.Radius(999),
									s.Background(s.RGBA(38, 108, 246, 0.16)), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(s.RGBA(38, 108, 246, 0.24)))).
								Children(func() {
									ui.Icon(kit.FileIcon).Style(s.FontSize(11), s.TextColor(fgAccent))
									ui.Text(at.name).Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
								})
							continue
						}
						if at.bmp == nil {
							continue
						}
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
					a.myMessageText(t)
				}, nil)
			})
		} else {
			ui.Column().Style(s.Padding(9, 14), s.Radius(18, 18, 0, 18),
				s.Background(bgBubble), s.MaxWidth(520)).Children(func() {
				a.myMessageText(t)
			})
		}
		ui.Show(func() bool { return t.steer != nil && t.steer.Get() != "" }, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Icon(kit.DoneIcon).Style(s.FontSize(11), s.TextColor(fgAccent))
				ui.Text(func() string { return steerStatus(t.steer.Get()) }).
					Style(s.FontSize(10.5), s.TextColor(fgMuted))
			})
		}, nil)
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.PaddingRight(2)).Children(func() {
			ui.Text(messageTime(t.began)).Style(s.FontSize(10.5), s.TextColor(fgFaint),
				s.Invisible(func() bool { return !hover.Get() }))
			ui.Row().Style(s.Gap(2), s.Invisible(func() bool { return !hover.Get() })).Children(func() {
				a.messageButton(tr("Copy message", "复制消息"), kit.CopyIcon, func() { a.copyMessage(t) })
				a.messageButton(tr("Edit message", "编辑消息"), kit.EditIcon, func() { a.beginEdit(t) })
				a.messageButton(tr("Rewind to here", "回退到此消息"), kit.UndoIcon, func() { a.rewindTo(t) })
			})
		})
	})
}

// myMessageText shows the reader's own message with the words an opened
// search result matched highlighted.
func (a *app) myMessageText(t *turn) {
	a.maskedTextMarked(func() string { return t.text.Get() },
		func() []string { return a.searchTermsFor(t) }, 14.5, fgText)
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
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.PaddingTop(6), s.PaddingBottom(14), s.PaddingLeft(func() float32 { return a.composerPadLeft() }),
		s.PaddingRight(func() float32 { return a.chatRightPad() })).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(func() float32 { return a.chatWidth() }), s.Gap(7)).Children(func() {
			// This chat's own local background commands sit above the
			// field; another chat's running turn stays in that chat.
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
			ui.Show(func() bool { return a.findUI().open.Get() }, a.findBar, nil)
			ui.DynamicOn(a.searchPanelKey, a.searchPanelFor)
			ui.Column().Style(s.Padding(8, 11), s.Radius(20), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.Gap(2), s.Position(s.Relative)).Children(func() {
				a.attachmentBar()
				a.worktreePendingBar()
				// The placeholder turns over with the chat (tips.go); the
				// accessible name stays "Ask a follow up" so focusing the
				// composer never depends on the tip that shows.
				field := ui.TextArea(a.draft).Lines(1, 8).Placeholder(func() string { return a.composerPlaceholder() })
				field.Label(tr("Ask a follow up", "继续提问"))
				a.field = field
				field.Style(s.FontSize(14.5), s.TextColor(fgText), s.Background(s.Transparent),
					s.BorderWidth(0), s.Padding(4, 3), s.CaretColor(fgAccent), s.MinHeight(composerMinH),
					s.Height(func() s.Length { return a.composerFieldHeight() }))
				field.OnTextKey(a.composerKey)
				field.OnPaste(a.pasteIntoComposer)
				field.Focus()
				a.composerTools()
				// The top edge of the box resizes the field when dragged.
				a.composerGrip()
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(tr("Content is AI-generated. Please verify.", "内容由AI生成，请仔细核实")).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
				ui.Spacer()
				a.contextMeter()
			})
		})
	})
}
