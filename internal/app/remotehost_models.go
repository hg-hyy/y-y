package app

import (
	"context"
	"errors"

	"yy/internal/remote"
)

// Models lists the desktop's configured model entries and the entry a chat
// uses: the chat's own pick, or the default for a new chat.
func (h *appRemoteHost) Models(_ context.Context, sid string) (remote.ModelsResult, error) {
	a := h.a
	var res remote.ModelsResult
	var err error
	a.onUI(func() {
		cfg := a.cfgCopy()
		current := cfg.ActiveModel
		if sid != "" {
			c, cerr := a.remoteConversation(sid)
			if cerr != nil {
				err = cerr
				return
			}
			current = a.chatModelID(c)
		}
		res.Current = current
		for _, e := range cfg.Models {
			res.Models = append(res.Models, remote.ModelInfo{
				ID: e.ID, Name: e.displayName(), Model: e.Model, Active: e.ID == current,
			})
		}
	})
	return res, err
}

// PickModel switches a chat (or, when sid is empty, the default for new
// chats) to the configured entry modelID. It never touches the approval
// mode, the sandbox or trust.
func (h *appRemoteHost) PickModel(_ context.Context, sid, modelID string) (string, error) {
	a := h.a
	var label string
	var err error
	a.onUI(func() {
		cfg := a.cfgCopy()
		idx := cfg.modelIndex(modelID)
		if idx < 0 {
			err = errors.New("unknown model")
			return
		}
		label = cfg.Models[idx].displayName()
		if label == "" {
			label = cfg.Models[idx].Model
		}
		if sid != "" {
			c, cerr := a.remoteConversation(sid)
			if cerr != nil {
				err = cerr
				return
			}
			if a.chatModelID(c) != modelID {
				a.switchChatToModelID(c, modelID)
			}
			return
		}
		if cfg.ActiveModel != modelID {
			a.switchDefaultModel(modelID)
		}
	})
	return label, err
}
