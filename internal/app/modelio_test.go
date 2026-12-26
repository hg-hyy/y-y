package app

import (
	"strings"
	"testing"
)

// TestModelConfigExportOmitsKeys checks an export names the file kind and
// version, keeps every model's endpoint and settings, marks the active one
// and leaves the API keys out.
func TestModelConfigExportOmitsKeys(t *testing.T) {
	isolateProfile(t)
	cfg := config{
		ActiveModel: "m2",
		Models: []modelEntry{
			{ID: "m1", Name: "A", Provider: "openai", API: "chat", BaseURL: "https://a.example/v1", Model: "model-a",
				ContextWindow: 128000, ReasoningEffort: "high", RetryModel: "model-a-mini", APIKey: "sk-a"},
			{ID: "m2", Name: "B", Provider: "openai", API: "responses", BaseURL: "https://b.example/v1", Model: "model-b", APIKey: "sk-b"},
		},
	}
	data, err := encodeModelConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "sk-a") || strings.Contains(text, "sk-b") || strings.Contains(text, "apiKey") {
		t.Fatalf("export carries keys: %s", text)
	}
	f, err := decodeModelConfig(data)
	if err != nil {
		t.Fatalf("decode export: %v\n%s", err, text)
	}
	if f.Kind != modelConfigKind || f.Version != modelConfigVersion || f.ActiveModel != "m2" || len(f.Models) != 2 {
		t.Fatalf("decoded = %+v", f)
	}
	m := f.Models[0]
	if m.ID != "m1" || m.Name != "A" || m.BaseURL != "https://a.example/v1" || m.Model != "model-a" ||
		m.ContextWindow != 128000 || m.ReasoningEffort != "high" || m.RetryModel != "model-a-mini" || m.APIKey != "" {
		t.Fatalf("first record = %+v", m)
	}
	if f.Models[1].API != "responses" || f.Models[1].APIKey != "" {
		t.Fatalf("second record = %+v", f.Models[1])
	}
}

// TestModelConfigImportMerges imports a config into a two-model app: the
// model whose endpoint is known is updated in place keeping its ID and key,
// a new model is added with a free ID and its imported key, a clashing name
// gets a number, the active model stays, the change is saved and the list
// redraws. Importing the same file again updates and adds nothing.
func TestModelConfigImportMerges(t *testing.T) {
	a, tt := twoModelSettingsApp(t)
	imported := `{
  "kind": "yy.model-config",
  "version": 1,
  "activeModel": "m2",
  "models": [
    {"id": "m2", "name": "Model B renamed", "provider": "openai", "api": "responses",
     "baseURL": "https://b.example/v1", "model": "model-b", "context_window": 200000,
     "reasoning_effort": "low", "retry_model": "model-b-mini"},
    {"name": "model-a", "baseURL": "https://c.example/v1", "model": "model-c", "apiKey": "sk-c"},
    {"name": "Fresh", "baseURL": "https://d.example/v1", "model": "model-d"}
  ]
}`
	added, updated, err := a.importModelConfigData([]byte(imported))
	if err != nil {
		t.Fatal(err)
	}
	if added != 2 || updated != 1 {
		t.Fatalf("added %d updated %d, want 2 and 1", added, updated)
	}
	cfg := a.cfgCopy()
	if len(cfg.Models) != 4 || cfg.ActiveModel != "m1" || cfg.Model != "model-a" {
		t.Fatalf("after import: models %+v, active %q", cfg.Models, cfg.ActiveModel)
	}
	if e := cfg.Models[1]; e.ID != "m2" || e.Name != "Model B renamed" || e.API != "responses" ||
		e.ContextWindow != 200000 || e.ReasoningEffort != "low" || e.RetryModel != "model-b-mini" || e.APIKey != "sk-b" {
		t.Fatalf("updated entry = %+v", e)
	}
	if e := cfg.Models[2]; e.ID != "m3" || e.Name != "model-a (2)" || e.BaseURL != "https://c.example/v1" ||
		e.Model != "model-c" || e.APIKey != "sk-c" || e.Provider != "openai" || e.API != "chat" {
		t.Fatalf("added entry = %+v", e)
	}
	if e := cfg.Models[3]; e.ID != "m4" || e.Name != "Fresh" || e.BaseURL != "https://d.example/v1" ||
		e.Model != "model-d" || e.APIKey != "" {
		t.Fatalf("second added entry = %+v", e)
	}
	loaded := loadConfig()
	if len(loaded.Models) != 4 || loaded.Models[2].Name != "model-a (2)" || loaded.Models[1].Name != "Model B renamed" {
		t.Fatalf("saved config = %+v", loaded)
	}
	keys := loadModelKeys()
	if len(keys) != 3 || keys["m1"] != "sk-a" || keys["m2"] != "sk-b" || keys["m3"] != "sk-c" {
		t.Fatalf("saved keys = %v", keys)
	}
	tt.Frame()
	for _, want := range []string{"4 models", "Model B renamed", "Fresh", "model-a (2)"} {
		if !tt.HasText(want) {
			t.Fatalf("the list lacks %q: %q", want, tt.Texts())
		}
	}
	added, updated, err = a.importModelConfigData([]byte(imported))
	if err != nil {
		t.Fatal(err)
	}
	if added != 0 || updated != 3 || len(a.cfgCopy().Models) != 4 {
		t.Fatalf("second import: added %d updated %d models %d", added, updated, len(a.cfgCopy().Models))
	}
}

