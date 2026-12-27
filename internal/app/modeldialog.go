// The model list of the settings page and its editor: each configured
// endpoint is a row, one of them active; Add model and Edit open a dialog
// of their own that saves on its own, and Delete asks first. Export and
// Import beside Add model move the list to and from a JSON file.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// modelEffortOptions are the reasoning efforts the editor offers: the
// model's own default (""), then every effort a request may ask for.
var modelEffortOptions = append([]string{""}, effortValues...)

const (
	modelRowH     = 52
	modelRowGap   = 6
	modelListMaxH = 216
)

// modelCountText names how many models are configured.
func modelCountText(n int) string {
	if n == 1 {
		return tr("1 model", "1 个模型")
	}
	return itoa(n) + tr(" models", " 个模型")
}

// settingsModels is the model page's first card: the configured models,
// the active one marked, each with Edit and Delete, and Add model above
// them. Clicking a model makes it active.
func (a *app) settingsModels() {
	st := a.settingsState()
	ui.Dynamic(func() {
		_ = st.modelListRev.Get()
		cfg := a.cfgCopy()
		active := cfg.activeIndex()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(modelCountText(len(cfg.Models))).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			ui.Spacer()
			ui.Button(tr("Add model", "新增模型")).OnClick(func() { a.openModelEditor("") })
			ui.Button(tr("Export config", "导出配置")).
				Tooltip(tr("Save the model list to a file, without API keys", "把模型列表导出为文件（不含 API 密钥）")).
				OnClick(a.exportModelConfig)
			ui.Button(tr("Import config", "导入配置")).
				Tooltip(tr("Add or update models from an exported file", "从导出的文件导入或更新模型")).
				OnClick(a.importModelConfig)
		})
		if len(cfg.Models) == 0 {
			ui.Text(tr("No models yet. Add one to talk to a model.", "还没有模型，新增一个即可开始对话。")).
				Style(s.FontSize(11.5), s.TextColor(fgFaint))
			return
		}
		a.sideModelRow(cfg)
		h := float32(len(cfg.Models))*modelRowH + float32(len(cfg.Models)-1)*modelRowGap
		if h > modelListMaxH {
			h = modelListMaxH
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(h), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(modelRowGap)).Children(func() {
				for i, e := range cfg.Models {
					a.modelListRow(e, i == active, len(cfg.Models) <= 1)
				}
			})
		})
		ui.Text(tr("Click a model to make it active. Each model keeps its own endpoint address and API key.",
			"点击模型即可切换为当前模型；每个模型有独立的接口地址和 API 密钥。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	})
}

// sideModelRow is the side-chat model picker of the model page: the model
// new side chats use, chosen on its own and kept apart from the main chat's
// active model. Picking one saves it at once and applies to side chats opened
// from then on.
func (a *app) sideModelRow(cfg config) {
	side := cfg.sideModelEntry()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(6, 10), s.Radius(10),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr("Side-chat model", "侧聊模型")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText))
			ui.Text(tr("New side chats (/side) use this model, independent of the main chat.", "新建的侧聊（/side）固定使用这个模型，与主聊天相互独立。")).
				Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
		})
		ui.ButtonBase().Label(tr("Side-chat model: ", "侧聊模型：")+side.displayName()).
			PopoverMenuButton(func(m *ui.Menu) {
				current := a.sideModelID()
				for _, e := range cfg.Models {
					entry := e
					m.Item(entry.displayName()).Checked(entry.ID == current).OnClick(func() { a.setSideChatModelID(entry.ID) })
				}
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
			Style(s.Height(30), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer),
				s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder), s.Hover(s.Background(bgNavHover))).
			Children(func() {
				ui.Text(shortModel(side.displayName())).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1))
				ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(11), s.TextColor(fgFaint))
			})
	})
}

