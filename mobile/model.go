package main

import (
	"context"
	"errors"
	"time"

	"yy/internal/remoteclient"
)

// loadModels reads the desktop's configured models for the chat (or for new
// chats when sid is empty). Failures stay in the picker so the chat itself
// keeps working; a revoked token goes back to pairing.
func (a *app) loadModels(c *remoteclient.Client, sid string, gen int64) {
	if c == nil {
		return
	}
	a.models.Set(nil)
	a.modelCur.Set("")
	a.modelName.Set("")
	a.modelErr.Set("")
	a.modelLoading.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := c.ListModels(ctx, sid)
		a.post(func() {
			if a.gen.Load() != gen || a.client() != c {
				return
			}
			a.modelLoading.Set(false)
			if err != nil {
				if errors.Is(err, remoteclient.ErrUnauthorized) {
					a.failClient(c, err)
					return
				}
				a.modelErr.Set(a.friendlyErrText(err))
				return
			}
			a.models.Set(res.Models)
			cur := res.Current
			if cur == "" {
				for _, m := range res.Models {
					if m.Active {
						cur = m.ID
						break
					}
				}
			}
			a.modelCur.Set(cur)
			for _, m := range res.Models {
				if m.ID == cur {
					a.modelName.Set(modelLabel(m))
					break
				}
			}
		})
	}()
}

// openModelPicker opens the model picker and refreshes the model list of the
// chat on screen.
func (a *app) openModelPicker() {
	c := a.client()
	if c == nil {
		return
	}
	a.closeErr()
	a.modelOpen.Set(true)
	a.loadModels(c, a.sessionID.Peek(), a.gen.Load())
}

// pickModel switches the chat on screen to modelID.
func (a *app) pickModel(id string) {
	if id == "" || a.modelBusy.Peek() {
		return
	}
	c := a.client()
	if c == nil {
		return
	}
	if id == a.modelCur.Peek() {
		a.modelOpen.Set(false)
		return
	}
	a.modelBusy.Set(true)
	sid := a.sessionID.Peek()
	gen := a.gen.Load()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		label, err := c.PickModel(ctx, sid, id)
		a.post(func() {
			if a.gen.Load() != gen || a.client() != c {
				return
			}
			a.modelBusy.Set(false)
			if err != nil {
				if errors.Is(err, remoteclient.ErrUnauthorized) {
					a.failClient(c, err)
					return
				}
				a.showErr("切换模型失败", a.friendlyErrText(err),
					errAction{Label: "重试", Fn: func() { a.pickModel(id) }},
					errAction{Label: "知道了"})
				return
			}
			if label == "" {
				for _, m := range a.models.Peek() {
					if m.ID == id {
						label = modelLabel(m)
						break
					}
				}
			}
			if label == "" {
				label = id
			}
			ms := a.models.Peek()
			cp := make([]remoteclient.ModelInfo, len(ms))
			copy(cp, ms)
			for i := range cp {
				cp[i].Active = cp[i].ID == id
			}
			a.models.Set(cp)
			a.modelCur.Set(id)
			a.modelName.Set(label)
			a.modelOpen.Set(false)
			if a.ctx != nil {
				a.ctx.Toast("模型：" + label)
			}
		})
	}()
}
