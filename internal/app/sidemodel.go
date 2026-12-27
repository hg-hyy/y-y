// The side-chat model: new side chats (/side, /review) use a model configured
// on its own instead of inheriting the model of the main chat they sit
// beside. Picking a model in a side chat changes the side model (saved for
// later side chats) while the main chat, its active default and the model
// list keep their own state.
package app

// sideModelID is the model entry a new side chat uses: the configured side
// model when it is still in the list, else the active entry (a config that
// has not picked a side model yet).
func (a *app) sideModelID() string {
	cfg := a.cfgCopy()
	if e, ok := cfg.modelByID(cfg.SideModel); ok {
		return e.ID
	}
	return cfg.ActiveModel
}

// sideModelEntry is the configured side model, falling back to the active
// entry (or the top-level fields) for a config without a valid side pick.
func (c config) sideModelEntry() modelEntry {
	if e, ok := c.modelByID(c.SideModel); ok {
		return e
	}
	if e, ok := c.activeModel(); ok {
		return e
	}
	return modelEntry{Model: c.Model}
}

// setSideChatModelID makes entry id the model new side chats use and saves
// it: the main chat's active model, its default for new chats and side chats
// already open are left as they are. It reports whether the pick was valid.
func (a *app) setSideChatModelID(id string) bool {
	cfg := a.cfgCopy()
	e, ok := cfg.modelByID(id)
	if !ok {
		return false
	}
	if cfg.SideModel == id {
		return true
	}
	next := cfg.cloneModels()
	next.SideModel = id
	a.cfgMu.Lock()
	a.cfg = next
	a.cfgMu.Unlock()
	if a.settingsUI != nil {
		a.settingsUI.modelListRev.Set(a.settingsUI.modelListRev.Peek() + 1)
	}
	if err := persistModelConfig(next); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		}
		return true
	}
	if a.c != nil {
		a.c.Toast(tr("Side-chat model: ", "侧聊模型：") + e.displayName() + tr(" — used by new side chats", " — 新建侧聊使用"))
	}
	return true
}

// switchSideChatModel makes side chat c talk to next's active entry and makes
// that entry the side-chat model for later side chats. The main chat's active
// entry and default for new chats are restored before the config is kept, so
// only the side model changes; c's session starts over on its new model.
func (a *app) switchSideChatModel(c *conversation, next config, label string) bool {
	id := next.ActiveModel
	if c == nil || !c.side || id == "" || next.modelIndex(id) < 0 {
		return false
	}
	prev := a.cfgCopy()
	if i := next.modelIndex(prev.ActiveModel); i >= 0 {
		next.activateEntry(i)
	}
	next.SideModel = id
	a.cfgMu.Lock()
	a.cfg = next
	a.cfgMu.Unlock()
	c.modelID = id
	a.forgetChatSession(c.id)
	a.persistMeta(c)
	a.syncModels(next)
	a.applyChatModelState()
	// The Chat tab's model label follows the side chat it shows.
	if p := a.ensureSidePane(); p.side == c && p.model != nil {
		p.model.Set(a.sideModelLabel(c))
	}
	if err := persistModelConfig(next); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		}
		return true
	}
	if a.c != nil {
		a.c.Toast(tr("Side-chat model: ", "侧聊模型：") + label + tr(" — this side chat and new ones use it", " — 当前与新建侧聊使用"))
	}
	return true
}
