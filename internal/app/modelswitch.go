// Model switching while a run is in flight (G-09): the switch is queued on
// the chat and applied once no run is left, so the streaming turn and the
// approvals it already bound stay on the old model.
package app

// queueModelSwitch remembers the switch on the chat whose run is in flight;
// done applies it once no run is left.
func (a *app) queueModelSwitch(c *conversation, arg string) {
	c.pendingModel = arg
	if a.c != nil {
		label := arg
		if idx := a.cfg.modelIndex(arg); idx >= 0 {
			label = a.cfg.Models[idx].displayName()
		}
		prefix := tr("Model: ", "模型：")
		if c != nil && c.side {
			prefix = tr("Side-chat model: ", "侧聊模型：")
		}
		a.c.Toast(prefix + label + tr(" — switches when the current run finishes", " — 当前任务结束后切换"))
	}
}

// applyPendingModels applies every queued switch; it runs on the main thread
// once the last run has finished, so no streaming turn or approval is bound
// to the model being replaced.
func (a *app) applyPendingModels() {
	for _, c := range a.convs.Peek() {
		if c.pendingModel == "" {
			continue
		}
		arg := c.pendingModel
		c.pendingModel = ""
		if a.cfgCopy().modelIndex(arg) >= 0 {
			a.switchChatToModelID(c, arg)
		} else {
			a.switchChatToModel(c, arg)
		}
	}
}
