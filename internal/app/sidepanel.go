// The right panel's Chat tab: a side chat docked beside the main chat. It
// has its own turn list, draft, model and scroll state, so the main chat
// stays in the middle and keeps running while the side chat works.
package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// sidePanelState is the docked side chat's state. The zero value is not
// ready; newSidePane makes one, and ensureSidePane repairs a test app built
// without it.
type sidePanelState struct {
	// on is true while a side chat is bound to the tab; its signal wakes the
	// panel when the side chat opens, closes or the main chat switches.
	on    *ui.Signal[bool]
	turns *ui.Signal[[]*turn]
	draft *ui.Signal[string]
	// model is the side chat's model label, for the composer's model menu.
	model *ui.Signal[string]
	// side is the bound side chat; list and scroll are its view state.
	side   *conversation
	list   *ui.ListElement[*turn, int]
	scroll *ui.ScrollState
	// pinned is whether the side thread follows its end, cleared when the
	// reader scrolls up and set again at the end or on a new turn.
	pinned     bool
	pinPending bool
}

func newSidePane() sidePanelState {
	return sidePanelState{
		on:    ui.NewSignal(false),
		turns: ui.NewSignalFunc[[]*turn](nil, nil),
		draft: ui.NewSignal(""),
		model: ui.NewSignal(""),
	}
}

// ensureSidePane returns the side panel state, making it for a test app
// built as a struct literal without newApp.
func (a *app) ensureSidePane() *sidePanelState {
	if a.sidePane.on == nil || a.sidePane.turns == nil || a.sidePane.draft == nil || a.sidePane.model == nil {
		a.sidePane = newSidePane()
	}
	return &a.sidePane
}

// sideModelLabel is the label of the model a side chat talks to, for the
// docked Chat tab's model menu.
func (a *app) sideModelLabel(side *conversation) string {
	cfg := a.cfgCopy()
	if e, ok := cfg.modelByID(a.chatModelID(side)); ok {
		return e.displayName()
	}
	return cfg.modelLabel()
}

// bindSidePane shows side in the panel's Chat tab: its turns, draft and model
// are copied to the tab's own signals. The main chat and its turns are not
// touched.
func (a *app) bindSidePane(side *conversation) {
	p := a.ensureSidePane()
	if side == nil {
		a.unbindSidePane()
		return
	}
	if p.side != side {
		if p.side != nil {
			p.side.draft = p.draft.Peek()
		}
		p.scroll = nil
		p.list = nil
		p.pinned = true
		p.draft.Set(side.draft)
	}
	p.side = side
	p.model.Set(a.sideModelLabel(side))
	p.turns.Set(append([]*turn(nil), side.turns...))
	p.on.Set(true)
}

// unbindSidePane empties the Chat tab (the side chat is closing or the main
// chat on show has none).
func (a *app) unbindSidePane() {
	p := a.ensureSidePane()
	if p.side != nil {
		p.side.draft = p.draft.Peek()
	}
	p.side = nil
	p.list = nil
	p.scroll = nil
	p.on.Set(false)
	p.turns.Set(nil)
}

// openSidePanel binds side and brings the right panel's Chat tab on show,
// leaving the main chat where it is.
func (a *app) openSidePanel(side *conversation) {
	a.bindSidePane(side)
	if a.panelTab != nil {
		a.panelTab.Set(tabSide)
	}
	if a.panel != nil {
		a.panel.Set(true)
	}
}

// openSideTab is the Chat tab's click: it binds the current main chat's side
// chat when there is one, empties the tab otherwise, and opens the panel.
func (a *app) openSideTab() {
	if side := a.sideFor(a.cur); side != nil {
		a.bindSidePane(side)
	} else {
		a.unbindSidePane()
	}
	if a.panelTab != nil {
		a.panelTab.Set(tabSide)
	}
	if a.panel != nil {
		a.panel.Set(true)
	}
}

// sidePaneFollowCurrent rebinds the Chat tab when the main chat on show
// changes: that chat's own side chat appears, or the tab waits empty.
func (a *app) sidePaneFollowCurrent() {
	if a.panelTab == nil || a.panelTab.Peek() != tabSide {
		return
	}
	if side := a.sideFor(a.cur); side != nil {
		a.bindSidePane(side)
	} else {
		a.unbindSidePane()
	}
}

