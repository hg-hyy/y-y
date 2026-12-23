package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestNormalizeModelsMigratesSingleModel checks a config holding only the
// top-level model fields becomes one entry, m1, marked active.
func TestNormalizeModelsMigratesSingleModel(t *testing.T) {
	c := config{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat", APIKey: "sk-a",
		ContextWindow: 128000, ReasoningEffort: "high", RetryModel: "deepseek-reasoner"}
	c.normalizeModels()
	if len(c.Models) != 1 || c.Models[0].ID != "m1" || c.ActiveModel != "m1" {
		t.Fatalf("models = %+v, active %q", c.Models, c.ActiveModel)
	}
	e := c.Models[0]
	if e.BaseURL != "https://api.deepseek.com/v1" || e.Model != "deepseek-chat" || e.APIKey != "sk-a" ||
		e.ContextWindow != 128000 || e.ReasoningEffort != "high" || e.RetryModel != "deepseek-reasoner" {
		t.Fatalf("entry = %+v", e)
	}
	if c.Provider != "openai" || c.API != "chat" || c.BaseURL != e.BaseURL || c.Model != e.Model {
		t.Fatalf("top-level fields = %+v", c)
	}
}

// TestConfigSyncedMirrorsActiveEntry checks a change made to the top-level
// fields lands on the active entry when the config is synced, and the
// original list is left alone.
func TestConfigSyncedMirrorsActiveEntry(t *testing.T) {
	c := config{
		Models: []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: "https://a.example/v1", Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "responses", BaseURL: "https://b.example/v1", Model: "model-b", APIKey: "sk-b"},
		},
		ActiveModel: "m2",
	}
	c.BaseURL = "https://b2.example/v1"
	c.Model = "model-b2"
	c.APIKey = "sk-b2"
	c.ContextWindow = 64000
	got := c.synced()
	if got.ActiveModel != "m2" || got.Models[1].BaseURL != "https://b2.example/v1" ||
		got.Models[1].Model != "model-b2" || got.Models[1].APIKey != "sk-b2" || got.Models[1].ContextWindow != 64000 {
		t.Fatalf("synced active entry = %+v", got.Models[1])
	}
	if got.Models[0].BaseURL != "https://a.example/v1" || got.Models[0].Model != "model-a" || got.Models[0].APIKey != "sk-a" {
		t.Fatalf("synced changed another entry: %+v", got.Models[0])
	}
	if c.Models[1].Model != "model-b" || c.Models[1].APIKey != "sk-b" {
		t.Fatalf("synced wrote into the original slice: %+v", c.Models[1])
	}
}

