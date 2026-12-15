package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"yy/internal/approval"
)

// config is what the app remembers between runs: the model it asks, and how
// the window looks.
type config struct {
	BaseURL string `json:"baseURL"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
	// Theme is "system", "light" or "dark".
	Theme string `json:"theme"`
	// Approval is when yy asks before it runs a tool: "auto", "network" or
	// "always". "unsafe" is a session-only switch and is never saved; a config
	// that names it starts in "auto".
	Approval string `json:"approval"`
	// Projects are the folders yy keeps chats under, in the order of the
	// list.
	Projects []projectConfig `json:"projects"`
	// Tools switches optional tools on or off.
	Tools toolConfig `json:"tools"`
	// TrashSessions keeps a deleted chat in the sessions trash folder; unset
	// means on, so only false removes a chat outright.
	TrashSessions *bool `json:"trashSessions,omitempty"`
}

// trashSessions reports whether deleting a chat moves it to the trash folder.
func (c config) trashSessions() bool { return c.TrashSessions == nil || *c.TrashSessions }

// toolConfig is which optional tools the model is given.
type toolConfig struct {
	// Web gives the model fetch_url; unset means on, so only false turns it
	// off.
	Web *bool `json:"web,omitempty"`
}

// web reports whether fetch_url is on.
func (t toolConfig) web() bool { return t.Web == nil || *t.Web }

// projectConfig is a project as the config keeps it: a name, the folder it
// stands for, and whether the person trusts that folder (nil when never
// asked).
type projectConfig struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Trusted *bool  `json:"trusted,omitempty"`
}

// defaultConfig is the config of a first run: the environment's endpoint, key
// and model, and the system's appearance.
func defaultConfig() config {
	return config{
		BaseURL:  cmp.Or(os.Getenv("OPENAI_BASE_URL"), "https://api.openai.com/v1"),
		APIKey:   os.Getenv("OPENAI_API_KEY"),
		Model:    cmp.Or(os.Getenv("OPENAI_MODEL"), "gpt-4.1-mini"),
		Theme:    "system",
		Approval: "auto",
	}
}

// configPath is where the config lives: yy/config.json in the user's config
// directory.
func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "yy", "config.json"), nil
}

// loadConfig reads the config, or the defaults when there is none yet.
func loadConfig() config {
	cfg := defaultConfig()
	path, err := configPath()
	if err != nil {
		return cfg
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || err != nil {
		return cfg
	}
	var stored struct {
		config
		Tools *toolConfig `json:"tools"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return cfg
	}
	if stored.BaseURL != "" {
		cfg.BaseURL = stored.BaseURL
	}
	if stored.APIKey != "" {
		cfg.APIKey = stored.APIKey
	}
	if stored.Model != "" {
		cfg.Model = stored.Model
	}
	if stored.Theme != "" {
		cfg.Theme = stored.Theme
	}
	if stored.Approval != "" {
		m := approval.ParseMode(stored.Approval)
		if m == approval.Unsafe {
			m = approval.Auto
		}
		cfg.Approval = m.String()
	}
	cfg.Projects = stored.Projects
	if stored.Tools != nil {
		cfg.Tools = *stored.Tools
	}
	return cfg
}

// save writes the config, readable by its owner alone: it holds an API key.
func (c config) save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
