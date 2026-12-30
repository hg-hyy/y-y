package app

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/session"
	"yy/internal/transcript"
)

// conversation is one chat: what it holds, the agent's session for it, and
// what runs in it, so that opening another one leaves this one as it was.
type conversation struct {
	id int
	// sid names the chat's transcript folder under the sessions directory.
	sid string
	// proj is the project the chat belongs to, 0 for none.
	proj int
	// wsDir is the chat's own working folder under %USERPROFILE%\.yy\chatspace,
	// made when its first message is sent; empty for a chat with a project
	// or a worktree, for a chat from before per-chat folders (which keeps
	// the shared workspace root) and for a chat whose folder could not be
	// made.
	wsDir string
	// remote marks a chat the phone started or wrote to: it stays in the
	// remote workspace root so the phone keeps seeing it.
	remote bool
	// pinned keeps the chat above the others in its list.
	pinned bool
	title  *ui.Signal[string]
	turns  []*turn
	// store is the chat's transcript, made when its first message is sent.
	store *transcript.Store
	// meta caches the chat's meta.json for a chat without an open store: the
	// sidebar meter reads it on every render and clock tick, and must not
	// read and verify the file from disk each time. It is filled when the
	// chat is restored and whenever meta.json is written.
	meta    transcript.Meta
	hasMeta bool
	// lock is this process's exclusive lock on the chat's folder, held while
	// the chat is on show or running; storeErr says why it could not be
	// opened.
	lock     *session.Lock
	storeErr error
	// hydrated is whether the chat's turns were loaded from its transcript.
	hydrated bool
	// hydrating is true while a cold open of a long chat reads its transcript
	// in the background; hydSeq tells which read is current, so a read that
	// lands after the chat was cleared, deleted or opened elsewhere is
	// dropped and its lock released.
	hydrating bool
	hydSeq    int
	// worktree is the git worktree this chat works in (empty: its project
	// folder or the default workspace), the branch yy made for it and the
	// base it was created from.
	worktree       string
	worktreeBranch string
	worktreeBase   string
	// pendingWorktree is the worktree a new chat will create when its
	// first message is sent (nil: the chat works in its project folder).
	// It is kept in memory only: a chat never sent stays local after a
	// restart.
	pendingWorktree *pendingWorktree
	// wtBusy is true while a background worktree create or remove started
	// for this chat is running; only the window's thread touches it. A
	// delete, a second worktree command or another send waits for it.
	wtBusy bool
	// side marks a side chat: a read-only, throwaway chat opened beside a
	// main chat with a brief of it, hidden from the chat lists and deleted
	// when it closes (never restored); sideParent is its main chat's id.
	side       bool
	sideParent int
	busy       bool
	// running is busy as a signal the sidebar reads: a chat whose turn is in
	// flight shows a spinner in the list, whichever chat is on show.
	running *ui.Signal[bool]
	// finished is set once a turn of the chat has ended, so its row shows a
	// done mark; a restored chat with turns on disk starts finished.
	finished *ui.Signal[bool]
	// deleted is set when the person deletes a chat whose run is still in
	// flight: the run is cancelled and removeConversation waits for done.
	deleted bool
	began   time.Time
	// queue holds the messages typed while this chat's run was in flight:
	// queued ones wait in the card and become new turns once the run ends,
	// steers join the run at its next model call.
	queue []queuedMsg
	// draft is the unsent text of the composer while another chat is on
	// show: switching chats keeps each one's draft and puts it back.
	draft string
	// pendingModel is a model switch asked for while this chat's run was in
	// flight: the running turn and its approvals stay on the old model and
	// the switch applies once no run is left (G-09).
	pendingModel string
	// modelID is the configured model entry this chat talks to: each chat
	// keeps its own pick, so changing one chat's model leaves the others as
	// they were. Empty follows the config's active entry.
	modelID string
	// previewAddr and previewID are the artifact page open in this chat's
	// Preview tab, kept per chat so switching chats shows each one's own
	// preview instead of the one left behind.
	previewAddr string
	previewID   string
	// compactPending is set while /compact waits for its model call for this
	// chat: this chat refuses another /compact and holds back new messages
	// while the summary is made, while other chats keep working.
	compactPending atomic.Bool
	// memoryTidyPending is set while a /memory tidy started from this chat
	// waits for its model call: this chat holds back new messages while the
	// tidy replaces memory notes, while other chats keep working.
	memoryTidyPending atomic.Bool
	// handoverPending is set while /handover waits for its model call for
	// this chat: a second /handover in this chat is refused.
	handoverPending atomic.Bool
}

// newSessionID names a chat's transcript folder: unique across runs and chats.
func newSessionID(seq int) string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), seq)
}

// newConversation makes a chat and puts it at the top of the list, in the
// project on show.
func (a *app) newConversation() *conversation {
	return a.newConversationIn(a.projID.Peek())
}

