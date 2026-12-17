// Standing allows: calls the person chose to allow across sessions. The keys
// are the same call-level keys as the session remember box (RememberKey):
// one bash command line, one file path, one host, one search query. The file
// ~/.yy/standing_rules.json is signed with yy's seal key; a file yy did not
// sign is ignored, and red lines, dangerous calls and tools that are never
// remembered still always ask.
package approval

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"yy/internal/seal"
	"yy/internal/yyhome"
)

type standingFile struct {
	Keys []string `json:"keys"`
}

// StandingPath returns the path of ~/.yy/standing_rules.json.
func StandingPath() (string, error) {
	return yyhome.Path("standing_rules.json")
}

// StandingKeys returns the standing keys and whether yy's signature on the
// file verified. A missing file is no keys and signed.
func StandingKeys() (keys []string, signed bool, err error) {
	path, err := StandingPath()
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	signed = seal.VerifyFile(path, data)
	var f standingFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, signed, fmt.Errorf("standing_rules.json is not valid: %w", err)
	}
	return cleanStandingKeys(f.Keys), signed, nil
}

func cleanStandingKeys(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func loadStanding() []string {
	keys, signed, err := StandingKeys()
	if err != nil || !signed {
		return nil
	}
	return keys
}

// StandingAllows reports whether key is allowed across sessions.
func StandingAllows(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	for _, k := range loadStanding() {
		if k == key {
			return true
		}
	}
	return false
}

// SaveStanding writes the keys and signs the file.
func SaveStanding(keys []string) error {
	path, err := StandingPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f := standingFile{Keys: cleanStandingKeys(keys)}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}

// AddStanding adds one key and saves the file. An unsigned file must be
// cleared or confirmed first, so adding a key never quietly replaces what a
// shell wrote.
func AddStanding(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("an empty key cannot be remembered")
	}
	keys, signed, err := StandingKeys()
	if err != nil {
		return err
	}
	if !signed {
		return errors.New("standing_rules.json was changed outside yy; clear it in Settings > Security first")
	}
	for _, k := range keys {
		if k == key {
			return nil
		}
	}
	return SaveStanding(append(keys, key))
}

// RemoveStanding removes one key and saves the file.
func RemoveStanding(key string) error {
	keys, _, err := StandingKeys()
	if err != nil {
		return err
	}
	kept := make([]string, 0, len(keys))
	for _, k := range keys {
		if k != key {
			kept = append(kept, k)
		}
	}
	return SaveStanding(kept)
}

// ClearStanding removes ~/.yy/standing_rules.json and its signature.
func ClearStanding() error {
	path, err := StandingPath()
	if err != nil {
		return err
	}
	return seal.RemoveFile(path)
}
