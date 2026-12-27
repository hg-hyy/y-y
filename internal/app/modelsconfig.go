// The configured model endpoints: a list of entries, each with its own
// endpoint address, API style, model and sealed key, one of them active.
// The active entry's values are mirrored on the config's top-level fields
// (BaseURL, APIKey, Model, ...) so everything that asks the model reads
// the active endpoint without knowing about the list.
package app

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// modelEntry is one configured model endpoint. Its API key is never
// written to config.json (json:"-"): it is sealed in auth.json under the
// entry's ID (see authfile.go).
type modelEntry struct {
	ID              string `json:"id"`
	Name            string `json:"name,omitempty"`
	Provider        string `json:"provider,omitempty"`
	API             string `json:"api,omitempty"`
	BaseURL         string `json:"baseURL"`
	Model           string `json:"model"`
	ContextWindow   int    `json:"context_window,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	RetryModel      string `json:"retry_model,omitempty"`
	APIKey          string `json:"-"`
}

// displayName is how the model is listed and chosen: its name, or the
// model name when it has none.
func (e modelEntry) displayName() string {
	if n := strings.TrimSpace(e.Name); n != "" {
		return n
	}
	return strings.TrimSpace(e.Model)
}

// providerOr is the endpoint kind, "openai" when unset.
func (e modelEntry) providerOr() string {
	if p := strings.TrimSpace(e.Provider); p != "" {
		return p
	}
	return "openai"
}

// apiName is the OpenAI API the entry talks: "chat" or "responses".
func (e modelEntry) apiName() string {
	if normalizeAPI(e.API) == "responses" {
		return "responses"
	}
	return "chat"
}

// endpointHost is the host of the endpoint address, for the list row.
func (e modelEntry) endpointHost() string {
	u, err := url.Parse(strings.TrimSpace(e.BaseURL))
	if err != nil || u.Host == "" {
		return strings.TrimSpace(e.BaseURL)
	}
	return u.Host
}

// summary is the second line of the list row: the model and the endpoint
// host, without repeating the model when the name is the model.
func (e modelEntry) summary() string {
	host := e.endpointHost()
	if name := strings.TrimSpace(e.Name); name != "" && name != strings.TrimSpace(e.Model) {
		if host == "" {
			return strings.TrimSpace(e.Model)
		}
		return strings.TrimSpace(e.Model) + " · " + host
	}
	return host
}

// normalizeAPI keeps the API style "chat" or "responses".
func normalizeAPI(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "responses") {
		return "responses"
	}
	return "chat"
}

// nextModelID returns the first free ID of the form m1, m2, ...
func nextModelID(models []modelEntry) string {
	used := make(map[string]bool, len(models))
	for _, e := range models {
		used[e.ID] = true
	}
	for n := 1; ; n++ {
		id := "m" + strconv.Itoa(n)
		if !used[id] {
			return id
		}
	}
}

// modelIndex finds an entry by ID, -1 when none.
func (c config) modelIndex(id string) int {
	for i, e := range c.Models {
		if e.ID == id {
			return i
		}
	}
	return -1
}

// activeIndex is the index of the active entry, 0 when none is marked.
func (c config) activeIndex() int {
	if i := c.modelIndex(c.ActiveModel); i >= 0 {
		return i
	}
	if len(c.Models) == 0 {
		return -1
	}
	return 0
}

// activeModel is the entry in use.
func (c config) activeModel() (modelEntry, bool) {
	i := c.activeIndex()
	if i < 0 {
		return modelEntry{}, false
	}
	return c.Models[i], true
}

// modelLabel is how the active model is named in the window: its display
// name, else the model name.
func (c config) modelLabel() string {
	if e, ok := c.activeModel(); ok {
		if n := e.displayName(); n != "" {
			return n
		}
	}
	return strings.TrimSpace(c.Model)
}

// modelByID finds an entry by ID.
func (c config) modelByID(id string) (modelEntry, bool) {
	if i := c.modelIndex(id); i >= 0 {
		return c.Models[i], true
	}
	return modelEntry{}, false
}

// modelKeys maps each entry's ID to its key, for auth.json.
func (c config) modelKeys() map[string]string {
	out := make(map[string]string, len(c.Models))
	for _, e := range c.Models {
		if k := strings.TrimSpace(e.APIKey); k != "" {
			out[e.ID] = k
		}
	}
	return out
}

// cloneModels returns a copy of the config with its own Models slice, so a
// change can be made and saved without racing a reader of the old slice.
func (c config) cloneModels() config {
	c.Models = append([]modelEntry(nil), c.Models...)
	return c
}

// projectActive copies the active entry onto the top-level fields.
func (c *config) projectActive() {
	i := c.activeIndex()
	if i < 0 {
		return
	}
	c.ActiveModel = c.Models[i].ID
	e := c.Models[i]
	c.Provider = e.providerOr()
	c.API = e.apiName()
	c.BaseURL = e.BaseURL
	c.Model = e.Model
	c.ContextWindow = normalizeContextWindow(e.ContextWindow)
	c.ReasoningEffort = normalizeEffort(e.ReasoningEffort)
	c.RetryModel = e.RetryModel
	c.APIKey = e.APIKey
}

// activateEntry makes the entry at idx the active one and projects it onto
// the top-level fields.
func (c *config) activateEntry(idx int) {
	if idx < 0 || idx >= len(c.Models) {
		return
	}
	c.ActiveModel = c.Models[idx].ID
	c.projectActive()
}

// normalizeModels makes sure there is at least one entry and that the
// active one is marked, migrating a single-model config into the list the
// first time. The top-level fields hold the active entry's values; when
// they were changed directly (as tests and older code do) they win over
// the active entry.
func (c *config) normalizeModels() {
	if len(c.Models) == 0 {
		base := strings.TrimSpace(c.BaseURL)
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		model := strings.TrimSpace(c.Model)
		if model == "" {
			model = "gpt-4.1-mini"
		}
		entry := modelEntry{
			ID:              "m1",
			Provider:        c.provider(),
			API:             normalizeAPI(c.API),
			BaseURL:         base,
			Model:           model,
			ContextWindow:   normalizeContextWindow(c.ContextWindow),
			ReasoningEffort: normalizeEffort(c.ReasoningEffort),
			RetryModel:      strings.TrimSpace(c.RetryModel),
			APIKey:          strings.TrimSpace(c.APIKey),
		}
		c.Models = []modelEntry{entry}
		c.projectActive()
		c.normalizeSideModel()
		return
	}
	seen := make(map[string]bool, len(c.Models))
	for i := range c.Models {
		e := &c.Models[i]
		if e.ID == "" || seen[e.ID] {
			e.ID = nextModelID(c.Models[:i])
		}
		seen[e.ID] = true
		e.Provider = e.providerOr()
		e.API = e.apiName()
		e.BaseURL = strings.TrimSpace(e.BaseURL)
		e.Model = strings.TrimSpace(e.Model)
		e.ContextWindow = normalizeContextWindow(e.ContextWindow)
		e.ReasoningEffort = normalizeEffort(e.ReasoningEffort)
		e.RetryModel = strings.TrimSpace(e.RetryModel)
	}
	idx := c.activeIndex()
	c.ActiveModel = c.Models[idx].ID
	e := c.Models[idx]
	if strings.TrimSpace(c.Provider) != "" {
		e.Provider = c.provider()
	}
	if strings.TrimSpace(c.API) != "" {
		e.API = normalizeAPI(c.API)
	}
	if b := strings.TrimSpace(c.BaseURL); b != "" {
		e.BaseURL = b
	}
	if m := strings.TrimSpace(c.Model); m != "" {
		e.Model = m
	}
	e.ContextWindow = normalizeContextWindow(c.ContextWindow)
	e.ReasoningEffort = normalizeEffort(c.ReasoningEffort)
	e.RetryModel = strings.TrimSpace(c.RetryModel)
	if k := strings.TrimSpace(c.APIKey); k != "" {
		e.APIKey = k
	}
	c.Models[idx] = e
	c.projectActive()
	c.normalizeSideModel()
}

// normalizeSideModel pins the side-chat model to the active entry when none
// is set or the stored pick is no longer configured, so a side chat always
// has a model of its own that later main-chat switches do not move.
func (c *config) normalizeSideModel() {
	if c.modelIndex(c.SideModel) < 0 {
		c.SideModel = c.ActiveModel
	}
}

// adoptStoredModels fills the model list from a loaded config: each entry
// takes its sealed key from auth.json, a config from before the list keeps
// its single model as the first entry, and a missing active mark is set.
// It reports whether the config must be written again.
func (c *config) adoptStoredModels(storedModels []modelEntry, storedActive string, modelKeys map[string]string) (rewrite bool) {
	c.Models = append([]modelEntry(nil), storedModels...)
	c.ActiveModel = storedActive
	if len(c.Models) == 0 {
		c.normalizeModels()
		return true
	}
	for i := range c.Models {
		e := &c.Models[i]
		if k := modelKeys[e.ID]; k != "" {
			e.APIKey = k
		}
	}
	idx := c.modelIndex(c.ActiveModel)
	if idx < 0 {
		idx = 0
		rewrite = true
	}
	// A single key sealed before the list belongs to the active entry.
	if c.Models[idx].APIKey == "" && c.APIKey != "" {
		c.Models[idx].APIKey = c.APIKey
	}
	c.ActiveModel = c.Models[idx].ID
	c.projectActive()
	return rewrite
}

// synced returns a copy of the config whose active entry holds the
// top-level fields, ready to be written: the single place a save keeps
// the list and the active projection in step.
func (c config) synced() config {
	c = c.cloneModels()
	if len(c.Models) == 0 {
		c.normalizeModels()
		return c
	}
	idx := c.activeIndex()
	e := c.Models[idx]
	e.Provider = c.provider()
	e.API = normalizeAPI(c.API)
	e.BaseURL = strings.TrimSpace(c.BaseURL)
	e.Model = strings.TrimSpace(c.Model)
	e.ContextWindow = normalizeContextWindow(c.ContextWindow)
	e.ReasoningEffort = normalizeEffort(c.ReasoningEffort)
	e.RetryModel = strings.TrimSpace(c.RetryModel)
	e.APIKey = strings.TrimSpace(c.APIKey)
	c.Models[idx] = e
	c.ActiveModel = e.ID
	return c
}

// setActiveContextWindow writes a window override onto the active entry as
// well as the top-level field.
func (c *config) setActiveContextWindow(n int) {
	c.ContextWindow = n
	if i := c.activeIndex(); i >= 0 {
		c.Models[i].ContextWindow = n
	}
}

// setActiveEffort writes a reasoning effort onto the active entry as well
// as the top-level field.
func (c *config) setActiveEffort(v string) {
	v = normalizeEffort(v)
	c.ReasoningEffort = v
	if i := c.activeIndex(); i >= 0 {
		c.Models[i].ReasoningEffort = v
	}
}

// applyModelState makes the running app follow cfg: every model instance is
// brought in step with its entry (the next run talks to that endpoint with
// its key), the window's model controls follow the chat on show, and the
// settings list is rebuilt.
func (a *app) applyModelState(cfg config) {
	a.syncModels(cfg)
	a.applyChatModelState()
	if a.settingsUI != nil {
		a.settingsUI.modelListRev.Set(a.settingsUI.modelListRev.Peek() + 1)
	}
}

// persistModelConfig writes each model's key to auth.json and the config
// to config.json; it reports the first error.
func persistModelConfig(cfg config) error {
	if err := saveAuthForConfig(cfg); err != nil {
		return err
	}
	return cfg.save()
}

// validModelBaseURL reports whether raw is an http or https address.
func validModelBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// parseModelWindowInput reads the context window field of the model form:
// empty or 0 means the model's own window; anything else must be a whole
// number in the accepted range.
func parseModelWindowInput(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("context window must be a whole number of tokens")
	}
	if n == 0 {
		return 0, nil
	}
	if n < minContextWindow || n > maxContextWindow {
		return 0, fmt.Errorf("context window must be between %d and %d tokens, or empty", minContextWindow, maxContextWindow)
	}
	return n, nil
}

// windowInput is the context window field's text for a stored override.
func windowInput(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}
