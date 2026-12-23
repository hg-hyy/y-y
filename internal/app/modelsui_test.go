package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
)

// modelSettingsApp makes an app with one configured model and opens the
// settings on the model page.
func modelSettingsApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "en"})
	a.openSettingsOn(settingsModelTab)
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// TestModelListAddsThroughDialog adds a second endpoint from the model
// page: the editor is a dialog of its own, saves on its own, seals the key
// under the entry's ID in auth.json and keeps it out of config.json; Edit
// keeps a saved key when the field is left empty and replaces it when a
// new one is typed.
func TestModelListAddsThroughDialog(t *testing.T) {
	a, tt := modelSettingsApp(t)
	if !tt.HasText("1 model") || !tt.HasText("Add model") || !tt.HasText("Use gpt-4.1-mini") || !tt.HasText("Active") {
		t.Fatalf("the model list did not show the configured model: %q", tt.Texts())
	}
	if err := tt.Click("Add model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st := a.settingsState()
	if !st.editOpen.Peek() || !tt.HasText("New model") || !tt.HasText("Save model") {
		t.Fatalf("the editor did not open: %q", tt.Texts())
	}
	for label, text := range map[string]string{
		"Display name":   "DeepSeek",
		"Model base URL": "https://api.deepseek.com/v1",
		"Model API key":  "sk-deep",
		"Model name":     "deepseek-chat",
	} {
		if err := tt.Focus(label); err != nil {
			t.Fatalf("focus %q: %v", label, err)
		}
		tt.Type(text)
	}
	if err := tt.Click("Save model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.editOpen.Peek() || tt.HasText("New model") {
		t.Fatalf("the saved editor stayed open: %q", tt.Texts())
	}
	if !tt.HasText("Add model") {
		t.Fatal("saving a model closed the settings")
	}
	if len(a.cfg.Models) != 2 || a.cfg.Models[1].ID != "m2" || a.cfg.ActiveModel != "m1" {
		t.Fatalf("models = %+v, active %q", a.cfg.Models, a.cfg.ActiveModel)
	}
	e := a.cfg.Models[1]
	if e.Name != "DeepSeek" || e.BaseURL != "https://api.deepseek.com/v1" || e.Model != "deepseek-chat" ||
		e.APIKey != "sk-deep" || e.Provider != "openai" || e.API != "chat" {
		t.Fatalf("new entry = %+v", e)
	}
	if a.cfg.Model != "gpt-4.1-mini" || a.cfg.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("adding a model changed the active endpoint: %+v", a.cfg)
	}
	for _, want := range []string{"2 models", "DeepSeek", "deepseek-chat · api.deepseek.com"} {
		if !tt.HasText(want) {
			t.Fatalf("the list lacks %q: %q", want, tt.Texts())
		}
	}
	rawCfg, err := os.ReadFile(mustConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCfg), `"models"`) || !strings.Contains(string(rawCfg), "deepseek-chat") ||
		strings.Contains(string(rawCfg), "sk-deep") || strings.Contains(string(rawCfg), "apiKey") {
		t.Fatalf("config.json = %s", rawCfg)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	rawAuth, err := os.ReadFile(auth)
	if err != nil {
		t.Fatalf("auth.json was not written: %v", err)
	}
	if !strings.Contains(string(rawAuth), `"models"`) || !strings.Contains(string(rawAuth), `"m2"`) || strings.Contains(string(rawAuth), "sk-deep") {
		t.Fatalf("auth.json = %s", rawAuth)
	}
	if keys := loadModelKeys(); keys["m2"] != "sk-deep" {
		t.Fatalf("loadModelKeys = %v", keys)
	}
	loaded := loadConfig()
	if len(loaded.Models) != 2 || loaded.ActiveModel != "m1" || loaded.Models[1].Name != "DeepSeek" ||
		loaded.Models[1].BaseURL != "https://api.deepseek.com/v1" || loaded.Models[1].Model != "deepseek-chat" ||
		loaded.Models[1].APIKey != "sk-deep" {
		t.Fatalf("loadConfig = %+v", loaded)
	}

	// Edit keeps the saved key when the key field is left empty.
	if err := tt.Click("Edit DeepSeek"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !st.editOpen.Peek() || !tt.HasText("Edit model") {
		t.Fatalf("the edit dialog did not open: %q", tt.Texts())
	}
	if st.eName.Peek() != "DeepSeek" || st.eBase.Peek() != "https://api.deepseek.com/v1" ||
		st.eModel.Peek() != "deepseek-chat" || st.eKey.Peek() != "" {
		t.Fatalf("edit form seeded %q / %q / %q / %q", st.eName.Peek(), st.eBase.Peek(), st.eModel.Peek(), st.eKey.Peek())
	}
	if !tt.HasText("A key is saved. Leave this empty to keep it; type a new key to replace it.") {
		t.Fatalf("the editor does not say a key is saved: %q", tt.Texts())
	}
	st.eBase.Set("https://api.deepseek.com/beta")
	if err := tt.Click("Save model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.cfg.Models) != 2 || a.cfg.Models[1].ID != "m2" || a.cfg.Models[1].BaseURL != "https://api.deepseek.com/beta" ||
		a.cfg.Models[1].APIKey != "sk-deep" {
		t.Fatalf("edit without a key changed the key: %+v", a.cfg.Models)
	}

	// Typing a new key replaces it, in auth.json only.
	if err := tt.Click("Edit DeepSeek"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st.eKey.Set("sk-deep-2")
	if err := tt.Click("Save model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Models[1].APIKey != "sk-deep-2" {
		t.Fatalf("edited key = %q", a.cfg.Models[1].APIKey)
	}
	if keys := loadModelKeys(); keys["m2"] != "sk-deep-2" {
		t.Fatalf("saved keys = %v", keys)
	}
	rawAuth, err = os.ReadFile(auth)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawAuth), "sk-deep-2") {
		t.Fatalf("auth.json holds the plaintext key: %s", rawAuth)
	}
}

// TestModelEditorRefusesDirtyClose checks a form with changes refuses
// Escape and a press outside, Cancel discards it, and a clean form closes
// both ways.
func TestModelEditorRefusesDirtyClose(t *testing.T) {
	a, tt := modelSettingsApp(t)
	st := a.settingsState()
	if err := tt.Click("Add model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("Display name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Draft")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !st.editOpen.Peek() || !tt.HasText("New model") {
		t.Fatalf("Escape closed a changed form: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 10, Y: 10})
	tt.Frame()
	if !st.editOpen.Peek() || st.eName.Peek() != "Draft" {
		t.Fatalf("a press outside closed a changed form: open=%v name=%q", st.editOpen.Peek(), st.eName.Peek())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.editOpen.Peek() || tt.HasText("New model") {
		t.Fatalf("Cancel left the editor open: %q", tt.Texts())
	}
	if !tt.HasText("Add model") {
		t.Fatal("Cancel closed the settings too")
	}
	if err := tt.Click("Add model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.eName.Peek() != "" {
		t.Fatalf("reopened editor kept the discarded name %q", st.eName.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if st.editOpen.Peek() {
		t.Fatal("Escape did not close a clean form")
	}
	if err := tt.Click("Add model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.ClickAt(ui.Point{X: 10, Y: 10})
	tt.Frame()
	if st.editOpen.Peek() {
		t.Fatal("a press outside did not close a clean form")
	}
}

// TestModelEditorValidatesForm checks the editor refuses an empty or
// non-http address, an empty model, a bad window, a duplicate name and a
// duplicate address with model, keeping the dialog open with the reason.
func TestModelEditorValidatesForm(t *testing.T) {
	a, tt := modelSettingsApp(t)
	st := a.settingsState()
	if err := tt.Click("Add model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	save := func() {
		t.Helper()
		if err := tt.Click("Save model"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !st.editOpen.Peek() {
			t.Fatal("an invalid form closed the editor")
		}
		if len(a.cfg.Models) != 1 {
			t.Fatalf("an invalid form changed the list: %+v", a.cfg.Models)
		}
	}
	save()
	if !tt.HasText("Enter the endpoint address, starting with http:// or https://.") {
		t.Fatalf("empty address error missing: %q", tt.Texts())
	}
	st.eBase.Set("ftp://x/v1")
	save()
	if !tt.HasText("Enter the endpoint address, starting with http:// or https://.") {
		t.Fatalf("non-http address accepted: %q", tt.Texts())
	}
	st.eBase.Set("https://api.deepseek.com/v1")
	save()
	if !tt.HasText("Enter the model name.") {
		t.Fatalf("empty model error missing: %q", tt.Texts())
	}
	st.eModel.Set("deepseek-chat")
	st.eWindow.Set("abc")
	save()
	if !tt.HasText("Context window must be empty or a whole number from 4000 to 10000000 tokens.") {
		t.Fatalf("bad window error missing: %q", tt.Texts())
	}
	st.eWindow.Set("128000")
	st.eName.Set("Other")
	st.eBase.Set("https://api.openai.com/v1")
	st.eModel.Set("gpt-4.1-mini")
	save()
	if !tt.HasText("Another model already uses https://api.openai.com/v1 · gpt-4.1-mini") {
		t.Fatalf("duplicate endpoint error missing: %q", tt.Texts())
	}
	st.eName.Set("gpt-4.1-mini")
	st.eBase.Set("https://api.deepseek.com/v1")
	st.eModel.Set("deepseek-chat")
	save()
	if !tt.HasText("Another model is already called gpt-4.1-mini") {
		t.Fatalf("duplicate name error missing: %q", tt.Texts())
	}
	st.eName.Set("DeepSeek")
	st.eKey.Set("sk-deep")
	if err := tt.Click("Save model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.editOpen.Peek() || len(a.cfg.Models) != 2 {
		t.Fatalf("a valid form did not save: open=%v models=%+v", st.editOpen.Peek(), a.cfg.Models)
	}
	if e := a.cfg.Models[1]; e.ContextWindow != 128000 || e.Name != "DeepSeek" || e.APIKey != "sk-deep" {
		t.Fatalf("saved entry = %+v", e)
	}
}

// twoModelSettingsApp makes an app with two configured endpoints, m1
// active, saved to disk, and opens the settings on the model page.
func twoModelSettingsApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	a := newTestApp(t, config{
		Theme: "dark", Language: "en", ActiveModel: "m1",
		Models: []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: "https://a.example/v1", Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "chat", BaseURL: "https://b.example/v1", Model: "model-b", APIKey: "sk-b"},
		},
	})
	if err := persistModelConfig(a.cfg); err != nil {
		t.Fatal(err)
	}
	a.openSettingsOn(settingsModelTab)
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// TestModelDeleteAsksAndFallsBack checks Delete asks first, Cancel keeps
// the model, deleting the active one falls back to the other with its
// endpoint and key, its key leaves auth.json, and the last model stays.
func TestModelDeleteAsksAndFallsBack(t *testing.T) {
	a, tt := twoModelSettingsApp(t)
	st := a.settingsState()
	if !tt.HasText("2 models") || !tt.HasText("model-a") || !tt.HasText("model-b") {
		t.Fatalf("the list lacks a model: %q", tt.Texts())
	}
	if err := tt.Click("Delete model-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !st.delOpen.Peek() || !tt.HasText("Delete the model model-a?") {
		t.Fatalf("the delete question did not open: %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.delOpen.Peek() || len(a.cfg.Models) != 2 || a.cfg.ActiveModel != "m1" {
		t.Fatalf("Cancel deleted a model: %+v", a.cfg.Models)
	}
	if err := tt.Click("Delete model-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.cfg.Models) != 1 || a.cfg.Models[0].ID != "m2" || a.cfg.ActiveModel != "m2" {
		t.Fatalf("after delete: models = %+v, active %q", a.cfg.Models, a.cfg.ActiveModel)
	}
	if a.cfg.Model != "model-b" || a.cfg.BaseURL != "https://b.example/v1" || a.cfg.APIKey != "sk-b" ||
		a.modelName.Peek() != "model-b" {
		t.Fatalf("the app did not follow the remaining model: %+v, shown %q", a.cfg, a.modelName.Peek())
	}
	loaded := loadConfig()
	if len(loaded.Models) != 1 || loaded.ActiveModel != "m2" || loaded.Model != "model-b" ||
		loaded.BaseURL != "https://b.example/v1" || loaded.APIKey != "sk-b" {
		t.Fatalf("saved config = %+v", loaded)
	}
	keys := loadModelKeys()
	if len(keys) != 1 || keys["m2"] != "sk-b" {
		t.Fatalf("saved keys = %v, want only m2", keys)
	}
	if !tt.HasText("1 model") || tt.HasText("model-a") || !tt.HasText("model-b") {
		t.Fatalf("the list did not redraw: %q", tt.Texts())
	}
	a.askDeleteModel("m2")
	if st.delOpen.Peek() {
		t.Fatal("the last model asked to be deleted")
	}
	a.deleteModel("m2")
	if len(a.cfg.Models) != 1 || a.cfg.Models[0].ID != "m2" {
		t.Fatalf("the last model was deleted: %+v", a.cfg.Models)
	}

	t.Run("deleting another model keeps the active one", func(t *testing.T) {
		a, tt := twoModelSettingsApp(t)
		if err := tt.Click("Delete model-b"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Delete"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if len(a.cfg.Models) != 1 || a.cfg.Models[0].ID != "m1" || a.cfg.ActiveModel != "m1" ||
			a.cfg.Model != "model-a" || a.cfg.APIKey != "sk-a" {
			t.Fatalf("after deleting the other model: %+v", a.cfg)
		}
	})
}

// recordingModelServer streams one reply and records the Authorization
// header and model of every request it gets.
func recordingModelServer(t *testing.T, reply string) (string, func() []modelHit) {
	t.Helper()
	var mu sync.Mutex
	var hits []modelHit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		hits = append(hits, modelHit{auth: r.Header.Get("Authorization"), model: body.Model})
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", reply)
		fmt.Fprint(w, "data: [DONE]\n\n")
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1", func() []modelHit {
		mu.Lock()
		defer mu.Unlock()
		return append([]modelHit(nil), hits...)
	}
}

type modelHit struct{ auth, model string }

// TestModelSwitchRoutesToItsEndpoint sends a prompt, switches models from
// the composer's menu, and checks the next run talks to the other endpoint
// with its own key and model, and that the choice is saved.
func TestModelSwitchRoutesToItsEndpoint(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	baseA, hitsA := recordingModelServer(t, "from A")
	baseB, hitsB := recordingModelServer(t, "from B")
	a := newTestApp(t, config{
		Theme: "dark", Language: "en", ActiveModel: "m1",
		Models: []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: baseA, Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "chat", BaseURL: baseB, Model: "model-b", APIKey: "sk-b"},
		},
	})
	tt := ui.NewTester(a.view, 1000, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "first")
	waitTurnDone(t, tt, a, 2)
	if turns := a.turns.Peek(); turns[1].err.Peek() != "" || !strings.Contains(turns[1].text.Peek(), "from A") {
		t.Fatalf("first reply = %q, err %q", turns[1].text.Peek(), turns[1].err.Peek())
	}
	if got := hitsA(); len(got) != 1 || got[0].auth != "Bearer sk-a" || got[0].model != "model-a" {
		t.Fatalf("first endpoint hits = %+v", got)
	}
	if got := hitsB(); len(got) != 0 {
		t.Fatalf("the other endpoint was asked: %+v", got)
	}

	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("model-a") || !tt.HasText("model-b") {
		t.Fatalf("the model menu does not list both models: %q", tt.Texts())
	}
	if err := tt.Click("model-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.ActiveModel != "m2" || a.cfg.Model != "model-b" || a.cfg.BaseURL != baseB || a.cfg.APIKey != "sk-b" {
		t.Fatalf("after switching: %+v", a.cfg)
	}
	if a.modelName.Peek() != "model-b" || !tt.HasText("model-b") {
		t.Fatalf("the window does not show the new model: %q", tt.Texts())
	}
	loaded := loadConfig()
	if loaded.ActiveModel != "m2" || loaded.Model != "model-b" || loaded.BaseURL != baseB ||
		loaded.APIKey != "sk-b" || loaded.Models[0].APIKey != "sk-a" || loaded.Models[1].APIKey != "sk-b" {
		t.Fatalf("saved config = %+v", loaded)
	}

	sendPrompt(t, tt, "second")
	waitTurnDone(t, tt, a, 4)
	if turns := a.turns.Peek(); turns[len(turns)-1].err.Peek() != "" || !strings.Contains(turns[len(turns)-1].text.Peek(), "from B") {
		t.Fatalf("second reply = %q, err %q", turns[len(turns)-1].text.Peek(), turns[len(turns)-1].err.Peek())
	}
	if got := hitsB(); len(got) != 1 || got[0].auth != "Bearer sk-b" || got[0].model != "model-b" {
		t.Fatalf("second endpoint hits = %+v", got)
	}
	if got := hitsA(); len(got) != 1 {
		t.Fatalf("the first endpoint was asked again: %+v", got)
	}
}