// newConversationIn makes a chat in the given project (0 for none) and puts
// it at the top of the list; a scheduled prompt makes its chat here while
// another one is on show.
func (a *app) newConversationIn(proj int) *conversation {
	a.convSeq++
	c := &conversation{
		id:       a.convSeq,
		sid:      newSessionID(a.convSeq),
		proj:     proj,
		title:    ui.NewSignal("New chat"),
		began:    time.Now(),
		running:  ui.NewSignal(false),
		finished: ui.NewSignal(false),
		modelID:  a.cfgCopy().ActiveModel,
	}
	a.updateConvs(func(cs []*conversation) []*conversation {
		return append([]*conversation{c}, cs...)
	})
	a.refreshChats()
	return c
}

// openConversation shows c in the window, keeping what the one before it held.
// Unsaved edits in the editor are confirmed first: switching chats leaves the
// tabs open, and the person is asked before their unsaved text is dropped.
func (a *app) openConversation(c *conversation) {
	if c == nil || c == a.cur {
		a.openConversationNow(c)
		return
	}
	if dirty := a.dirtyDocs(); len(dirty) > 0 {
		a.askDiscardDocs(dirty, func() { a.openConversationNow(c) })
		return
	}
	a.openConversationNow(c)
}

// openConversationNow is openConversation without the unsaved-edit check:
// the confirm's own callback and the internal switches (a deleted chat, the
// first chat at startup) go straight through.
func (a *app) openConversationNow(c *conversation) {
	if c == nil {
		return
	}
	// A side chat never takes the middle of the window: showing one puts it
	// in the right panel's Chat tab beside its main chat.
	if c.side {
		if parent := a.conversationByID(c.sideParent); parent != nil && a.cur != parent {
			a.openConversationNow(parent)
		}
		a.openSidePanel(c)
		return
	}
	if c == a.cur {
		// The chat is on show already: clicking it in the list only brings
		// the window back to its project when it wandered into another one.
		if a.projID.Peek() != c.proj {
			a.projID.Set(c.proj)
			a.refreshChats()
			a.followProject()
		}
		return
	}
	// A highlight or located chat from an earlier search result belongs to
	// the chat being left, not the one opened now.
	a.clearSearchMark()
	a.clearSidebarLocated()
	// The terminals of the chat left behind go with it: their folder and
	// their shell belonged to that chat.
	a.closeAllTerminals()
	if a.cur != nil {
		a.cur.turns = a.turns.Peek()
		a.cur.busy = a.busy.Peek()
		a.cur.draft = a.draft.Peek()
		a.cur.previewAddr = a.previewAddr.Peek()
		a.previewMu.Lock()
		a.cur.previewID = a.previewID
		a.previewMu.Unlock()
	}
	a.hydrate(c)
	a.cur = c
	a.active.Set(c.id)
	// A run trajectory opened in the chat left behind is not this chat's:
	// close it so one chat's steps never show over another.
	if a.trajOpen != nil && a.trajOpen.Peek() && a.trajTurn != nil && a.trajTurn.conv != c.id {
		a.trajOpen.Set(false)
		a.trajTurn = nil
	}
	// The composer shows the new chat's own unsent text: a draft typed in
	// the chat left behind stays with it and comes back on return.
	a.draft.Set(c.draft)
	a.inputHist.reset()
	// The preview tab follows the chat on show: its own artifact comes back,
	// or the panel is left empty, so one chat's page never stands in for
	// another's.
	a.restoreChatPreview(c)
	a.syncWorktreePending()
	// The Diff tab starts on the new chat's own changes: a git source
	// picked in the chat left behind does not carry over.
	a.resetDiffSource()
	// The model controls follow the chat's own model.
	a.applyChatModelState()
	// The chat left behind is not on show any more: its lock is let go so
	// another yy process (`yy -c`) can continue it, unless it is still
	// running in the background.
	a.releaseInactiveLocks()
	// The Diff tab follows the chat on show: its own kept changes. When
	// the tab is not on show the read waits until it opens, so a switch
	// never walks every kept change of the chat in the background.
	a.refreshDiffIfShown()
	// The window is in the chat's project now: its chats in the list, its
	// folder in the explorer.
	if a.projID.Peek() != c.proj {
		a.projID.Set(c.proj)
		a.refreshChats()
	}
	// A project's chat opens with its project unfolded, so the row is in
	// sight in the list.
	if c.proj != 0 {
		if p := a.projectByID(c.proj); p != nil {
			p.open.Set(true)
			a.projectsOpen.Set(true)
		}
	}
	// The Chat tab of the right panel follows the chat on show: its own
	// side chat appears there, or the tab waits empty.
	a.sidePaneFollowCurrent()
	a.turns.Set(c.turns)
	a.busy.Set(c.busy)
	a.queued.Set(cloneQueue(c.queue))
	a.refreshDeadLetters()
	a.pinned = true
	a.now.Set(time.Now())
	a.followProject()
	if a.c != nil {
		// The list lays the new messages out before it can show their end.
		a.c.After(20*time.Millisecond, a.pinToEnd)
	}
}

