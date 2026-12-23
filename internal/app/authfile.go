// auth.json: the model endpoint's secret and the optional speech-to-text
// key, sealed with DPAPI and kept apart from config.json so the config can
// be read, copied or shown without them.
package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/dpapi"
	"yy/internal/yyhome"
)

// authFile is what auth.json holds: the secret the model endpoint needs and
// the optional separate speech-to-text key, apart from config.json so the
// config can be read, copied or shown without them. Both keys are sealed
// with DPAPI (Protected, STTProtected); APIKey is the plaintext field older
// versions wrote and is read once to seal it.
type authFile struct {
	APIKey    string `json:"apiKey,omitempty"`
	Protected string `json:"dpapi,omitempty"`
	// Models holds the key of each configured model entry, sealed with
	// DPAPI and keyed by the entry's ID. Protected keeps the active key in
	// the single-key field older versions read, so an older build still
	// finds the key it expects.
	Models         map[string]string `json:"models,omitempty"`
	STTProtected   string            `json:"sttDpapi,omitempty"`
	RelayProtected string            `json:"relayDpapi,omitempty"`
}

// authPath is where the secrets live: auth.json in the person's yy folder,
// %USERPROFILE%\.yy\auth.json.
func authPath() (string, error) {
	return yyhome.Path("auth.json")
}

// readAuthFile reads and parses auth.json. A missing or unreadable file
// means no secrets; a broken one is logged and ignored.
func readAuthFile() (authFile, bool) {
	path, err := yyhome.Resolve("auth.json")
	if err != nil {
		return authFile{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("auth.json unreadable: %v", err)
		}
		return authFile{}, false
	}
	var stored authFile
	if err := json.Unmarshal(data, &stored); err != nil {
		applog.Printf("auth.json is not valid JSON, ignoring it: %v", err)
		return authFile{}, false
	}
	return stored, true
}

// loadAuthSecrets reads the model key and the speech-to-text key from
// auth.json. A missing, unreadable or broken file means no keys; the caller
// falls back to the legacy key in config.json or the environment for the
// model key. A plaintext key left by an older version is sealed on the first
// read.
func loadAuthSecrets() (apiKey, sttKey string) {
	stored, ok := readAuthFile()
	if !ok {
		return "", ""
	}
	legacy := false
	if stored.Protected != "" {
		key, err := unsealAuthKey(stored.Protected)
		if err != nil {
			applog.Printf("auth.json cannot be unlocked, ignoring it: %v", err)
		} else {
			apiKey = key
		}
	} else if key := strings.TrimSpace(stored.APIKey); key != "" {
		apiKey = key
		legacy = true
	}
	if stored.STTProtected != "" {
		key, err := unsealAuthKey(stored.STTProtected)
		if err != nil {
			applog.Printf("auth.json speech-to-text key cannot be unlocked, ignoring it: %v", err)
		} else {
			sttKey = key
		}
	}
	if legacy {
		if err := saveAuthKeys(apiKey, sttKey); err != nil {
			applog.Printf("could not seal the API key in auth.json: %v", err)
		}
	}
	return apiKey, sttKey
}

// loadAuthKey reads the model API key from auth.json.
func loadAuthKey() string {
	key, _ := loadAuthSecrets()
	return key
}

// loadSTTKey reads the separate speech-to-text key from auth.json.
func loadSTTKey() string {
	_, key := loadAuthSecrets()
	return key
}

// adoptRelayToken picks the relay token for cfg.Remote from auth.json and
// moves a token left in config.json by an older build into auth.json once.
// It returns the token and whether config.json should be rewritten without
// a stored relay_token.
func adoptRelayToken(stored string, rewrite bool) (string, bool) {
	token := loadRelayToken()
	legacy := strings.TrimSpace(stored)
	if legacy == "" {
		return token, rewrite
	}
	if token == "" {
		if err := saveRelayToken(legacy); err != nil {
			applog.Printf("could not move the relay token to auth.json: %v", err)
		}
		token = legacy
	}
	return token, true
}

// loadRelayToken reads the relay's shared RELAY_TOKEN from auth.json; empty
// when none is stored.
func loadRelayToken() string {
	stored, ok := readAuthFile()
	if !ok || stored.RelayProtected == "" {
		return ""
	}
	token, err := unsealAuthKey(stored.RelayProtected)
	if err != nil {
		applog.Printf("auth.json relay token cannot be unlocked, ignoring it: %v", err)
		return ""
	}
	return token
}