// TestModelEntryHelpers checks the small helpers the model list and the
// form rely on.
func TestModelEntryHelpers(t *testing.T) {
	named := modelEntry{Name: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat"}
	if named.displayName() != "DeepSeek" || named.summary() != "deepseek-chat · api.deepseek.com" {
		t.Fatalf("named display %q summary %q", named.displayName(), named.summary())
	}
	bare := modelEntry{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini"}
	if bare.displayName() != "gpt-4.1-mini" || bare.summary() != "api.openai.com" {
		t.Fatalf("bare display %q summary %q", bare.displayName(), bare.summary())
	}
	if got := nextModelID([]modelEntry{{ID: "m1"}, {ID: "m3"}}); got != "m2" {
		t.Fatalf("nextModelID = %q, want m2", got)
	}
	keys := config{Models: []modelEntry{{ID: "m1", APIKey: "k1"}, {ID: "m2"}, {ID: "m3", APIKey: "k3"}}}.modelKeys()
	if len(keys) != 2 || keys["m1"] != "k1" || keys["m3"] != "k3" {
		t.Fatalf("modelKeys = %v", keys)
	}
	for _, good := range []string{"https://api.openai.com/v1", "http://127.0.0.1:8080/v1"} {
		if !validModelBaseURL(good) {
			t.Fatalf("validModelBaseURL(%q) = false", good)
		}
	}
	for _, bad := range []string{"", "api.openai.com", "ftp://x/v1", "https://"} {
		if validModelBaseURL(bad) {
			t.Fatalf("validModelBaseURL(%q) = true", bad)
		}
	}
	if n, err := parseModelWindowInput(""); err != nil || n != 0 {
		t.Fatalf("empty window = %d, %v", n, err)
	}
	if n, err := parseModelWindowInput("128000"); err != nil || n != 128000 {
		t.Fatalf("window = %d, %v", n, err)
	}
	for _, bad := range []string{"abc", "3999", "10000001"} {
		if _, err := parseModelWindowInput(bad); err == nil {
			t.Fatalf("parseModelWindowInput(%q) accepted", bad)
		}
	}
}

// TestLoadConfigMigratesLegacySingleModel checks a config.json written
// before the model list is read as one entry and rewritten with the list,
// with its key sealed and out of config.json.
func TestLoadConfigMigratesLegacySingleModel(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	cfgPath := mustConfigPath(t)
	writeSignedConfig(t, cfgPath, `{"baseURL":"https://api.deepseek.com/v1","model":"deepseek-chat","apiKey":"sk-old"}`)
	cfg := loadConfig()
	if len(cfg.Models) != 1 || cfg.Models[0].ID != "m1" || cfg.ActiveModel != "m1" {
		t.Fatalf("migrated models = %+v, active %q", cfg.Models, cfg.ActiveModel)
	}
	e := cfg.Models[0]
	if e.BaseURL != "https://api.deepseek.com/v1" || e.Model != "deepseek-chat" || e.APIKey != "sk-old" {
		t.Fatalf("migrated entry = %+v", e)
	}
	if cfg.BaseURL != e.BaseURL || cfg.Model != e.Model || cfg.APIKey != "sk-old" {
		t.Fatalf("top-level fields = %+v", cfg)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk struct {
		Models      []modelEntry `json:"models"`
		ActiveModel string       `json:"active_model"`
	}
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("rewritten config is not JSON: %v\n%s", err, raw)
	}
	if len(onDisk.Models) != 1 || onDisk.Models[0].ID != "m1" || onDisk.ActiveModel != "m1" {
		t.Fatalf("rewritten config = %s", raw)
	}
	if strings.Contains(string(raw), "sk-old") || strings.Contains(string(raw), "apiKey") {
		t.Fatalf("rewritten config still holds the key: %s", raw)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	authData, err := os.ReadFile(auth)
	if err != nil {
		t.Fatalf("auth.json was not written: %v", err)
	}
	if strings.Contains(string(authData), "sk-old") || !strings.Contains(string(authData), "dpapi") {
		t.Fatalf("auth.json is not a sealed key: %s", authData)
	}
	if again := loadConfig(); again.APIKey != "sk-old" || len(again.Models) != 1 || again.Models[0].APIKey != "sk-old" {
		t.Fatalf("second load = %+v", again)
	}
}

// TestAuthSealsOneKeyPerModel checks every configured model's key is
// sealed under its ID in auth.json, kept out of config.json, read back per
// entry, and kept when another secret is saved.
func TestAuthSealsOneKeyPerModel(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	cfg := config{
		Theme: "dark",
		Models: []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: "https://a.example/v1", Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "chat", BaseURL: "https://b.example/v1", Model: "model-b", APIKey: "sk-b"},
		},
		ActiveModel: "m2",
	}
	cfg.normalizeModels()
	if err := saveAuthForConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	authData, err := os.ReadFile(auth)
	if err != nil {
		t.Fatalf("auth.json was not written: %v", err)
	}
	var stored authFile
	if err := json.Unmarshal(authData, &stored); err != nil {
		t.Fatalf("auth.json is not JSON: %v\n%s", err, authData)
	}
	if len(stored.Models) != 2 || stored.Models["m1"] == "" || stored.Models["m2"] == "" {
		t.Fatalf("auth.json model keys = %+v", stored.Models)
	}
	for _, secret := range []string{"sk-a", "sk-b"} {
		if strings.Contains(string(authData), secret) {
			t.Fatalf("auth.json holds the plaintext key %q: %s", secret, authData)
		}
	}
	raw, err := os.ReadFile(mustConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-a") || strings.Contains(string(raw), "sk-b") || strings.Contains(string(raw), "apiKey") {
		t.Fatalf("config.json holds a key: %s", raw)
	}
	keys := loadModelKeys()
	if keys["m1"] != "sk-a" || keys["m2"] != "sk-b" {
		t.Fatalf("loadModelKeys = %v", keys)
	}
	loaded := loadConfig()
	if loaded.ActiveModel != "m2" || loaded.BaseURL != "https://b.example/v1" || loaded.Model != "model-b" ||
		loaded.APIKey != "sk-b" || loaded.Models[0].APIKey != "sk-a" || loaded.Models[1].APIKey != "sk-b" {
		t.Fatalf("loaded = %+v", loaded)
	}
	// Saving another secret keeps each model's key.
	if err := saveAuthSecrets("sk-b", "sk-stt", ""); err != nil {
		t.Fatal(err)
	}
	if keys := loadModelKeys(); keys["m1"] != "sk-a" || keys["m2"] != "sk-b" {
		t.Fatalf("model keys after saveAuthSecrets = %v", keys)
	}
}

// TestLoadConfigAssignsLegacySealedKeyToActiveEntry checks a key sealed
// before the model list belongs to the active entry.
func TestLoadConfigAssignsLegacySealedKeyToActiveEntry(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	if err := saveAuthKey("sk-legacy"); err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, mustConfigPath(t), `{"models":[{"id":"m1","baseURL":"https://a.example/v1","model":"model-a"},`+
		`{"id":"m2","baseURL":"https://b.example/v1","model":"model-b"}]}`)
	cfg := loadConfig()
	if cfg.ActiveModel != "m1" || cfg.Models[0].APIKey != "sk-legacy" || cfg.Models[1].APIKey != "" {
		t.Fatalf("loaded = %+v, active %q", cfg.Models, cfg.ActiveModel)
	}
	raw, err := os.ReadFile(mustConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"active_model": "m1"`) {
		t.Fatalf("config was not rewritten with the active mark: %s", raw)
	}
}
