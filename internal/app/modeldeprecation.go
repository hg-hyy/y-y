// Deprecated model hints: models.json may mark a model deprecated and name
// the model to use instead. yy keeps running the model - it does not fail or
// refuse silently - and says so where the model is shown or used: /model,
// /doctor and above the reply of a turn that runs on it.
package app

import (
	"yy/internal/models"
)

// modelDeprecationHint is the one-line hint for a deprecated model, or ""
// when the model is current or not listed.
func modelDeprecationHint(name string) string {
	replacedBy, deprecated := models.Load().Deprecation(name)
	if !deprecated {
		return ""
	}
	if replacedBy != "" {
		return tr("Model ", "模型 ") + name + tr(" is deprecated; use ", " 已弃用，建议改用 ") + replacedBy + tr(" instead.", "。")
	}
	return tr("Model ", "模型 ") + name + tr(" is deprecated.", " 已弃用。")
}

// noteDeprecatedModel shows the deprecation hint above the reply of turn t
// when the model is marked deprecated. The turn still runs: the person sees
// the warning instead of a silent failure or switch.
func (a *app) noteDeprecatedModel(t *turn, model string) {
	hint := modelDeprecationHint(model)
	if hint == "" || t.note == nil {
		return
	}
	a.post(func() { t.note.Set(hint) })
}
