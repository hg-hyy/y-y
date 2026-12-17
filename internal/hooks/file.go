// The hooks file: the person's lifecycle shell commands live in
// %USERPROFILE%\.yy\hooks.json, apart from config.json. A hook runs on its
// own in every session, so the file is kept out of reach of tools (the
// sandbox refuses writes to it) and of shell commands (the red lines refuse
// them); the settings page is the only writer.
package hooks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// FileName is the hooks file in the person's yy folder.
const FileName = "hooks.json"

// Load reads hooks.json. A missing, unreadable or broken file has no hooks.
func Load() Config {
	path, err := yyhome.Path(FileName)
	if err != nil {
		return Config{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("hooks.json unreadable, ignoring it: %v", err)
		}
		return Config{}
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		applog.Printf("hooks.json is not valid JSON, ignoring it: %v", err)
		return Config{}
	}
	c.OnSessionStart = strings.TrimSpace(c.OnSessionStart)
	c.PreBash = strings.TrimSpace(c.PreBash)
	c.PostBash = strings.TrimSpace(c.PostBash)
	c.PostTurn = strings.TrimSpace(c.PostTurn)
	return c
}

// Save writes hooks.json (0600 in a 0700 folder). An empty config removes the
// file, so no hook runs when none is configured.
func Save(c Config) error {
	path, err := yyhome.Path(FileName)
	if err != nil {
		return err
	}
	if c.Empty() {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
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
