package app

import (
	"reflect"
	"strings"

	"yy/internal/compact"
)

// Per-chat model selection: every chat keeps the model entry it talks to, so
// switching the model in one chat leaves the others as they were. The config's
// active entry stays the default for new chats; each model entry gets its own
// model instance (its own agent, sessions, compactor and context window), so
// two chats on different models run side by side without disturbing each
// other's context.

// chatModelID is the model entry the chat talks to: its own pick when that
// entry is still configured, else the active entry of the config.
func (a *app) chatModelID(c *conversation) string {
	cfg := a.cfgCopy()
	if c != nil && c.modelID != "" && cfg.modelIndex(c.modelID) >= 0 {
		return c.modelID
	}
	return cfg.ActiveModel
}

// chatConfig returns the config a chat runs with: a snapshot of the app's
// settings with the chat's own model entry projected onto the model fields.
func (a *app) chatConfig(c *conversation) config {
	cfg := a.cfgCopy()
	id := ""
	if c != nil {
		id = c.modelID
	}
	if id == "" || id == cfg.ActiveModel {
		return cfg
	}
	if idx := cfg.modelIndex(id); idx >= 0 {
		cfg.activateEntry(idx)
	}
	return cfg
}

// defaultModel returns the instance of the config's active entry. It is read
// under modelMu because syncModels moves instances between it and chatModels
// when the active entry changes.
func (a *app) defaultModel() *model {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	return a.model
}

// chatModel returns the model instance of a chat: the app's default instance
// when the chat uses the active entry, else the per-entry instance made on
// first use.
func (a *app) chatModel(c *conversation) *model {
	cfg := a.chatConfig(c)
	id := cfg.ActiveModel
	active := a.cfgCopy().ActiveModel
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if a.model == nil {
		a.model = &model{cfg: cfg}
		a.model.window.Store(int64(cfg.contextWindow()))
	}
	if id == "" || id == active {
		return a.model
	}
	md := a.chatModels[id]
	if md == nil {
		if a.chatModels == nil {
			a.chatModels = make(map[string]*model)
		}
		md = &model{cfg: cfg}
		md.window.Store(int64(cfg.contextWindow()))
		a.chatModels[id] = md
	}
	return md
}

// forgetChatSession drops a chat's agent session wherever it lives (its
// current model or one it used before), unbinding it from the transcript, so
// the next run starts its context again.
func (a *app) forgetChatSession(conv int) {
	a.modelMu.Lock()
	instances := make([]*model, 0, len(a.chatModels)+1)
	if a.model != nil {
		instances = append(instances, a.model)
	}
	for _, md := range a.chatModels {
		instances = append(instances, md)
	}
	a.modelMu.Unlock()
	for _, md := range instances {
		if sess := md.forgetSession(conv); sess != nil && a.history != nil {
			a.history.Unbind(sess)
		}
	}
}

// rebuildChatModels drops every built agent so the next run builds it again
// with the current mode and settings, keeping the chats' sessions.
func (a *app) rebuildChatModels() {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if a.model != nil {
		a.model.rebuild()
	}
	for _, md := range a.chatModels {
		md.rebuild()
	}
}

// setCompactionAll applies the compaction setting to every model instance:
// it is a global setting, so all chats' next runs compact at the new
// threshold.
func (a *app) setCompactionAll(c compactionConfig) {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if a.model != nil {
		a.model.setCompaction(c)
	}
	for _, md := range a.chatModels {
		md.setCompaction(c)
	}
}

// closeAllModels releases every model instance's resources, as the app shuts
// down.
func (a *app) closeAllModels() {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if a.model != nil {
		a.model.closeResources()
	}
	for _, md := range a.chatModels {
		md.closeResources()
	}
}

// syncModels brings the model instances in step with the config after a
// settings or model change: the instance of the active entry is model, other
// entries keep theirs in chatModels. An instance whose endpoint, key or model
// changed starts over (its chats' sessions are dropped); an instance whose
// other settings changed only rebuilds its agent, keeping the sessions.
func (a *app) syncModels(cfg config) {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if a.model == nil {
		a.model = &model{cfg: cfg}
		a.model.window.Store(int64(cfg.contextWindow()))
	}
	if a.chatModels == nil {
		a.chatModels = make(map[string]*model)
	}
	// Move the default instance to its entry when the active entry changed,
	// and make the new active entry's instance (made earlier by a chat that
	// picked it) the default one: the chats on the old entry keep their
	// sessions in the instance moved aside.
	a.model.mu.Lock()
	oldID := a.model.cfg.ActiveModel
	a.model.mu.Unlock()
	if oldID != "" && oldID != cfg.ActiveModel && cfg.modelIndex(oldID) >= 0 {
		a.chatModels[oldID] = a.model
		if next, ok := a.chatModels[cfg.ActiveModel]; ok {
			delete(a.chatModels, cfg.ActiveModel)
			a.model = next
		} else {
			a.model = &model{cfg: cfg}
			a.model.window.Store(int64(cfg.contextWindow()))
		}
	}
	a.syncModelLocked(a.model, cfg)
	for id, md := range a.chatModels {
		if cfg.modelIndex(id) < 0 {
			// The entry is gone: no chat can talk to it any more.
			md.mu.Lock()
			md.agent = nil
			md.sessions = nil
			md.closeResources()
			md.mu.Unlock()
			delete(a.chatModels, id)
			continue
		}
		desired := cfg
		desired.activateEntry(desired.modelIndex(id))
		a.syncModelLocked(md, desired)
	}
}