// modelListRow is one configured model: its name and endpoint, lit when
// it is the active one, with Edit and Delete beside it. Delete is off
// while it is the only model, as at least one stays.
func (a *app) modelListRow(e modelEntry, active, sole bool) {
	name := e.displayName()
	attrs := []s.Attr{s.Width(s.Fill), s.Height(modelRowH), s.Align(s.Center), s.Gap(8), s.Padding(0, 10),
		s.Radius(10), s.BorderWidth(1), s.BorderColor(fgLine)}
	if active {
		attrs = append(attrs, s.Background(bgNavActive))
	}
	rowButton := func(label, text string, onClick func()) ui.Element {
		return ui.ButtonBase().Label(label).OnClick(onClick).
			Style(s.Height(28), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
				s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder), s.Hover(s.Background(bgNavHover))).
			Children(func() {
				ui.Text(text).Style(s.FontSize(12), s.TextColor(fgText))
			})
	}
	ui.Row().Style(attrs...).Children(func() {
		ui.ButtonBase().Label(tr("Use ", "使用 ")+name).OnClick(func() { a.useModelID(e.ID) }).
			Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Direction(s.Vertical), s.Align(s.Start),
				s.Justify(s.Center), s.Gap(2), s.Padding(0, 6), s.Radius(8), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgNavHover))).
			Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(1))
					if active {
						ui.Text(tr("Active", "当前")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold),
							s.TextColor(fgAccent), s.NoShrink(true))
					}
				})
				if sum := e.summary(); sum != "" {
					ui.Text(sum).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
				}
			})
		rowButton(tr("Edit ", "编辑 ")+name, tr("Edit", "编辑"), func() { a.openModelEditor(e.ID) })
		del := rowButton(tr("Delete ", "删除 ")+name, tr("Delete", "删除"), func() { a.askDeleteModel(e.ID) })
		del.Disabled(sole)
	})
}

// modelFormField is one labeled control of the model editor: the label
// above the control.
func modelFormField(label string, control func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		control()
	})
}

// modelInputStyle is the look of a text field of the model editor.
func modelInputStyle() s.Attr {
	return s.Of(s.Width(s.Fill), s.Height(32), s.Padding(4, 9), s.Radius(9), s.Background(bgCard),
		s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
}

// modelSelectStyle is the look of a drop-down of the model editor.
func modelSelectStyle() s.Attr {
	return s.Of(s.Width(s.Fill), s.Height(32), s.Radius(9), s.Padding(4, 9), s.Background(bgCard),
		s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.Justify(s.Center), s.Gap(6))
}

// modelEditorHasKey reports whether the model being edited has a key
// saved: the editor then says so, and leaving the key field empty keeps it.
func (a *app) modelEditorHasKey() bool {
	st := a.settingsState()
	if st.editID == "" {
		return false
	}
	e, ok := a.cfgCopy().modelByID(st.editID)
	return ok && strings.TrimSpace(e.APIKey) != ""
}

// modelEditorDialog edits one configured model or adds a new one: a
// dialog of its own over the settings sheet, saved on its own. A form
// with changes refuses a press outside or Escape; Cancel discards it.
func (a *app) modelEditorDialog() {
	st := a.settingsState()
	ui.Dialog(st.editOpen, func(panel ui.Element) {
		panel.Style(s.Width(540), s.MaxWidth(540), s.Padding(18), s.Gap(10))
		ui.Watch(st.editOpen.Get, func(on, _ bool) {
			if !on && st.editDirty() {
				st.editOpen.Set(true)
			}
		})
		ui.Text(func() string {
			if st.editID == "" {
				return tr("New model", "新增模型")
			}
			return tr("Edit model", "编辑模型")
		}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(fgText))
		modelFormField(tr("Name", "名称"), func() {
			ui.TextInput(st.eName).Placeholder(tr("optional, e.g. DeepSeek", "可选，例如 DeepSeek")).
				Label(tr("Display name", "显示名称")).Style(modelInputStyle())
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				modelFormField(tr("Provider", "服务商"), func() {
					ui.SelectNamed(st.eProv, []string{"openai"}, func(v string) string { return v }).
						Label(tr("Model provider", "模型服务商")).Style(modelSelectStyle())
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				modelFormField(tr("API style", "接口类型"), func() {
					ui.SelectNamed(st.eAPI, []string{"chat", "responses"}, func(v string) string {
						if v == "responses" {
							return "Responses"
						}
						return tr("Chat completions", "Chat 补全")
					}).Label(tr("Model API style", "模型接口类型")).Style(modelSelectStyle())
				})
			})
		})
		modelFormField(tr("Base URL", "接口地址"), func() {
			ui.TextInput(st.eBase).Placeholder("https://api.openai.com/v1").
				Label(tr("Model base URL", "模型接口地址")).Style(modelInputStyle())
		})
		modelFormField(tr("API key", "API 密钥"), func() {
			ph := "sk-…"
			if a.modelEditorHasKey() {
				ph = "••••••••"
			}
			ui.TextInput(st.eKey).Placeholder(ph).Password(true).
				Label(tr("Model API key", "模型 API 密钥")).Style(modelInputStyle())
		})
		ui.Show(func() bool { return a.modelEditorHasKey() }, func() {
			ui.Text(tr("A key is saved. Leave this empty to keep it; type a new key to replace it.",
				"已保存密钥，留空保持不变；输入新密钥可替换。")).
				Style(s.FontSize(11), s.TextColor(fgFaint))
		}, nil)
		modelFormField(tr("Model", "模型"), func() {
			ui.TextInput(st.eModel).Placeholder("gpt-4.1-mini").
				Label(tr("Model name", "模型名称")).Style(modelInputStyle())
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				modelFormField(tr("Context window", "上下文窗口"), func() {
					ui.TextInput(st.eWindow).Placeholder(tr("e.g. 128000 · optional", "例如 128000 · 可选")).
						Label(tr("Model context window", "模型上下文窗口")).Style(modelInputStyle())
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				modelFormField(tr("Reasoning effort", "推理强度"), func() {
					ui.SelectNamed(st.eEffort, modelEffortOptions, effortName).
						Label(tr("Model reasoning effort", "模型推理强度")).Style(modelSelectStyle())
				})
			})
		})
		modelFormField(tr("Retry model", "重试模型"), func() {
			ui.TextInput(st.eRetry).Placeholder(tr("optional, used after a failure", "可选，失败后重试使用")).
				Label(tr("Model retry model", "模型重试模型")).Style(modelInputStyle())
		})
		ui.Show(func() bool { return st.eErr.Get() != "" }, func() {
			ui.Text(func() string { return st.eErr.Get() }).Style(s.FontSize(12), s.TextColor(fgDanger))
		}, nil)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
			ui.Button(tr("Test connection", "测试连接")).OnClick(a.testModelEditor)
			ui.Show(func() bool { return st.eTest.Get() != "" }, func() {
				ui.Text(func() string { return st.eTest.Get() }).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2), s.Grow(1), s.MinWidth(0))
			}, nil)
			ui.Spacer()
			ui.Button(tr("Cancel", "取消")).OnClick(a.cancelModelEditor)
			ui.PrimaryButton(tr("Save model", "保存模型")).OnClick(a.saveModelEditor)
		})
	})
}

