// Importing and exporting the configured models: the model page writes its
// list to a JSON file the person picks and reads one back, adding models it
// does not have and updating the ones whose endpoint it already knows. API
// keys are never exported, since they live sealed in auth.json; a key in an
// imported file is accepted and sealed the same way a typed one is.
package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// The export file's marker and format version: a file of another kind or a
// newer version is refused rather than half read.
const (
	modelConfigKind    = "yy.model-config"
	modelConfigVersion = 1
	// modelConfigMaxBytes bounds an imported file so a wrong pick cannot
	// load an arbitrary large file into memory.
	modelConfigMaxBytes = 1 << 20
)

// modelConfigFile is what an exported model config holds: the list of
// endpoints and which of them was active. Records keep their original ID so
// the active mark can be read back; import keeps the current active model.
type modelConfigFile struct {
	Kind        string              `json:"kind"`
	Version     int                 `json:"version"`
	ActiveModel string              `json:"activeModel,omitempty"`
	Models      []modelConfigRecord `json:"models"`
}

// modelConfigRecord is one model in an exported or imported config. APIKey
// is left out of exports; an imported file may carry it and the key is then
// sealed into auth.json like one typed in the editor.
type modelConfigRecord struct {
	ID              string `json:"id,omitempty"`
	Name            string `json:"name,omitempty"`
	Provider        string `json:"provider,omitempty"`
	API             string `json:"api,omitempty"`
	BaseURL         string `json:"baseURL"`
	Model           string `json:"model"`
	ContextWindow   int    `json:"context_window,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	RetryModel      string `json:"retry_model,omitempty"`
	APIKey          string `json:"apiKey,omitempty"`
}

// encodeModelConfig turns cfg's model list into the JSON text an export
// writes. Keys are left out: the file is meant to be shareable.
func encodeModelConfig(cfg config) ([]byte, error) {
	out := modelConfigFile{Kind: modelConfigKind, Version: modelConfigVersion}
	for _, e := range cfg.Models {
		out.Models = append(out.Models, modelConfigRecord{
			ID:              e.ID,
			Name:            strings.TrimSpace(e.Name),
			Provider:        e.providerOr(),
			API:             e.apiName(),
			BaseURL:         strings.TrimSpace(e.BaseURL),
			Model:           strings.TrimSpace(e.Model),
			ContextWindow:   normalizeContextWindow(e.ContextWindow),
			ReasoningEffort: normalizeEffort(e.ReasoningEffort),
			RetryModel:      strings.TrimSpace(e.RetryModel),
		})
	}
	if e, ok := cfg.activeModel(); ok {
		out.ActiveModel = e.ID
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// decodeModelConfig reads an export file back: it checks the marker and
// version, that every model names an http(s) endpoint and a model, and
// returns the records normalized. A UTF-8 byte order mark is tolerated.
func decodeModelConfig(data []byte) (modelConfigFile, error) {
	var f modelConfigFile
	data = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(data), []byte("\xef\xbb\xbf")))
	if len(data) == 0 {
		return f, errors.New(tr("The file is empty.", "文件为空。"))
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, errors.New(tr("The file is not valid JSON.", "文件不是有效的 JSON。"))
	}
	if f.Kind != modelConfigKind {
		return f, errors.New(tr("The file is not a model config exported by yy.", "该文件不是 yy 导出的模型配置。"))
	}
	if f.Version <= 0 {
		f.Version = 1
	}
	if f.Version > modelConfigVersion {
		return f, errors.New(tr("The file comes from a newer version of yy.", "该文件来自更新版本的 yy。"))
	}
	if len(f.Models) == 0 {
		return f, errors.New(tr("The file has no models.", "文件中没有模型。"))
	}
	for i := range f.Models {
		r := &f.Models[i]
		r.ID = strings.TrimSpace(r.ID)
		r.Name = strings.TrimSpace(r.Name)
		r.Provider = strings.TrimSpace(r.Provider)
		if r.Provider == "" {
			r.Provider = "openai"
		}
		r.API = normalizeAPI(r.API)
		r.BaseURL = strings.TrimSpace(r.BaseURL)
		r.Model = strings.TrimSpace(r.Model)
		r.ContextWindow = normalizeContextWindow(r.ContextWindow)
		r.ReasoningEffort = normalizeEffort(r.ReasoningEffort)
		r.RetryModel = strings.TrimSpace(r.RetryModel)
		r.APIKey = strings.TrimSpace(r.APIKey)
		if !validModelBaseURL(r.BaseURL) {
			return f, errors.New(tr("Model ", "第 ") + itoa(i+1) +
				tr(" does not have an http:// or https:// address.", " 个模型没有以 http:// 或 https:// 开头的接口地址。"))
		}
		if r.Model == "" {
			return f, errors.New(tr("Model ", "第 ") + itoa(i+1) + tr(" has no model name.", " 个模型没有填写模型名称。"))
		}
	}
	return f, nil
}

// modelNameTaken reports whether a model other than index skip is displayed
// under name, ignoring case.
func modelNameTaken(models []modelEntry, skip int, name string) bool {
	for i, e := range models {
		if i == skip {
			continue
		}
		if strings.EqualFold(e.displayName(), name) {
			return true
		}
	}
	return false
}

// uniqueModelName returns name, or name with a number after it when a model
// already uses it.
func uniqueModelName(models []modelEntry, name string) string {
	if !modelNameTaken(models, -1, name) {
		return name
	}
	for n := 2; ; n++ {
		cand := name + " (" + itoa(n) + ")"
		if !modelNameTaken(models, -1, cand) {
			return cand
		}
	}
}

// mergeModelConfig folds an imported config into cfg: a model whose
// endpoint (address and model) is already configured takes the imported
// name, window, effort and retry model, keeping its ID and key; any other
// is added with a new ID. Imported names never clash with a model already
// configured. It reports how many models were added and how many updated.
func mergeModelConfig(cfg *config, f modelConfigFile) (added, updated int) {
	for _, r := range f.Models {
		idx := -1
		for i, e := range cfg.Models {
			if strings.EqualFold(strings.TrimSpace(e.BaseURL), r.BaseURL) &&
				strings.EqualFold(strings.TrimSpace(e.Model), r.Model) {
				idx = i
				break
			}
		}
		if idx >= 0 {
			e := cfg.Models[idx]
			if r.Name != "" && !modelNameTaken(cfg.Models, idx, r.Name) {
				e.Name = r.Name
			}
			e.Provider = r.Provider
			e.API = r.API
			e.ContextWindow = r.ContextWindow
			e.ReasoningEffort = r.ReasoningEffort
			e.RetryModel = r.RetryModel
			if r.APIKey != "" {
				e.APIKey = r.APIKey
			}
			cfg.Models[idx] = e
			updated++
			continue
		}
		name := r.Name
		if name == "" {
			if modelNameTaken(cfg.Models, -1, r.Model) {
				name = uniqueModelName(cfg.Models, r.Model)
			}
		} else {
			name = uniqueModelName(cfg.Models, name)
		}
		cfg.Models = append(cfg.Models, modelEntry{
			ID: nextModelID(cfg.Models), Name: name, Provider: r.Provider, API: r.API,
			BaseURL: r.BaseURL, Model: r.Model, ContextWindow: r.ContextWindow,
			ReasoningEffort: r.ReasoningEffort, RetryModel: r.RetryModel, APIKey: r.APIKey,
		})
		added++
	}
	return added, updated
}

// exportModelConfig asks where to save the model config and writes it
// there, without API keys. The save dialog runs on its own goroutine and
// the outcome reports back on the window's thread.
func (a *app) exportModelConfig() {
	data, err := encodeModelConfig(a.cfgCopy())
	if err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not export the model config: ", "无法导出模型配置：") + err.Error())
		}
		return
	}
	win := a.win
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       tr("Export model config", "导出模型配置"),
			Parent:      win,
			DefaultPath: filepath.Join(homeDir(), "yy-models.json"),
			Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
		})
		if err != nil || dst == "" {
			return
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			msg := err.Error()
			a.post(func() {
				if a.c != nil {
					a.c.Toast(tr("Could not export the model config: ", "无法导出模型配置：") + msg)
				}
			})
			return
		}
		a.post(func() {
			if a.c != nil {
				a.c.Toast(tr("Exported the model config to ", "已导出模型配置到 ") + dst +
					tr(" (API keys are not exported).", "（不含 API 密钥）。"))
			}
		})
	}()
}

// importModelConfig asks for a model config file and merges it into the
// configured models.
func (a *app) importModelConfig() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   tr("Import model config", "导入模型配置"),
			Parent:  win,
			Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		fail := func(err error) {
			msg := err.Error()
			a.post(func() {
				if a.c != nil {
					a.c.Toast(tr("Could not import the model config: ", "无法导入模型配置：") + msg)
				}
			})
		}
		info, err := os.Stat(paths[0])
		if err != nil {
			fail(err)
			return
		}
		if info.Size() > modelConfigMaxBytes {
			fail(errors.New(tr("The file is too large.", "文件过大。")))
			return
		}
		data, err := os.ReadFile(paths[0])
		if err != nil {
			fail(err)
			return
		}
		a.post(func() {
			added, updated, err := a.importModelConfigData(data)
			if a.c == nil {
				return
			}
			if err != nil {
				a.c.Toast(tr("Could not import the model config: ", "无法导入模型配置：") + err.Error())
				return
			}
			a.c.Toast(importModelSummary(added, updated))
		})
	}()
}

// importModelSummary says what an import did and reminds that keys did not
// travel with the file.
func importModelSummary(added, updated int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, tr("added ", "新增 ")+itoa(added))
	}
	if updated > 0 {
		parts = append(parts, tr("updated ", "更新 ")+itoa(updated))
	}
	if len(parts) == 0 {
		return tr("No models were imported.", "没有导入模型。")
	}
	return tr("Imported models: ", "已导入模型：") + strings.Join(parts, tr(", ", "，")) +
		tr(". Enter API keys for models that need one.", "。需要密钥的模型请重新填写 API 密钥。")
}

// importModelConfigData merges an exported model config into the running
// config, saves it and tells the app to follow it. It reports how many
// models were added and how many updated.
func (a *app) importModelConfigData(data []byte) (added, updated int, err error) {
	f, err := decodeModelConfig(data)
	if err != nil {
		return 0, 0, err
	}
	a.cfgMu.Lock()
	next := a.cfg.cloneModels()
	added, updated = mergeModelConfig(&next, f)
	next.projectActive()
	a.cfg = next
	cfg := a.cfg
	a.cfgMu.Unlock()
	if err := persistModelConfig(cfg); err != nil {
		return added, updated, err
	}
	a.applyModelState(cfg)
	return added, updated, nil
}