// TestModelConfigImportRejectsBadFiles checks a file of another kind, a
// newer version, broken JSON, no models or a model without an http(s)
// address or model name is refused with the config left as it was.
func TestModelConfigImportRejectsBadFiles(t *testing.T) {
	a, _ := twoModelSettingsApp(t)
	before := a.cfgCopy()
	for name, data := range map[string]string{
		"empty":         "",
		"not json":      "{",
		"wrong kind":    `{"kind":"something-else","version":1,"models":[{"baseURL":"https://x.example/v1","model":"m"}]}`,
		"newer version": `{"kind":"yy.model-config","version":99,"models":[{"baseURL":"https://x.example/v1","model":"m"}]}`,
		"no models":     `{"kind":"yy.model-config","version":1,"models":[]}`,
		"bad url":       `{"kind":"yy.model-config","version":1,"models":[{"baseURL":"ftp://x/v1","model":"m"}]}`,
		"no model":      `{"kind":"yy.model-config","version":1,"models":[{"baseURL":"https://x.example/v1"}]}`,
	} {
		if _, _, err := a.importModelConfigData([]byte(data)); err == nil {
			t.Errorf("%s: import accepted", name)
		}
	}
	after := a.cfgCopy()
	if len(after.Models) != len(before.Models) || after.Models[0].Name != before.Models[0].Name ||
		after.ActiveModel != before.ActiveModel {
		t.Fatalf("a rejected import changed the config: %+v", after.Models)
	}
}

// TestModelConfigButtonsAndBOM checks the model page shows Export config
// and Import config after Add model, a hand-written file with a UTF-8 byte
// order mark imports, and the summary names what was added and updated.
func TestModelConfigButtonsAndBOM(t *testing.T) {
	a, tt := modelSettingsApp(t)
	if !tt.HasText("Export config") || !tt.HasText("Import config") {
		t.Fatalf("the model page lacks the export/import buttons: %q", tt.Texts())
	}
	data := append([]byte("\xef\xbb\xbf"),
		[]byte(`{"kind":"yy.model-config","version":1,"models":[{"name":"E","baseURL":"https://e.example/v1","model":"model-e","context_window":64000}]}`)...)
	added, updated, err := a.importModelConfigData(data)
	if err != nil {
		t.Fatal(err)
	}
	if added != 1 || updated != 0 || len(a.cfgCopy().Models) != 2 || a.cfgCopy().Models[1].ContextWindow != 64000 {
		t.Fatalf("imported: added %d updated %d models %+v", added, updated, a.cfgCopy().Models)
	}
	setInterfaceLanguage("en")
	if got := importModelSummary(2, 1); !strings.Contains(got, "added 2") || !strings.Contains(got, "updated 1") ||
		!strings.Contains(got, "API keys") {
		t.Fatalf("summary = %q", got)
	}
	if got := importModelSummary(0, 0); !strings.Contains(got, "No models were imported") {
		t.Fatalf("empty summary = %q", got)
	}
}