// newChat starts a conversation, leaving the one before it in the list.
func (a *app) newChat() {
	// The window keeps one blank chat alive so the composer always has a
	// conversation to write into. Starting another on top of it is how two
	// "New chat" rows end up side by side - reuse the blank one instead,
	// moving it into the project now on show.
	if c := a.cur; c != nil && !c.busy && len(a.turns.Peek()) == 0 && c.title.Peek() == "New chat" {
		if c.proj != a.projID.Peek() {
			c.proj = a.projID.Peek()
			a.refreshChats()
			a.persistMeta(c)
		}
		a.active.Set(c.id)
		a.draft.Set("")
		c.draft = ""
		c.pendingWorktree = nil
		a.syncWorktreePending()
		return
	}
	if dirty := a.dirtyDocs(); len(dirty) > 0 {
		a.askDiscardDocs(dirty, a.newChatNow)
		return
	}
	a.newChatNow()
}

// newChatNow starts a new chat without asking about unsaved editor tabs.
func (a *app) newChatNow() {
	c := a.newConversation()
	a.openConversationNow(c)
	a.draft.Set("")
}

// conversationOf finds the chat a turn is in.
func (a *app) conversationOf(t *turn) *conversation {
	if t == nil {
		return nil
	}
	return a.conversationByID(t.conv)
}

// conversationByID finds a chat. Background work (a running turn looking up
// its chat, tools, notifications) calls it while the window may rewrite the
// list, so it reads the locked mirror convList, not the reactive signal.
func (a *app) conversationByID(id int) *conversation {
	a.convsMu.RLock()
	defer a.convsMu.RUnlock()
	for _, c := range a.convList {
		if c.id == id {
			return c
		}
	}
	return nil
}

// updateConvs changes the chat list: convList is updated under convsMu for
// background lookups, and the reactive signal is set after unlocking so
// signal watchers may look chats up without deadlocking on the lock.
func (a *app) updateConvs(fn func([]*conversation) []*conversation) {
	a.convsMu.Lock()
	cur := a.convList
	if cur == nil {
		cur = a.convs.Peek()
	}
	next := fn(append([]*conversation(nil), cur...))
	a.convList = next
	a.convsMu.Unlock()
	a.convs.Set(next)
}

// setConvs replaces the chat list, as updateConvs does.
func (a *app) setConvs(cs []*conversation) {
	a.convsMu.Lock()
	a.convList = append([]*conversation(nil), cs...)
	a.convsMu.Unlock()
	a.convs.Set(cs)
}

// nameConversation gives a chat its name, from its first question.
func nameConversation(c *conversation, question string) {
	if c.title.Peek() != "New chat" {
		return
	}
	title := strings.Join(strings.Fields(question), " ")
	if r := []rune(title); len(r) > 42 {
		title = strings.TrimSpace(string(r[:42])) + "…"
	}
	c.title.Set(title)
}

// renameConversation opens the dialog that names a chat.
func (a *app) renameConversation(c *conversation) {
	if c == nil {
		return
	}
	a.convRenameFor = c
	a.convRenameText.Set(c.title.Peek())
	a.convRenameOpen.Set(true)
}

// saveConvRename keeps the name the dialog holds.
func (a *app) saveConvRename() {
	c := a.convRenameFor
	a.convRenameOpen.Set(false)
	if c == nil {
		return
	}
	name := strings.TrimSpace(a.convRenameText.Peek())
	if name == "" || name == c.title.Peek() {
		return
	}
	c.title.Set(name)
	a.persistMeta(c)
	if c.store != nil && c.lock != nil {
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: "rename", Text: name})
	}
}

// pinConversation moves a chat above the unpinned ones, or puts it back.
func (a *app) pinConversation(c *conversation) {
	if c == nil {
		return
	}
	c.pinned = !c.pinned
	a.refreshChats()
	a.persistMeta(c)
	if c.store != nil && c.lock != nil {
		kind := "unpin"
		if c.pinned {
			kind = "pin"
		}
		_ = session.AppendEvent(c.store.Dir(), session.Event{Type: kind})
	}
}

// isRunning reports whether a turn is in flight in the chat; the sidebar
// reads it for the running mark.
func (c *conversation) isRunning() bool {
	return c != nil && c.running != nil && c.running.Get()
}

// endTurnOf clears the running state of the chat a turn belongs to and
// returns that chat.
func (a *app) endTurnOf(t *turn) *conversation {
	c := a.conversationOf(t)
	if c != nil {
		c.busy = false
		a.clearCancel(c.id)
		if c.running != nil {
			c.running.Set(false)
		}
		if c.finished != nil {
			c.finished.Set(true)
		}
	}
	return c
}