// formSnapshot is the editor's fields as one string, to tell whether the
// form has changed since it opened.
func (st *settingsState) formSnapshot() string {
	return strings.Join([]string{st.eName.Peek(), st.eProv.Peek(), st.eAPI.Peek(), st.eBase.Peek(),
		st.eKey.Peek(), st.eModel.Peek(), st.eWindow.Peek(), st.eEffort.Peek(), st.eRetry.Peek()}, "\x00")
}

// editDirty reports whether the editor's form differs from what it held
// as it opened.
func (st *settingsState) editDirty() bool {
	return st.formSnapshot() != st.editInit
}

// openModelEditor opens the editor on the model with the given ID, or on
// a new one when id is empty.
func (a *app) openModelEditor(id string) {
	st := a.settingsState()
	e := modelEntry{Provider: "openai", API: "chat"}
	st.editID = ""
	if id != "" {
		got, ok := a.cfgCopy().modelByID(id)
		if !ok {
			return
		}
		e = got
		st.editID = id
	}
	st.eName.Set(e.Name)
	st.eProv.Set(e.providerOr())
	st.eAPI.Set(e.apiName())
	st.eBase.Set(e.BaseURL)
	st.eKey.Set("")
	st.eModel.Set(e.Model)
	st.eWindow.Set(windowInput(e.ContextWindow))
	st.eEffort.Set(normalizeEffort(e.ReasoningEffort))
	st.eRetry.Set(e.RetryModel)
	st.eErr.Set("")
	st.eTest.Set("")
	st.editInit = st.formSnapshot()
	st.editOpen.Set(true)
}

// cancelModelEditor closes the editor without keeping anything; the form
// is marked clean first so the close is not refused.
func (a *app) cancelModelEditor() {
	st := a.settingsState()
	st.editInit = st.formSnapshot()
	st.editOpen.Set(false)
}