// sidePaneShowing reports whether side is bound to the open Chat tab of the
// right panel, so a reply done there is already on show.
func (a *app) sidePaneShowing(side *conversation) bool {
	if side == nil || a.panel == nil || a.panelTab == nil || a.panelTab.Peek() != tabSide {
		return false
	}
	p := a.ensureSidePane()
	return p.on.Get() && p.side == side && a.panel.Get()
}

// sidePaneTurnAdded mirrors a turn appended to a side chat into the Chat tab
// when that side chat is the one bound.
func (a *app) sidePaneTurnAdded(c *conversation, t *turn) {
	p := a.ensureSidePane()
	if p.side != c || !p.on.Peek() {
		return
	}
	p.turns.Update(func(ts []*turn) []*turn { return append(ts, t) })
	p.pinned = true
	a.pinSidePaneSoon()
}

// sidePaneTurnDone keeps the Chat tab at the end when a side chat's turn
// finishes there.
func (a *app) sidePaneTurnDone(c *conversation) {
	p := a.ensureSidePane()
	if p.side != c || !p.on.Peek() {
		return
	}
	p.pinned = true
	a.pinSidePaneSoon()
}

// sidePaneSideRemoved clears the Chat tab when its side chat is deleted.
func (a *app) sidePaneSideRemoved(side *conversation) {
	p := a.ensureSidePane()
	if p.side != side {
		return
	}
	a.unbindSidePane()
	if a.panelTab != nil && a.panelTab.Peek() == tabSide && a.panel != nil {
		a.panel.Set(false)
	}
}

// pinSidePaneSoon scrolls the side thread to its end on the next layout while
// it is pinned; one pending scroll at a time.
func (a *app) pinSidePaneSoon() {
	p := a.ensureSidePane()
	if a.c == nil || p.pinPending {
		return
	}
	p.pinPending = true
	a.c.After(20*time.Millisecond, func() {
		a.sidePane.pinPending = false
		if a.sidePane.pinned && a.sidePane.list != nil && a.sidePane.list.Valid() {
			a.sidePane.list.ScrollToEnd()
		}
	})
}

// askSide sends text to the side chat: it runs at once, or waits in the side
// chat's queue while one of its turns is in flight.
func (a *app) askSide(side *conversation, text string) {
	if side == nil || !side.side {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if side.busy {
		a.enqueueNext(side, text, nil)
		// The side chat has no visible queue card: a toast says where the
		// message went.
		if a.c != nil {
			a.c.Toast(tr("Queued: the side chat answers after this turn", "已排队：侧聊将在本轮结束后回答"))
		}
		return
	}
	a.beginSendWith(side, text, nil)
}

// sendSideComposer sends the Chat tab's draft to the side chat, handling
// /side off there.
func (a *app) sendSideComposer(side *conversation) {
	if side == nil {
		return
	}
	p := a.ensureSidePane()
	text := strings.TrimSpace(p.draft.Peek())
	if text == "" {
		return
	}
	p.draft.Set("")
	side.draft = ""
	low := strings.ToLower(text)
	switch low {
	case "/side off", "/side close", "/side exit":
		a.closeSide("", a.conversationByID(side.sideParent))
		return
	case "/stop":
		a.stopSide(side)
		return
	}
	if low != "/side" && strings.HasPrefix(low, "/side ") {
		// "/side <question>" in the side composer asks the question here.
		if q := strings.TrimSpace(text[len("/side "):]); q != "" {
			a.askSide(side, q)
			return
		}
	}
	a.askSide(side, text)
}

// stopSide cancels the side chat's run in flight, leaving the main chat's
// run alone.
func (a *app) stopSide(side *conversation) {
	if side != nil && side.busy {
		a.cancelRun(side.id)
	}
}

// useSideModelID switches a side chat to the configured model entry id: at
// once when it is idle, or queued on the side chat while it runs. It reports
// whether the model changed or the switch was queued.
func (a *app) useSideModelID(side *conversation, id string) bool {
	if side == nil || !side.side || a.cfgCopy().modelIndex(id) < 0 {
		return false
	}
	if a.chatModelID(side) == id {
		return false
	}
	if side.busy {
		a.queueModelSwitch(side, id)
		return true
	}
	return a.switchChatToModelID(side, id)
}