// unsealAuthKey decrypts the base64 DPAPI blob auth.json holds.
func unsealAuthKey(blob string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return "", err
	}
	plain, err := dpapi.Unprotect(raw)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(plain))
	if key == "" {
		return "", errors.New("auth.json holds an empty key")
	}
	return key, nil
}

// sealAuthKey seals one key into the base64 DPAPI blob auth.json stores.
func sealAuthKey(key string) (string, error) {
	blob, err := dpapi.Protect([]byte(key))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(blob), nil
}

// saveAuthKey writes auth.json with the model key sealed by DPAPI, keeping
// any speech-to-text key. An empty model key with no speech-to-text key
// removes the file.
func saveAuthKey(key string) error {
	return saveAuthKeys(key, loadSTTKey())
}

// saveAuthKeys writes auth.json with both keys sealed by DPAPI, keeping
// the relay token. An empty model key with no speech-to-text key removes
// the file unless a relay token is kept.
func saveAuthKeys(apiKey, sttKey string) error {
	return saveAuthSecrets(apiKey, sttKey, loadRelayToken())
}

// saveRelayToken writes auth.json with the relay's RELAY_TOKEN sealed,
// keeping the model and speech-to-text keys.
func saveRelayToken(token string) error {
	apiKey, sttKey := loadAuthSecrets()
	return saveAuthSecrets(apiKey, sttKey, token)
}

// loadModelKeys reads the per-entry model keys from auth.json, unsealed:
// entry ID to key. A key that cannot be unlocked is logged and skipped.
func loadModelKeys() map[string]string {
	stored, ok := readAuthFile()
	if !ok || len(stored.Models) == 0 {
		return nil
	}
	out := make(map[string]string, len(stored.Models))
	for id, blob := range stored.Models {
		key, err := unsealAuthKey(blob)
		if err != nil {
			applog.Printf("auth.json model key %q cannot be unlocked, ignoring it: %v", id, err)
			continue
		}
		out[id] = key
	}
	return out
}

// saveAuthForConfig writes auth.json for cfg: the active key, every model
// entry's key, the speech-to-text key and the relay token.
func saveAuthForConfig(cfg config) error {
	return saveAuthAll(cfg.APIKey, cfg.modelKeys(), cfg.STT.APIKey, cfg.Remote.RelayToken)
}

// saveAuthAll writes auth.json with the active key in the single-key field
// and each entry's key under its ID, all sealed by DPAPI, readable by its
// owner alone: 0600 in a 0700 folder. When every secret is empty the file
// is removed.
func saveAuthAll(activeKey string, keys map[string]string, sttKey, relayToken string) error {
	path, err := authPath()
	if err != nil {
		return err
	}
	activeKey = strings.TrimSpace(activeKey)
	sttKey = strings.TrimSpace(sttKey)
	relayToken = strings.TrimSpace(relayToken)
	sealed := map[string]string{}
	for id, key := range keys {
		id = strings.TrimSpace(id)
		key = strings.TrimSpace(key)
		if id == "" || key == "" {
			continue
		}
		blob, err := sealAuthKey(key)
		if err != nil {
			return err
		}
		sealed[id] = blob
	}
	if activeKey == "" && sttKey == "" && relayToken == "" && len(sealed) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var stored authFile
	if activeKey != "" {
		if stored.Protected, err = sealAuthKey(activeKey); err != nil {
			return err
		}
	}
	if len(sealed) > 0 {
		stored.Models = sealed
	}
	if sttKey != "" {
		if stored.STTProtected, err = sealAuthKey(sttKey); err != nil {
			return err
		}
	}
	if relayToken != "" {
		if stored.RelayProtected, err = sealAuthKey(relayToken); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	return writeAuthAtomic(path, append(data, '\n'))
}

// saveAuthSecrets writes auth.json with the three secrets sealed by DPAPI,
// keeping the per-entry model keys. When every secret is empty the file
// is removed.
func saveAuthSecrets(apiKey, sttKey, relayToken string) error {
	return saveAuthAll(apiKey, loadModelKeys(), sttKey, relayToken)
}

// writeAuthAtomic writes auth.json beside itself and renames it over, so a
// crash leaves the old key file or the new one, never a truncated one.
func writeAuthAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".auth-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, 0o600)
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