// syncModelLocked updates one model instance to desired, the config with the
// instance's entry projected. Callers hold a.modelMu.
func (a *app) syncModelLocked(md *model, desired config) {
	if md == nil {
		return
	}
	md.mu.Lock()
	defer md.mu.Unlock()
	old := md.cfg
	if reflect.DeepEqual(old, desired) {
		return
	}
	md.cfg = desired
	md.window.Store(int64(desired.contextWindow()))
	md.agent = nil
	md.closeResources()
	if modelIdentity(old) != modelIdentity(desired) {
		// A different endpoint, key or model: the chats' sessions start
		// over, as switching models does.
		md.sessions = nil
	}
}

// modelIdentity is the part of a config that names the model a run talks to:
// changing any of it makes a chat's old session meaningless.
func modelIdentity(c config) string {
	return c.Provider + "\x00" + c.API + "\x00" + c.BaseURL + "\x00" + c.APIKey + "\x00" +
		c.Model + "\x00" + c.RetryModel
}

// switchChatModel applies next as the config and makes chat c talk to its
// active entry: the chat's session starts over on the new model, its meta
// keeps the pick, and the entry becomes the default for new chats. Other
// chats keep their own models and sessions.
func (a *app) switchChatModel(c *conversation, next config, label string) bool {
	if c == nil {
		return false
	}
	if c.side {
		return a.switchSideChatModel(c, next, label)
	}
	a.cfgMu.Lock()
	a.cfg = next
	a.cfgMu.Unlock()
	c.modelID = next.ActiveModel
	a.forgetChatSession(c.id)
	a.persistMeta(c)
	a.syncModels(next)
	a.applyChatModelState()
	if err := persistModelConfig(next); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		}
		return true
	}
	if a.c != nil {
		a.c.Toast(tr("Model: ", "模型：") + label + tr(" — the context of this chat starts again", " — 本聊天的上下文将重新开始"))
	}
	return true
}

// switchChatToModelID makes chat c talk to the configured entry id at once.
func (a *app) switchChatToModelID(c *conversation, id string) bool {
	if c == nil {
		return false
	}
	cfg := a.cfgCopy()
	if a.chatModelID(c) == id || cfg.modelIndex(id) < 0 {
		return false
	}
	next := cfg.cloneModels()
	next.activateEntry(next.modelIndex(id))
	return a.switchChatModel(c, next, next.modelLabel())
}

// switchChatToModel makes chat c talk to the configured entry named name, or
// else to a new model name on the chat's own endpoint. The new name clones
// the chat's current entry instead of editing it, so other chats on the same
// entry keep their model.
func (a *app) switchChatToModel(c *conversation, name string) bool {
	if c == nil {
		return false
	}
	cfg := a.cfgCopy()
	cur := a.chatConfig(c)
	for _, e := range cfg.Models {
		if e.ID == name || (e.displayName() != "" && strings.EqualFold(e.displayName(), name)) {
			return a.switchChatToModelID(c, e.ID)
		}
	}
	if name == cur.Model || name == cur.modelLabel() {
		return false
	}
	next := cfg.cloneModels()
	idx := next.modelIndex(cur.ActiveModel)
	if idx < 0 {
		idx = next.activeIndex()
	}
	if idx < 0 {
		return false
	}
	e := next.Models[idx]
	e.ID = nextModelID(next.Models)
	e.Name = ""
	e.Model = name
	next.Models = append(next.Models, e)
	next.activateEntry(len(next.Models) - 1)
	return a.switchChatModel(c, next, name)
}

// switchDefaultModel makes entry id the active model for new chats: the
// default of chats that have not picked one. Existing chats keep their own
// picks and sessions.
func (a *app) switchDefaultModel(id string) bool {
	cfg := a.cfgCopy()
	idx := cfg.modelIndex(id)
	if idx < 0 || cfg.ActiveModel == id {
		return false
	}
	next := cfg.cloneModels()
	next.activateEntry(idx)
	a.cfgMu.Lock()
	a.cfg = next
	a.cfgMu.Unlock()
	a.syncModels(next)
	a.applyChatModelState()
	if err := persistModelConfig(next); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		}
	}
	return true
}

// chatWindow is the context window the chat's model measures against: the
// chat's own override, the model's table window, else the 128K fallback.
func (a *app) chatWindow(c *conversation) int {
	if md := a.chatModel(c); md != nil {
		if w := md.getWindow(); w > 0 {
			return w
		}
	}
	if w := modelWindow(a.chatConfig(c).Model); w > 0 {
		return w
	}
	return compact.DefaultWindowTokens
}

// applyChatModelState makes the window's model controls follow the chat on
// show: its model's name, context window, context size stop and effort.
func (a *app) applyChatModelState() {
	cfg := a.chatConfig(a.cur)
	if a.modelName != nil {
		a.modelName.Set(cfg.modelLabel())
	}
	md := a.chatModel(a.cur)
	if a.ctxWin != nil {
		a.ctxWin.Set(md.getWindow())
	}
	a.ctxStopIdx = contextStopForConfig(cfg)
	if a.fCtxStop != nil {
		a.fCtxStop.Set(float64(a.ctxStopIdx))
	}
	if a.fEffort != nil {
		a.fEffort.Set(cfg.ReasoningEffort)
	}
	a.refreshTodos()
}