// saveModelEditor checks the editor's form and keeps the model: its key
// goes to auth.json, the list to config.json, and the running app follows
// the active model as it now stands.
func (a *app) saveModelEditor() {
	st := a.settingsState()
	name := strings.TrimSpace(st.eName.Peek())
	prov := strings.TrimSpace(st.eProv.Peek())
	if prov == "" {
		prov = "openai"
	}
	api := normalizeAPI(st.eAPI.Peek())
	base := strings.TrimSpace(st.eBase.Peek())
	model := strings.TrimSpace(st.eModel.Peek())
	effort := normalizeEffort(st.eEffort.Peek())
	retry := strings.TrimSpace(st.eRetry.Peek())
	key := strings.TrimSpace(st.eKey.Peek())
	win, err := parseModelWindowInput(st.eWindow.Peek())
	if err != nil {
		st.eErr.Set(tr("Context window must be empty or a whole number from ", "上下文窗口需留空，或为 ") +
			itoa(minContextWindow) + tr(" to ", " 到 ") + itoa(maxContextWindow) + tr(" tokens.", " 之间的整数。"))
		return
	}
	if base == "" || !validModelBaseURL(base) {
		st.eErr.Set(tr("Enter the endpoint address, starting with http:// or https://.",
			"请填写以 http:// 或 https:// 开头的接口地址。"))
		return
	}
	if model == "" {
		st.eErr.Set(tr("Enter the model name.", "请填写模型名称。"))
		return
	}
	display := name
	if display == "" {
		display = model
	}
	a.cfgMu.Lock()
	next := a.cfg.cloneModels()
	idx := next.modelIndex(st.editID)
	for i, e := range next.Models {
		if i == idx {
			continue
		}
		if strings.EqualFold(e.displayName(), display) {
			a.cfgMu.Unlock()
			st.eErr.Set(tr("Another model is already called ", "已有同名模型：") + display)
			return
		}
		if strings.EqualFold(strings.TrimSpace(e.BaseURL), base) && strings.EqualFold(strings.TrimSpace(e.Model), model) {
			a.cfgMu.Unlock()
			st.eErr.Set(tr("Another model already uses ", "已有其他模型使用 ") + base + " · " + model)
			return
		}
	}
	if idx < 0 {
		id := nextModelID(next.Models)
		next.Models = append(next.Models, modelEntry{ID: id, Name: name, Provider: prov, API: api,
			BaseURL: base, Model: model, ContextWindow: win, ReasoningEffort: effort, RetryModel: retry, APIKey: key})
		if next.ActiveModel == "" || next.modelIndex(next.ActiveModel) < 0 {
			next.ActiveModel = id
		}
	} else {
		e := next.Models[idx]
		e.Name = name
		e.Provider = prov
		e.API = api
		e.BaseURL = base
		e.Model = model
		e.ContextWindow = win
		e.ReasoningEffort = effort
		e.RetryModel = retry
		if key != "" {
			e.APIKey = key
		}
		next.Models[idx] = e
	}
	next.projectActive()
	a.cfg = next
	cfg := a.cfg
	a.cfgMu.Unlock()
	if err := persistModelConfig(cfg); err != nil {
		st.eErr.Set(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		return
	}
	a.applyModelState(cfg)
	st.editInit = st.formSnapshot()
	st.editOpen.Set(false)
	if a.c != nil {
		a.c.Toast(tr("Saved model: ", "已保存模型：") + cfg.modelLabel())
	}
}

// askDeleteModel asks before the model with the given ID is deleted; the
// only model is never deleted, so there is always one to talk to.
func (a *app) askDeleteModel(id string) {
	st := a.settingsState()
	cfg := a.cfgCopy()
	if _, ok := cfg.modelByID(id); !ok {
		return
	}
	if len(cfg.Models) <= 1 {
		if a.c != nil {
			a.c.Toast(tr("Keep at least one model.", "至少保留一个模型。"))
		}
		return
	}
	st.delID = id
	st.delOpen.Set(true)
}

// modelDeleteDialog asks about the model Delete was pressed on.
func (a *app) modelDeleteDialog() {
	st := a.settingsState()
	ui.AlertDialog(st.delOpen,
		func() string {
			name := ""
			if e, ok := a.cfgCopy().modelByID(st.delID); ok {
				name = e.displayName()
			}
			return tr("Delete the model ", "删除模型 ") + name + "?"
		},
		tr("Its API key is removed from this computer. Chats already using it are not changed.",
			"它的 API 密钥会从本机移除。已有聊天不会改变。"),
		ui.AlertButton{Label: tr("Cancel", "取消")},
		ui.AlertButton{Label: tr("Delete", "删除"), Destructive: true, OnClick: func() { a.deleteModel(st.delID) }},
	)
}

// deleteModel removes a model from the list and its key from auth.json.
// Deleting the active one makes the first remaining one active; the last
// one is never deleted.
func (a *app) deleteModel(id string) {
	a.cfgMu.Lock()
	next := a.cfg.cloneModels()
	idx := next.modelIndex(id)
	if idx < 0 || len(next.Models) <= 1 {
		a.cfgMu.Unlock()
		return
	}
	wasActive := next.activeIndex() == idx
	next.Models = append(next.Models[:idx], next.Models[idx+1:]...)
	if wasActive {
		next.ActiveModel = ""
	}
	next.activateEntry(next.activeIndex())
	if next.SideModel == id {
		next.SideModel = ""
	}
	next.normalizeSideModel()
	a.cfg = next
	cfg := a.cfg
	a.cfgMu.Unlock()
	a.applyModelState(cfg)
	if err := persistModelConfig(cfg); err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not save the model: ", "无法保存模型：") + err.Error())
		}
		return
	}
	if a.c != nil {
		a.c.Toast(tr("Deleted model. yy now asks ", "已删除模型。yy 现在使用 ") + cfg.modelLabel())
	}
}
