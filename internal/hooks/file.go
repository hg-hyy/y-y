// The hooks file: the person's lifecycle shell commands live in
// %USERPROFILE%\.yy\hooks.json, apart from config.json. A hook runs on its
// own in every session, so the file is kept out of reach of tools (the
// sandbox refuses writes to it) and of shell commands (the red lines refuse
// them); the settings page is the only writer. The file is signed with yy's
// seal key and a signature that is missing or wrong means no hook runs, so a
// shell rewriting hooks.json cannot turn it into a backdoor.
package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/seal"
	"yy/internal/yyhome"
)

// FileName is the hooks file in the person's yy folder.
const FileName = "hooks.json"

// Load reads hooks.json, only when yy signed it. A missing, unreadable,
// broken or unsigned file has no hooks.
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
	if !seal.VerifyFile(path, data) {
		applog.Printf("hooks.json is not signed by yy, ignoring it; confirm it in Settings > Security")
		return Config{}
	}
	c, err := parse(data)
	if err != nil {
		applog.Printf("hooks.json is not valid JSON, ignoring it: %v", err)
		return Config{}
	}
	return c
}

// Pending returns the hooks in hooks.json when the file exists but yy did not
// sign it, so the settings page can show their command hashes and ask the
// person to confirm them. Confirmed hooks return false.
func Pending() (Config, bool) {
	path, err := yyhome.Path(FileName)
	if err != nil {
		return Config{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, false
	}
	if seal.VerifyFile(path, data) {
		return Config{}, false
	}
	c, err := parse(data)
	if err != nil {
		return Config{}, false
	}
	return c, true
}

// Confirm signs the hooks currently in hooks.json, so they run after the
// person has seen their hashes in the settings. It is a no-op when the file
// is already signed.
func Confirm() error {
	path, err := yyhome.Path(FileName)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if seal.VerifyFile(path, data) {
		return nil
	}
	c, err := parse(data)
	if err != nil {
		return err
	}
	return Save(c)
}

// CommandHash is the short hash shown for a hook command: the first 16 hex
// characters of its SHA-256. The command itself is never logged or shown.
func CommandHash(command string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(command)))
	return hex.EncodeToString(sum[:])[:16]
}

func parse(data []byte) (Config, error) {
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, err
	}
	c.OnSessionStart = strings.TrimSpace(c.OnSessionStart)
	c.PreBash = strings.TrimSpace(c.PreBash)
	c.PreTool = strings.TrimSpace(c.PreTool)
	c.PostTool = strings.TrimSpace(c.PostTool)
	c.PostBash = strings.TrimSpace(c.PostBash)
	c.PreCompact = strings.TrimSpace(c.PreCompact)
	c.PostTurn = strings.TrimSpace(c.PostTurn)
	c.Matcher = strings.TrimSpace(c.Matcher)
	return c, nil
}

// Save writes hooks.json (0600 in a 0700 folder) and its signature. An empty
// config removes the file and its signature, so no hook runs when none is
// configured.
func Save(c Config) error {
	path, err := yyhome.Path(FileName)
	if err != nil {
		return err
	}
	if c.Empty() {
		return seal.RemoveFile(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}
